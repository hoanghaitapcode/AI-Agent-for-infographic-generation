package agents

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"
)

func str(v any) string        { s, _ := v.(string); return s }
func obj(v any) M             { m, _ := v.(map[string]any); return m }
func arr(v any) []any         { a, _ := v.([]any); return a }
func parse(b []byte) M        { var m M; _ = json.Unmarshal(b, &m); return m }
func jsonString(v any) string { b, _ := json.Marshal(v); return string(b) }
func first(v ...string) string {
	for _, s := range v {
		if s != "" {
			return s
		}
	}
	return ""
}
func choice(v string) string {
	if v == "default" {
		return ""
	}
	return v
}

type Options struct{ Model, Reasoning, ServiceTier string }

var efforts = []string{"default", "none", "minimal", "low", "medium", "high", "xhigh"}

func contains(a []string, v string) bool {
	for _, x := range a {
		if x == v {
			return true
		}
	}
	return false
}
func (o Options) validate() error {
	for _, v := range []string{o.Model, o.Reasoning, o.ServiceTier} {
		if v != "" && !optionPattern.MatchString(v) {
			return errors.New("Invalid Codex option.")
		}
	}
	if o.Reasoning != "" && !contains(efforts, o.Reasoning) {
		return errors.New("Unsupported reasoning effort.")
	}
	return nil
}
func (o Options) effort() string {
	e := choice(o.Reasoning)
	m := filepath.Base(o.Model)
	if (m == "" || m == "." || m == "default" || regexp.MustCompile("^gpt-5\\.[23456]").MatchString(m)) && e == "minimal" {
		return "low"
	}
	if m == "gpt-5.1" && e == "xhigh" {
		return "high"
	}
	if m == "gpt-5.1-codex-mini" && e != "" {
		if e == "high" || e == "xhigh" {
			return "high"
		}
		return "medium"
	}
	return e
}
func sandbox() string {
	v := os.Getenv("MINI_CODEX_SANDBOX")
	if contains([]string{"workspace-write", "read-only", "danger-full-access"}, v) {
		return v
	}
	if v == "open-design" && (runtime.GOOS == "windows" || os.Getenv("WSL_DISTRO_NAME") != "" || os.Getenv("OD_CODEX_SANDBOX") == "danger-full-access") {
		return "danger-full-access"
	}
	return "workspace-write"
}
func transport(version string) string {
	v := strings.ToLower(first(os.Getenv("CODEX_TRANSPORT"), os.Getenv("OD_CODEX_TRANSPORT")))
	if v == "" || v == "app-server" {
		return "app-server"
	}
	if v == "auto" {
		var major, minor, patch int
		match := regexp.MustCompile("[0-9]+\\.[0-9]+\\.[0-9]+").FindString(version)
		fmt.Sscanf(match, "%d.%d.%d", &major, &minor, &patch)
		if major > 0 || minor >= 95 {
			return "app-server"
		}
	}
	return "exec-json"
}
func searchDirs() []string {
	home, _ := os.UserHomeDir()
	dirs := filepath.SplitList(os.Getenv("PATH"))
	for _, p := range []string{".local/bin", "bin", ".bun/bin", ".cargo/bin", ".volta/bin", ".asdf/shims", ".local/share/mise/shims", ".nix-profile/bin", ".npm-global/bin"} {
		dirs = append(dirs, filepath.Join(home, p))
	}
	for _, e := range []string{"NPM_CONFIG_PREFIX", "PNPM_HOME", "NVM_HOME", "NVM_SYMLINK"} {
		if p := os.Getenv(e); p != "" {
			dirs = append(dirs, p, filepath.Join(p, "bin"))
		}
	}
	if p := os.Getenv("APPDATA"); p != "" {
		dirs = append(dirs, filepath.Join(p, "npm"))
	}
	if p := os.Getenv("LOCALAPPDATA"); p != "" {
		dirs = append(dirs, filepath.Join(p, "pnpm"), filepath.Join(p, "Microsoft", "WindowsApps"))
	}
	for _, p := range []string{filepath.Join(home, ".nvm", "versions", "node"), filepath.Join(home, ".local", "share", "fnm", "node-versions")} {
		entries, _ := os.ReadDir(p)
		for _, e := range entries {
			if e.IsDir() {
				dirs = append(dirs, filepath.Join(p, e.Name(), "bin"), filepath.Join(p, e.Name(), "installation", "bin"))
			}
		}
	}
	if runtime.GOOS != "windows" {
		dirs = append(dirs, "/opt/homebrew/bin", "/usr/local/bin", "/usr/bin")
	}
	return dirs
}
func executable(p string) bool {
	if !filepath.IsAbs(p) {
		return false
	}
	s, e := os.Stat(p)
	if e != nil || !s.Mode().IsRegular() {
		return false
	}
	if runtime.GOOS == "windows" {
		return contains([]string{".exe", ".com", ".cmd", ".bat"}, strings.ToLower(filepath.Ext(p)))
	}
	return s.Mode()&0111 != 0
}
func candidates(agent string) []string {
	name := agent
	if agent == "antigravity" {
		name = "agy"
	}
	override := os.Getenv("AGENT_" + strings.ToUpper(agent) + "_BIN")
	if agent == "codex" {
		override = first(os.Getenv("CODEX_BIN"), override)
	}
	var paths []string
	if override != "" {
		home, _ := os.UserHomeDir()
		if strings.HasPrefix(override, "~/") || strings.HasPrefix(override, "~\\") {
			override = filepath.Join(home, override[2:])
		}
		paths = append(paths, strings.Trim(override, "\""))
	}
	names := []string{name}
	if runtime.GOOS == "windows" {
		names = []string{name + ".exe", name + ".cmd", name + ".bat"}
	}
	for _, dir := range searchDirs() {
		for _, n := range names {
			paths = append(paths, filepath.Join(strings.Trim(dir, "\""), n))
		}
	}
	if agent == "codex" && runtime.GOOS == "darwin" {
		paths = append(paths, "/Applications/Codex.app/Contents/Resources/codex")
	}
	out := []string{}
	seen := map[string]bool{}
	add := func(p string) {
		if executable(p) && !seen[strings.ToLower(p)] {
			seen[strings.ToLower(p)] = true
			out = append(out, p)
		}
	}
	for _, p := range paths {
		if !executable(p) {
			continue
		}
		if agent == "codex" && contains([]string{".cmd", ".bat", ""}, strings.ToLower(filepath.Ext(p))) {
			f, e := os.Open(p)
			if e == nil {
				b, _ := io.ReadAll(io.LimitReader(f, 64000))
				f.Close()
				if strings.Contains(strings.ReplaceAll(string(b), "\\", "/"), "@openai/codex") {
					arch := "x86_64"
					if runtime.GOARCH == "arm64" {
						arch = "aarch64"
					}
					triple := arch + "-unknown-linux-musl"
					exe := "codex"
					if runtime.GOOS == "windows" {
						triple = arch + "-pc-windows-msvc"
						exe += ".exe"
					} else if runtime.GOOS == "darwin" {
						triple = arch + "-apple-darwin"
					}
					for dir := filepath.Dir(p); dir != filepath.Dir(dir); dir = filepath.Dir(dir) {
						scoped := filepath.Join(dir, "node_modules", "@openai")
						entries, _ := os.ReadDir(scoped)
						for _, entry := range entries {
							if strings.HasPrefix(entry.Name(), "codex") {
								add(filepath.Join(scoped, entry.Name(), "vendor", triple, "codex", exe))
								add(filepath.Join(scoped, entry.Name(), "vendor", triple, "path", exe))
							}
						}
					}
				}
			}
		}
		add(p)
	}
	return out
}

// CaptureCLIEnvironment is called before the API loads backend/.env.
// The local CLI must use its own shell credentials or its official login,
// not accidentally consume InfoCraft's image/planning provider keys.
var startupProviderEnv map[string]string

func CaptureCLIEnvironment() {
	startupProviderEnv = map[string]string{}
	for _, line := range os.Environ() {
		k, v, ok := strings.Cut(line, "=")
		if ok {
			startupProviderEnv[envKey(k)] = v
		}
	}
}
func envKey(k string) string {
	if runtime.GOOS == "windows" {
		return strings.ToUpper(k)
	}
	return k
}
func providerValue(k string) string {
	if k == "" {
		return ""
	}
	if startupProviderEnv == nil {
		return os.Getenv(k)
	}
	return startupProviderEnv[envKey(k)]
}

// Do not inherit InfoCraft's database, MCP, email, application image or other
// backend credentials. Provider-specific CLI env and explicitly configured
// Codex custom provider env_key remain supported.
func cliEnv(bin, agent, token string) []string {
	allowed := map[string]bool{}
	providerKeys := []string{}
	for _, k := range []string{"PATH", "HOME", "USER", "LOGNAME", "SHELL", "TMPDIR", "TMP", "TEMP", "LANG", "LC_ALL", "TERM", "COLORTERM", "SYSTEMROOT", "WINDIR", "COMSPEC", "PATHEXT", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "HOMEDRIVE", "HOMEPATH", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_CACHE_HOME", "HTTP_PROXY", "HTTPS_PROXY", "NO_PROXY", "SSL_CERT_FILE", "SSL_CERT_DIR", "NODE_EXTRA_CA_CERTS", "CODEX_HOME", "CLAUDE_CONFIG_DIR", "GEMINI_CLI_HOME", "PROGRAMFILES", "PROGRAMFILES(X86)", "PROGRAMW6432", "COMMONPROGRAMFILES", "COMMONPROGRAMFILES(X86)", "PROGRAMDATA", "PUBLIC", "NUMBER_OF_PROCESSORS", "PROCESSOR_ARCHITECTURE"} {
		allowed[k] = true
	}
	if token == "" {
		switch agent {
		case "codex":
			providerKeys = append(providerKeys, "CODEX_API_KEY", "OPENAI_API_KEY")
			if k := customProviderKey(); k != "" && !strings.HasPrefix(strings.ToUpper(k), "INFOCRAFT_") && !strings.Contains(strings.ToUpper(k), "DATABASE") {
				providerKeys = append(providerKeys, k)
			}
		case "claude":
			providerKeys = append(providerKeys, "ANTHROPIC_API_KEY", "ANTHROPIC_BASE_URL", "ANTHROPIC_AUTH_TOKEN", "CLAUDE_CODE_OAUTH_TOKEN")
		case "gemini":
			providerKeys = append(providerKeys, "GEMINI_API_KEY", "GOOGLE_API_KEY", "GOOGLE_APPLICATION_CREDENTIALS", "GOOGLE_GENAI_USE_VERTEXAI", "GOOGLE_CLOUD_PROJECT", "GOOGLE_CLOUD_LOCATION")
		}
	}
	out := []string{}
	for _, line := range os.Environ() {
		k, _, _ := strings.Cut(line, "=")
		if allowed[strings.ToUpper(k)] && !strings.EqualFold(k, "PATH") {
			out = append(out, line)
		}
	}
	for _, key := range providerKeys {
		if v := providerValue(key); v != "" {
			out = append(out, key+"="+v)
		}
	}
	dirs := append([]string{filepath.Dir(bin)}, searchDirs()...)
	out = append(out, "PATH="+strings.Join(dirs, string(os.PathListSeparator)))
	if token != "" {
		out = append(out, "ACCESS_TOKEN="+token)
	}
	return out
}
func customProviderKey() string {
	h, _ := os.UserHomeDir()
	b, e := os.ReadFile(filepath.Join(first(os.Getenv("CODEX_HOME"), filepath.Join(h, ".codex")), "config.toml"))
	if e != nil || len(b) > 1<<20 {
		return ""
	}
	section, provider := "", ""
	keys := map[string]string{}
	for _, l := range strings.Split(string(b), "\n") {
		l = strings.TrimSpace(l)
		if strings.HasPrefix(l, "[") && strings.Contains(l, "]") {
			section = strings.TrimSpace(strings.SplitN(l[1:], "]", 2)[0])
			continue
		}
		k, v, ok := strings.Cut(l, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.Trim(strings.TrimSpace(strings.SplitN(v, "#", 2)[0]), "\"'")
		if section == "" && k == "model_provider" {
			provider = v
		}
		if strings.HasPrefix(section, "model_providers.") && k == "env_key" && regexp.MustCompile("^[A-Za-z_][A-Za-z0-9_]*$").MatchString(v) {
			keys[strings.TrimPrefix(section, "model_providers.")] = v
		}
	}
	return keys[provider]
}
func commonArgs(sb string) []string {
	a := []string{"-c", "allow_login_shell=false", "-c", "shell_environment_policy.inherit=\"all\"", "-c", "shell_environment_policy.ignore_default_excludes=true", "-c", "shell_environment_policy.include_only=" + jsonString([]string{"PATH", "HOME", "USER", "LOGNAME", "SHELL", "TMPDIR", "TMP", "TEMP", "LANG", "LC_ALL", "TERM", "COLORTERM", "SYSTEMROOT", "COMSPEC", "PATHEXT", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "HOMEDRIVE", "HOMEPATH"}), "-c", "tools.update_plan.enabled=true"}
	if os.Getenv("CODEX_DISABLE_PLUGINS") == "1" || os.Getenv("OD_CODEX_DISABLE_PLUGINS") == "1" {
		a = append(a, "--disable", "plugins")
	}
	if sb == "workspace-write" && (os.Getenv("MINI_CODEX_NETWORK") == "1" || os.Getenv("MINI_CODEX_SANDBOX") == "open-design") {
		a = append(a, "-c", "sandbox_workspace_write.network_access=true")
	}
	if v := os.Getenv("MINI_CODEX_WEB_SEARCH"); contains([]string{"live", "cached", "disabled"}, v) {
		a = append(a, "-c", "web_search="+jsonString(v))
	}
	return a
}
func appArgs(sb string, plan bool, mode string, native bool) []string {
	a := append([]string{"app-server"}, commonArgs(sb)...)
	if plan {
		a = append(a, "--listen", "stdio://", "-c", "model_provider=\"openai_chatgpt_plan\"", "-c", "model_providers.openai_chatgpt_plan.name=\"ChatGPT plan\"", "-c", "model_providers.openai_chatgpt_plan.base_url=\"https://api.openai.com/v1\"", "-c", "model_providers.openai_chatgpt_plan.env_key=\"ACCESS_TOKEN\"", "-c", "model_providers.openai_chatgpt_plan.wire_api=\"responses\"", "-c", "model_providers.openai_chatgpt_plan.requires_openai_auth=false", "-c", "model_providers.openai_chatgpt_plan.supports_websockets=false", "-c", "features.tool_search=false", "-c", "features.image_generation=false", "-c", "features.apps=false")
	}
	if !plan && mode != "" {
		a = append(a, "-c", fmt.Sprintf("features.image_generation=%t", native))
	}
	return a
}
func execArgs(sb, cwd string, o Options, resume string, images []string) []string {
	a := []string{"exec", "--json", "--skip-git-repo-check", "--sandbox", sb, "-C", cwd}
	if resume != "" {
		a = []string{"exec", "resume", "--json", "--skip-git-repo-check", "-c", "sandbox_mode=" + jsonString(sb)}
	}
	a = append(a, commonArgs(sb)...)
	a = append(a, "-c", "approval_policy=\"never\"", "-c", "model_reasoning_summary=\"detailed\"")
	if v := choice(o.Model); v != "" {
		a = append(a, "--model", v)
	}
	if v := o.effort(); v != "" {
		a = append(a, "-c", "model_reasoning_effort="+jsonString(v))
	}
	if v := choice(o.ServiceTier); v != "" {
		a = append(a, "-c", "service_tier="+jsonString(v))
	}
	for _, p := range images {
		a = append(a, "--image", p)
	}
	if resume != "" {
		a = append(a, resume)
	}
	return a
}

type cappedBuffer struct {
	mu  sync.Mutex
	b   bytes.Buffer
	max int
}

func (b *cappedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.b.Len()+len(p) > b.max {
		return 0, errors.New("CLI output limit exceeded.")
	}
	return b.b.Write(p)
}
func (b *cappedBuffer) String() string { b.mu.Lock(); defer b.mu.Unlock(); return b.b.String() }
func command(ctx context.Context, bin, agent, cwd, token string, args []string) (*exec.Cmd, error) {
	c, e := platformCommand(ctx, bin, args)
	if e != nil {
		return nil, e
	}
	c.Dir = cwd
	c.Env = cliEnv(bin, agent, token)
	c.WaitDelay = 3 * time.Second
	return c, nil
}
func capture(ctx context.Context, bin, agent, cwd, input string, args ...string) (string, string, error) {
	c, e := command(ctx, bin, agent, cwd, "", args)
	if e != nil {
		return "", "", e
	}
	out := &cappedBuffer{max: 4 << 20}
	stderr := &cappedBuffer{max: 64 << 10}
	c.Stdout = out
	c.Stderr = stderr
	c.Stdin = strings.NewReader(input)
	e = c.Run()
	return out.String(), stderr.String(), e
}

type detection struct {
	Bin, Version, Transport string
	Auth                    *bool
	Models                  []M
	Diagnostics             []M
	Checked                 time.Time
}

func ptr(v bool) *bool { return &v }
func reasoningOptions() []M {
	res := []M{}
	for _, e := range efforts {
		res = append(res, M{"id": e, "label": e})
	}
	return res
}
func fallbackModels() []M {
	res := []M{{"id": "default", "label": "Default"}, {"id": "gpt-5.5", "label": "gpt-5.5", "serviceTierOptions": []M{{"id": "priority", "label": "Fast"}}}}
	for _, v := range []string{"gpt-5.4", "gpt-5.4-mini", "gpt-5.3-codex", "gpt-5.1", "gpt-5.1-codex-mini", "gpt-5-codex", "gpt-5", "o3", "o4-mini"} {
		res = append(res, M{"id": v, "label": v})
	}
	return res
}
func parseModels(raw string) []M {
	var v any
	if json.Unmarshal([]byte(raw), &v) != nil {
		return nil
	}
	entries := arr(v)
	if entries == nil {
		entries = arr(obj(v)["models"])
	}
	res := []M{{"id": "default", "label": "Default"}}
	seen := map[string]bool{"default": true}
	for _, raw := range entries {
		r := obj(raw)
		id := strings.TrimSpace(first(str(r["slug"]), str(r["id"])))
		if str(r["visibility"]) == "hidden" || !optionPattern.MatchString(id) || seen[id] {
			continue
		}
		seen[id] = true
		m := M{"id": id, "label": first(str(r["display_name"]), str(r["name"]), id)}
		tiers := []M{}
		for _, raw := range arr(r["service_tiers"]) {
			t := obj(raw)
			id := str(t["id"])
			if optionPattern.MatchString(id) {
				tiers = append(tiers, M{"id": id, "label": first(str(t["name"]), str(t["label"]), id)})
			}
		}
		if len(tiers) == 0 {
			for _, t := range arr(r["additional_speed_tiers"]) {
				if strings.EqualFold(str(t), "fast") {
					tiers = append(tiers, M{"id": "priority", "label": "Fast"})
					break
				}
			}
		}
		if len(tiers) > 0 {
			m["serviceTierOptions"] = tiers
		}
		levels := arr(r["supported_reasoning_levels"])
		if levels == nil {
			levels = arr(r["reasoningOptions"])
		}
		opts := []M{}
		for _, raw := range levels {
			e := first(str(raw), str(obj(raw)["effort"]), str(obj(raw)["id"]))
			if contains(efforts, e) {
				opts = append(opts, M{"id": e, "label": e})
			}
		}
		if len(opts) > 0 {
			m["reasoningOptions"] = opts
		}
		res = append(res, m)
	}
	if len(res) == 1 {
		return nil
	}
	return res
}
func (s *Service) detect(ctx context.Context, agent string, force bool) detection {
	s.mu.Lock()
	d, ok := s.detections[agent]
	s.mu.Unlock()
	if !force && ok && d.Bin != "" && time.Since(d.Checked) < 30*time.Second {
		return d
	}
	d = detection{Checked: time.Now(), Diagnostics: []M{}}
	for _, p := range candidates(agent) {
		c, cancel := context.WithTimeout(ctx, 5*time.Second)
		out, stderr, e := capture(c, p, agent, s.probe, "", "--version")
		cancel()
		if e == nil {
			d.Bin = p
			d.Version = strings.Split(strings.TrimSpace(first(out, stderr)), "\n")[0]
			break
		}
		if ctx.Err() != nil {
			break
		}
	}
	if d.Bin == "" {
		d.Auth = ptr(false)
		d.Diagnostics = append(d.Diagnostics, M{"message": "CLI not found or not executable. Install it, check PATH, or configure its binary."})
		return d
	}
	if agent == "codex" {
		d.Transport = transport(d.Version)
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			if providerValue("CODEX_API_KEY") != "" || providerValue("OPENAI_API_KEY") != "" || providerValue(customProviderKey()) != "" {
				d.Auth = ptr(true)
				return
			}
			c, cancel := context.WithTimeout(ctx, 5*time.Second)
			defer cancel()
			out, stderr, e := capture(c, d.Bin, agent, s.probe, "", "login", "status")
			if e == nil {
				d.Auth = ptr(true)
			} else if classify(out+stderr).kind == "auth_missing" || strings.Contains(strings.ToLower(out+stderr), "logged out") {
				d.Auth = ptr(false)
			}
		}()
		go func() {
			defer wg.Done()
			c, cancel := context.WithTimeout(ctx, 5*time.Second)
			defer cancel()
			out, _, e := capture(c, d.Bin, agent, s.probe, "", "debug", "models")
			if e == nil {
				d.Models = parseModels(out)
			}
		}()
		wg.Wait()
		if d.Models == nil {
			d.Models = fallbackModels()
			d.Diagnostics = append(d.Diagnostics, M{"message": "Live model catalog unavailable; showing fallback hints."})
		}
		if d.Auth == nil {
			d.Diagnostics = append(d.Diagnostics, M{"message": "Could not verify CLI authentication; use Test connection."})
		} else if !*d.Auth {
			d.Diagnostics = append(d.Diagnostics, M{"message": "Sign in with codex login, then rescan."})
		}
	} else if agent != "gemini" {
		args := []string{"auth", "status"}
		if agent == "antigravity" {
			args = []string{"login", "--status"}
		}
		c, cancel := context.WithTimeout(ctx, 5*time.Second)
		_, _, e := capture(c, d.Bin, agent, s.probe, "", args...)
		cancel()
		d.Auth = ptr(e == nil)
	}
	s.mu.Lock()
	s.detections[agent] = d
	s.mu.Unlock()
	return d
}
func loginCommand(agent string) string {
	switch agent {
	case "codex":
		return "codex login"
	case "claude":
		return "claude auth login"
	case "gemini":
		return "gemini (choose Sign in with Google)"
	default:
		return "agy login"
	}
}
func (s *Service) cliStatus(ctx context.Context, agent string) M {
	d := s.detect(ctx, agent, true)
	s.mu.Lock()
	pending := s.logins[agent]
	s.mu.Unlock()
	m := M{"agent": agent, "installed": d.Bin != "", "authenticated": d.Auth, "version": d.Version, "loginCommand": loginCommand(agent), "loginPending": pending}
	if agent == "codex" {
		m["info"] = M{"version": d.Version, "models": d.Models, "reasoningOptions": reasoningOptions(), "diagnostics": d.Diagnostics, "transport": d.Transport}
	}
	return m
}
func (s *Service) startLogin(ctx context.Context, agent string) error {
	d := s.detect(ctx, agent, false)
	if d.Bin == "" {
		return errors.New("CLI not found. Install it first.")
	}
	s.mu.Lock()
	if s.logins[agent] {
		s.mu.Unlock()
		return nil
	}
	s.logins[agent] = true
	s.mu.Unlock()
	args := []string{"login"}
	if agent == "claude" {
		args = []string{"auth", "login"}
	}
	go func() {
		defer func() { s.mu.Lock(); delete(s.logins, agent); delete(s.detections, agent); s.mu.Unlock() }()
		c, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		_, _, _ = capture(c, d.Bin, agent, s.probe, "", args...)
	}()
	return nil
}

type TurnResult struct {
	Answer, Thread string
	Handoff        bool
}

func localTurn(ctx context.Context, bin, agent, cwd, prompt, resume string) (TurnResult, error) {
	var args []string
	switch agent {
	case "claude":
		args = []string{"-p", "--input-format", "text", "--output-format", "json", "--tools", ""}
	case "gemini":
		args = []string{"--output-format", "stream-json", "--approval-mode", "default", "--extensions", "none"}
	default:
		args = []string{"--input-format", "stream-json", "--output-format", "stream-json"}
		prompt = jsonString(M{"event": "user", "message": M{"content": prompt}}) + "\n"
	}
	if resume != "" && agent != "antigravity" {
		args = append(args, "--resume", resume)
	}
	c, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	out, stderr, e := capture(c, bin, agent, cwd, prompt, args...)
	if e != nil {
		if c.Err() != nil {
			return TurnResult{}, c.Err()
		}
		return TurnResult{}, classify(stderr)
	}
	r := TurnResult{}
	if agent == "claude" {
		m := parse([]byte(out))
		if m["is_error"] == true {
			return r, errors.New("Claude did not return a successful response.")
		}
		r.Answer = str(m["result"])
		r.Thread = str(m["session_id"])
	} else if agent == "gemini" {
		success := false
		for _, l := range strings.Split(out, "\n") {
			m := parse([]byte(l))
			switch str(m["type"]) {
			case "init":
				r.Thread = str(m["session_id"])
			case "message":
				if m["role"] == "assistant" {
					r.Answer += str(m["content"])
				}
			case "result":
				success = m["status"] == "success"
			}
		}
		if !success {
			m := parse([]byte(out))
			if m["error"] == nil {
				r.Answer = str(m["response"])
			} else {
				r.Answer = ""
			}
		}
	} else {
		for _, l := range strings.Split(out, "\n") {
			m := parse([]byte(l))
			if m["event"] == "result" {
				if result := obj(m["result"]); result["status"] == "SUCCESS" {
					r.Answer = first(str(result["response"]), r.Answer)
				} else {
					r.Answer = ""
				}
			} else if step := obj(m["step_update"]); step["step_type"] == "agent_response" {
				r.Answer += str(step["text_delta"])
			}
		}
	}
	r.Answer = strings.TrimSpace(r.Answer)
	if !idPattern.MatchString(r.Thread) {
		r.Thread = ""
	}
	if r.Answer == "" {
		return r, errors.New("Agent returned no successful response.")
	}
	return r, nil
}
func scanJSON(r io.Reader, handle func(M) error) error {
	return scanJSONLimit(r, 4<<20, handle)
}
func scanJSONLimit(r io.Reader, limit int, handle func(M) error) error {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 65536), limit)
	for sc.Scan() {
		if m := parse(sc.Bytes()); m != nil {
			if e := handle(m); e != nil {
				return e
			}
		}
	}
	return sc.Err()
}
