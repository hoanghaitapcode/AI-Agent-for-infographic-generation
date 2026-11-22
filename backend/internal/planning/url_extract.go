package planning

import (
	"bytes"
	"regexp"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// extractorVersion is fixed for the life of this extractor; provenance records
// it so later consumers know exactly which pipeline produced the text.
const extractorVersion = "s4-url-v1"

const (
	minArticleCodePoints = 100
	maxTitleCodePoints   = 200
)

// ExtractedArticle is the normalized, inert article text that becomes (or
// previews as) a Source. It never contains executable markup.
type ExtractedArticle struct {
	Title          string
	TitleTruncated bool
	Text           string
}

// boilerplateTags are removed before scoring: nothing executable, embedded or
// navigational survives into the extraction.
var boilerplateTags = map[atom.Atom]bool{
	atom.Script: true, atom.Style: true, atom.Noscript: true, atom.Template: true,
	atom.Iframe: true, atom.Svg: true, atom.Canvas: true, atom.Object: true, atom.Embed: true,
	atom.Nav: true, atom.Footer: true, atom.Header: true, atom.Form: true, atom.Aside: true,
	atom.Button: true, atom.Input: true, atom.Select: true, atom.Textarea: true,
	atom.Dialog: true, atom.Menu: true,
}

// boilerplateWords are the words that mark ads, chrome and widgets when they
// appear at the edge of a class/id token: the token is exactly the word, the
// word followed by "-" or "_", or "-" or "_" followed by the word. Hyphens
// inside a token belong to the token, so a feature-flag class like
// "vector-feature-language-in-header-enabled" never matches "header".
var boilerplateWords = []string{
	"ad", "ads", "advert", "advertisement", "banner", "cookie", "consent",
	"popup", "modal", "newsletter", "subscribe", "share", "social", "related",
	"comment", "sidebar", "breadcrumb", "menu", "pagination", "promo",
	"header", "footer", "nav",
}

// structuralRoots must never be removed: stripping <html>, <head> or <body>
// would discard the entire document.
var structuralRoots = map[atom.Atom]bool{
	atom.Html: true, atom.Head: true, atom.Body: true,
}

var (
	horizontalSpace = regexp.MustCompile(`[\t\f\v  　]+`)
	lineEdges       = regexp.MustCompile(` *[\n] *`)
	verticalRuns    = regexp.MustCompile(`\n{3,}`)
	controlBytes    = regexp.MustCompile("[\x00-\x08\x0b\x0c\x0e-\x1f\x7f]")
)

// extractArticle turns a decoded HTML document into normalized article text.
// Parsing is inert (no script or resource execution is possible through this
// path); the result is plain Unicode text only.
func extractArticle(document []byte) (ExtractedArticle, error) {
	root, err := html.Parse(bytes.NewReader(document))
	if err != nil {
		return ExtractedArticle{}, urlFail("article_not_extractable", "The page could not be read as HTML.", false)
	}
	title, truncated := pageTitle(root)
	stripBoilerplate(root)
	candidate := bestCandidate(root)
	if candidate == nil {
		return ExtractedArticle{}, urlFail("article_not_extractable", "No article content was found on the page.", false)
	}
	if linkRatio(candidate) > 0.6 {
		return ExtractedArticle{}, urlFail("article_not_extractable", "The page is mostly menus and links, not an article.", false)
	}
	text := normalizeArticle(strings.Join(paragraphTexts(candidate), "\n\n"))
	codePoints := utf8.RuneCountInString(text)
	switch {
	case codePoints < minArticleCodePoints:
		return ExtractedArticle{}, urlFail("article_not_extractable", "The page does not contain a readable article.", false)
	case codePoints > 50_000 || len(text) > 512<<10:
		return ExtractedArticle{}, urlFail("source_too_large", "The article exceeds the source size limit.", false)
	}
	return ExtractedArticle{Title: title, TitleTruncated: truncated, Text: text}, nil
}

// pageTitle prefers the heading inside the article, then any heading, then the
// document title. It is read before boilerplate stripping so headings inside
// <header> elements are not lost. The stored title is capped at 200 code
// points with a visible truncation flag.
func pageTitle(root *html.Node) (string, bool) {
	var headingInArticle, headingAny, documentTitle string
	var walk func(*html.Node, bool)
	walk = func(node *html.Node, inArticle bool) {
		if node.Type == html.ElementNode {
			switch node.DataAtom {
			case atom.Article, atom.Main:
				inArticle = true
			case atom.H1:
				text := inlineText(node)
				if inArticle && headingInArticle == "" {
					headingInArticle = text
				}
				if headingAny == "" && !boilerplateContainer(node) {
					headingAny = text
				}
			case atom.Title:
				if documentTitle == "" {
					documentTitle = inlineText(node)
				}
			}
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child, inArticle)
		}
	}
	walk(root, false)
	title := firstNonEmpty(headingInArticle, headingAny, documentTitle)
	title = normalizeTitle(title)
	if utf8.RuneCountInString(title) > maxTitleCodePoints {
		runes := []rune(title)
		title = strings.TrimSpace(string(runes[:maxTitleCodePoints]))
		return title, true
	}
	return title, false
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

func boilerplateContainer(node *html.Node) bool {
	for current := node; current != nil; current = current.Parent {
		if current.Type == html.ElementNode && boilerplateTags[current.DataAtom] {
			return true
		}
	}
	return false
}

func normalizeTitle(title string) string {
	title = controlBytes.ReplaceAllString(title, "")
	title = horizontalSpace.ReplaceAllString(title, " ")
	title = strings.ReplaceAll(title, "\n", " ")
	return strings.TrimSpace(title)
}

// stripBoilerplate removes navigational, advertising and executable subtrees.
func stripBoilerplate(root *html.Node) {
	var candidates []*html.Node
	var walk func(*html.Node)
	walk = func(node *html.Node) {
		if node.Type == html.ElementNode && !structuralRoots[node.DataAtom] {
			if boilerplateTags[node.DataAtom] {
				candidates = append(candidates, node)
				return
			}
			// A class/id match never discards semantic article content: some
			// layouts wrap the whole article column in a container whose name
			// looks like chrome (e.g. vnexpress uses "sidebar-1" for the main
			// column). Tags in boilerplateTags stay unconditional.
			if matchesBoilerplateClass(node) && !containsSemanticArticle(node) {
				candidates = append(candidates, node)
				return
			}
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(root)
	for _, node := range candidates {
		// Defense in depth: a structural root is never removed even if it
		// somehow became a candidate.
		if structuralRoots[node.DataAtom] || node.Parent == nil {
			continue
		}
		node.Parent.RemoveChild(node)
	}
}

// containsSemanticArticle reports whether the subtree is, or holds, a
// semantic <article> or <main> element.
func containsSemanticArticle(node *html.Node) bool {
	if node.Type == html.ElementNode && (node.DataAtom == atom.Article || node.DataAtom == atom.Main) {
		return true
	}
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		if containsSemanticArticle(child) {
			return true
		}
	}
	return false
}

// matchesBoilerplateClass reports whether any class token (space-separated)
// or the whole id value marks the node as boilerplate.
func matchesBoilerplateClass(node *html.Node) bool {
	for _, attribute := range node.Attr {
		switch attribute.Key {
		case "class":
			for _, token := range strings.Fields(attribute.Val) {
				if matchesBoilerplateToken(token) {
					return true
				}
			}
		case "id":
			if matchesBoilerplateToken(attribute.Val) {
				return true
			}
		}
	}
	return false
}

// matchesBoilerplateToken applies the edge rule: the word alone, as a prefix
// followed by "-" or "_", or as a suffix preceded by "-" or "_". A word only
// in the middle of a token (e.g. "header" in "feature-header-enabled") does
// not match.
func matchesBoilerplateToken(token string) bool {
	lower := strings.ToLower(token)
	for _, word := range boilerplateWords {
		if strings.HasPrefix(lower, word) {
			rest := lower[len(word):]
			if rest == "" || rest[0] == '-' || rest[0] == '_' {
				return true
			}
		}
		if strings.HasSuffix(lower, "-"+word) || strings.HasSuffix(lower, "_"+word) {
			return true
		}
	}
	return false
}

// bestCandidate scores every element by its paragraph mass discounted by link
// density, preferring <article>/<main>. The whole body therefore loses to an
// inner article whenever the page is mostly menu and links.
func bestCandidate(root *html.Node) *html.Node {
	var best *html.Node
	var bestScore float64
	var walk func(*html.Node)
	walk = func(node *html.Node) {
		if node.Type == html.ElementNode && node.DataAtom != atom.Html && node.DataAtom != atom.Head {
			text, pText, linkText := measure(node)
			if pText > 0 && text > 0 {
				linkDensity := float64(linkText) / float64(text)
				score := float64(pText) * (1 - linkDensity)
				if node.DataAtom == atom.Article || node.DataAtom == atom.Main {
					score *= 1.5
				}
				if score > bestScore {
					best, bestScore = node, score
				}
			}
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(root)
	return best
}

// measure returns the visible byte length of the subtree, the part of it that
// belongs to <p> elements, and the part inside links.
func measure(node *html.Node) (text, pText, linkText int) {
	if node.Type == html.TextNode {
		return len(node.Data), 0, 0
	}
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		childText, childP, childLink := measure(child)
		text += childText
		pText += childP
		linkText += childLink
	}
	if node.Type == html.ElementNode {
		switch node.DataAtom {
		case atom.P:
			pText = text
		case atom.A:
			linkText = text
		}
	}
	return text, pText, linkText
}

func linkRatio(node *html.Node) float64 {
	text, _, linkText := measure(node)
	if text == 0 {
		return 1
	}
	return float64(linkText) / float64(text)
}

// paragraphTexts collects normalized <p> contents in document order.
func paragraphTexts(candidate *html.Node) []string {
	paragraphs := []string{}
	var walk func(*html.Node)
	walk = func(node *html.Node) {
		if node.Type == html.ElementNode && node.DataAtom == atom.P {
			if text := normalizeInline(inlineText(node)); text != "" {
				paragraphs = append(paragraphs, text)
			}
			return
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(candidate)
	return paragraphs
}

// inlineText renders the text of a subtree, keeping <br> as a line break.
func inlineText(node *html.Node) string {
	var builder strings.Builder
	var walk func(*html.Node)
	walk = func(current *html.Node) {
		switch current.Type {
		case html.TextNode:
			builder.WriteString(current.Data)
		case html.ElementNode:
			if current.DataAtom == atom.Br {
				builder.WriteString("\n")
				return
			}
			for child := current.FirstChild; child != nil; child = child.NextSibling {
				walk(child)
			}
		}
	}
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		walk(child)
	}
	return builder.String()
}

// normalizeInline collapses horizontal runs for one paragraph.
func normalizeInline(text string) string {
	text = controlBytes.ReplaceAllString(text, "")
	text = horizontalSpace.ReplaceAllString(text, " ")
	return strings.TrimSpace(text)
}

// normalizeArticle applies the contract normalization: Unicode kept as-is,
// CRLF→LF, horizontal whitespace collapsed, blank runs reduced, edges trimmed.
func normalizeArticle(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	text = controlBytes.ReplaceAllString(text, "")
	text = horizontalSpace.ReplaceAllString(text, " ")
	text = lineEdges.ReplaceAllString(text, "\n")
	// Re-pad paragraph breaks that horizontal collapsing may have thinned.
	text = verticalRuns.ReplaceAllString(text, "\n\n")
	return strings.TrimSpace(text)
}
