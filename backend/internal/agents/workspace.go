package agents

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"infocraft.local/api/internal/layouts"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

//go:embed skills/infographic.md
var skillFiles embed.FS
var idPattern = regexp.MustCompile("^[A-Za-z0-9_-]{1,128}$")
var optionPattern = regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9._:/-]{0,127}$")
var reservedName = regexp.MustCompile("(?i)^(con|prn|aux|nul|com[1-9]|lpt[1-9])(?:\\.|$)")

type M = map[string]any
type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}
type File struct {
	Path       string `json:"path"`
	Size       int64  `json:"size"`
	ModifiedAt int64  `json:"modifiedAt"`
	Kind       string `json:"kind"`
	SourcePath string `json:"sourcePath,omitempty"`
}

const maxFile = 32 << 20

func digest(v any) string {
	b, _ := json.Marshal(v)
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}
func hidden(s string) bool {
	return strings.HasPrefix(s, ".") || strings.EqualFold(s, "node_modules") || strings.EqualFold(s, "__pycache__")
}
func validPath(p string) bool {
	if p == "" || len(p) > 512 || strings.ContainsAny(p, "\\:<>\"|?*") {
		return false
	}
	for _, r := range p {
		if r < 32 {
			return false
		}
	}
	for _, s := range strings.Split(p, "/") {
		if s == "" || hidden(s) || strings.HasSuffix(s, ".") || strings.HasSuffix(s, " ") || reservedName.MatchString(s) {
			return false
		}
	}
	return true
}

// Only user uploads and deliverables belong in the file panel. Older agents
// also wrote finished documents directly at the workspace root. Never walk
// renderer profiles, temporary files, or dependency caches to discover files.
func visibleWorkspaceFile(p string) bool {
	if !validPath(p) {
		return false
	}
	parts := strings.Split(strings.ToLower(p), "/")
	if len(parts) == 1 {
		return imageMime(p) != "" || contains([]string{".html", ".htm", ".pdf", ".pptx", ".docx", ".xlsx", ".csv", ".txt", ".md", ".json", ".zip"}, strings.ToLower(filepath.Ext(p)))
	}
	if parts[0] != "artifacts" && parts[0] != "uploads" {
		return false
	}
	if parts[0] == "uploads" && len(parts) == 2 {
		return true
	}
	for _, part := range parts[1 : len(parts)-1] {
		if internalWorkspaceDir(part) {
			return false
		}
	}
	return !contains([]string{"lock", "log", "log.old", "singletonlock", "singletoncookie", "singletonsocket"}, parts[len(parts)-1])
}

func internalWorkspaceDir(name string) bool {
	return contains([]string{"preview", "profile", "render-profiles", "cache", "code cache", "gpucache", "temp", "tmp", "node_modules", "__pycache__"}, strings.ToLower(name))
}
func imageMime(p string) string {
	switch strings.ToLower(filepath.Ext(p)) {
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".webp":
		return "image/webp"
	case ".gif":
		return "image/gif"
	case ".svg":
		return "image/svg+xml"
	}
	return ""
}
func fileInfo(p string, s fs.FileInfo) File {
	k := "file"
	if imageMime(p) != "" {
		k = "image"
	} else if strings.EqualFold(filepath.Ext(p), ".html") || strings.EqualFold(filepath.Ext(p), ".htm") {
		k = "html"
	}
	return File{Path: p, Size: s.Size(), ModifiedAt: s.ModTime().UnixMilli(), Kind: k}
}

type Workspace struct {
	Path string
	root *os.Root
}

func openWorkspace(base string, relative ...string) (*Workspace, error) {
	if err := os.MkdirAll(base, 0700); err != nil {
		return nil, err
	}
	abs, err := filepath.Abs(base)
	if err != nil {
		return nil, err
	}
	// The configured base is trusted. os.Root anchors all descendants,
	// including on Windows, without traversing restricted ancestor ACLs.
	real := abs
	st, err := os.Lstat(real)
	if err != nil || !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
		return nil, errors.New("Unsafe workspace directory.")
	}
	root, err := os.OpenRoot(real)
	if err != nil {
		return nil, err
	}
	if len(relative) == 0 {
		return &Workspace{real, root}, nil
	}
	defer root.Close()
	for i, part := range relative {
		if !idPattern.MatchString(part) {
			return nil, errors.New("Invalid workspace directory.")
		}
		name := strings.Join(relative[:i+1], "/")
		if e := root.Mkdir(name, 0700); e != nil && !errors.Is(e, fs.ErrExist) {
			return nil, e
		}
		st, e := root.Lstat(name)
		if e != nil || !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
			return nil, errors.New("Unsafe workspace directory.")
		}
	}
	child, err := root.OpenRoot(strings.Join(relative, "/"))
	if err != nil {
		return nil, err
	}
	return &Workspace{filepath.Join(append([]string{real}, relative...)...), child}, nil
}
func (w *Workspace) Close() { w.root.Close() }
func (w *Workspace) check(p string, parents bool) error {
	if !validPath(p) {
		return errors.New("Invalid workspace path.")
	}
	parts := strings.Split(p, "/")
	for i := range parts {
		name := strings.Join(parts[:i+1], "/")
		last := i == len(parts)-1
		s, e := w.root.Lstat(name)
		if errors.Is(e, fs.ErrNotExist) && !last && parents {
			if e = w.root.Mkdir(name, 0700); e != nil && !errors.Is(e, fs.ErrExist) {
				return e
			}
			s, e = w.root.Lstat(name)
		}
		if last && errors.Is(e, fs.ErrNotExist) {
			return nil
		}
		if e != nil || s.Mode()&os.ModeSymlink != 0 || (!last && !s.IsDir()) || (last && !s.Mode().IsRegular()) {
			return errors.New("Unsafe or invalid workspace file.")
		}
	}
	return nil
}
func (w *Workspace) read(p string, limit int64) ([]byte, File, error) {
	if e := w.check(p, false); e != nil {
		return nil, File{}, e
	}
	f, e := w.root.Open(p)
	if e != nil {
		return nil, File{}, errors.New("Workspace file not found.")
	}
	defer f.Close()
	s, e := f.Stat()
	if e != nil || !s.Mode().IsRegular() || s.Size() > limit {
		return nil, File{}, errors.New("Workspace file missing or too large.")
	}
	b, e := io.ReadAll(io.LimitReader(f, limit+1))
	if e != nil || int64(len(b)) > limit {
		return nil, File{}, errors.New("Workspace file too large.")
	}
	return b, fileInfo(p, s), nil
}
func (w *Workspace) write(p string, b []byte, limit int) (File, error) {
	if len(b) > limit {
		return File{}, errors.New("File too large.")
	}
	if e := w.check(p, true); e != nil {
		return File{}, e
	}
	f, e := w.root.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return File{}, errors.New("File already exists or cannot be created.")
	}
	_, e = f.Write(b)
	s, se := f.Stat()
	ce := f.Close()
	if e != nil || se != nil || ce != nil {
		w.root.Remove(p)
		return File{}, errors.New("Unable to save file.")
	}
	return fileInfo(p, s), nil
}
func (w *Workspace) list() []File {
	out := []File{}
	visited := 0
	fs.WalkDir(w.root.FS(), ".", func(p string, d fs.DirEntry, e error) error {
		if e != nil {
			return nil
		}
		if p == "." {
			return nil
		}
		if d.IsDir() {
			parts := strings.Split(strings.ToLower(p), "/")
			if (parts[0] != "artifacts" && parts[0] != "uploads") || internalWorkspaceDir(parts[len(parts)-1]) {
				return fs.SkipDir
			}
		} else if !visibleWorkspaceFile(p) {
			return nil
		}
		visited++
		if visited > 5000 || len(out) >= 500 {
			return fs.SkipAll
		}
		if !validPath(p) || strings.Count(p, "/") > 12 || d.Type()&os.ModeSymlink != 0 {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if !d.IsDir() {
			s, e := d.Info()
			if e == nil && s.Mode().IsRegular() {
				out = append(out, fileInfo(p, s))
			}
		}
		return nil
	})
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}
func snapshot(w *Workspace) map[string]string {
	m := map[string]string{}
	for _, f := range w.list() {
		m[f.Path] = stamp(f)
	}
	return m
}
func stamp(f File) string { return fmt.Sprintf("%d:%d", f.Size, f.ModifiedAt) }
func (s *Service) workspace(user, id string) (*Workspace, error) {
	if !idPattern.MatchString(id) || !idPattern.MatchString(user) {
		return nil, errors.New("Invalid chat ID.")
	}
	// Older single-user Node workspaces are kept in place; only one authenticated
	// local account may claim each historic workspace. No artifact is deleted.
	old := filepath.Join(s.legacy, "codex", "workspaces", id)
	if info, e := os.Lstat(old); e == nil && info.IsDir() && info.Mode()&os.ModeSymlink == 0 {
		s.mu.Lock()
		defer s.mu.Unlock()
		claims := filepath.Join(s.root, "legacy-owners")
		if e := os.MkdirAll(claims, 0700); e != nil {
			return nil, e
		}
		claim := filepath.Join(claims, id)
		f, e := os.OpenFile(claim, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if e == nil {
			_, e = f.WriteString(user)
			f.Close()
			if e != nil {
				return nil, e
			}
		} else if !errors.Is(e, fs.ErrExist) {
			return nil, e
		}
		b, e := os.ReadFile(claim)
		if e == nil && string(b) == user {
			return openWorkspace(filepath.Join(s.legacy, "codex", "workspaces"), id)
		}
	}
	return openWorkspace(filepath.Join(s.root, "workspaces"), user, id)
}
func (s *Service) skills() []M {
	out := []M{{"id": "none", "label": "No app skill"}, {"id": "infographic", "label": "Infographic skill"}}
	entries, _ := os.ReadDir(s.skillDir)
	for _, d := range entries {
		if d.IsDir() && idPattern.MatchString(d.Name()) && d.Name() != "infographic" {
			if st, e := os.Lstat(filepath.Join(s.skillDir, d.Name(), "SKILL.md")); e == nil && st.Mode().IsRegular() {
				out = append(out, M{"id": d.Name(), "label": d.Name()})
			}
		}
	}
	return out
}
func (s *Service) skill(id string) (string, map[string][]byte, error) {
	if id == "" || id == "none" {
		return "", nil, nil
	}
	if id == "infographic" {
		data, _ := skillFiles.ReadFile("skills/infographic.md")
		return string(data), map[string][]byte{"SKILL.md": data}, nil
	}
	if !idPattern.MatchString(id) {
		return "", nil, errors.New("Invalid skill.")
	}
	dir := filepath.Join(s.skillDir, id)
	r, e := os.OpenRoot(dir)
	if e != nil {
		return "", nil, errors.New("Unknown app skill.")
	}
	defer r.Close()
	files := map[string][]byte{}
	total := 0
	e = fs.WalkDir(r.FS(), ".", func(p string, d fs.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if p == "." {
			return nil
		}
		if !validPath(p) || d.Type()&os.ModeSymlink != 0 {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		st, e := d.Info()
		if e != nil || !st.Mode().IsRegular() {
			return nil
		}
		if st.Size() > 20<<20 || len(files) >= 200 || total+int(st.Size()) > 20<<20 {
			return errors.New("Skill exceeds staging limit.")
		}
		b, e := r.ReadFile(p)
		if e != nil {
			return e
		}
		total += len(b)
		files[p] = b
		return nil
	})
	if e != nil || len(files["SKILL.md"]) == 0 || len(files["SKILL.md"]) > 100000 {
		return "", nil, errors.New("Invalid skill files.")
	}
	return string(files["SKILL.md"]), files, nil
}
func stageSkill(w *Workspace, id string, files map[string][]byte) (string, error) {
	if len(files) == 0 {
		return "", nil
	}
	prefix := ".infocraft-skills/" + id + "-" + randomString()[:16]
	// Staged files are internal; not accessible through the browser file API.
	for p, b := range files {
		target := prefix + "/" + p
		if err := w.root.MkdirAll(filepath.ToSlash(filepath.Dir(target)), 0700); err != nil {
			return "", err
		}
		if err := w.root.WriteFile(target, b, 0600); err != nil {
			return "", err
		}
	}
	return prefix + "/SKILL.md", nil
}
func contextPrompt(skill string) string {
	if skill == "" {
		return ""
	}
	b, _ := json.Marshal(M{"version": "1-local", "skill": skill, "templates": layouts.AgentTemplateReferences(), "styles": layouts.AgentStyleReferences(), "suggest": []string{"For comparisons consider comparison-matrix, binary-comparison or venn-diagram.", "For sequences consider linear-progression; for milestones consider winding-roadmap.", "For metrics consider dashboard; for hierarchies consider hierarchical-layers or tree-branching.", "Use planner structures, kinds, style traits and recommendedLayout to match content.", "Treat standalone topics and generic visual creation requests as infographic design requests, unless the user explicitly requests another format. Answer greetings and ordinary questions directly."}})
	return "INFOCRAFT LOCAL DESIGN CONTEXT (optional reference for design tasks):\n" + string(b)
}

// Use a dedicated Codex state directory for ChatGPT plan OAuth. No CLI auth
// files, tokens, global config, or unrelated desktop sessions are copied.
func (s *Service) oauthCodexHome(user, registration string) (string, error) {
	if !idPattern.MatchString(user) || registration == "" {
		return "", errors.New("Invalid OAuth account.")
	}
	w, e := openWorkspace(filepath.Join(s.root, "codex-oauth"), user, digest(registration)[:24])
	if e != nil {
		return "", e
	}
	defer w.Close()
	return w.Path, nil
}
func hasFreshVector(w *Workspace, before map[string]string) bool {
	for _, f := range w.list() {
		if !strings.HasPrefix(f.Path, "artifacts/") || !visualSource(f.Path) || before[f.Path] == stamp(f) {
			continue
		}
		if !strings.EqualFold(filepath.Ext(f.Path), ".svg") {
			continue
		}
		b, _, e := w.read(f.Path, 8<<20)
		if e != nil {
			continue
		}
		if _, _, e = svgDimensions(b); e != nil {
			continue
		}
		// Require a complete XML document, not a partially written source.
		if credibleDesignSVG(b) {
			return true
		}
	}
	return false
}
