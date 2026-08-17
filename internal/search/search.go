package search

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/Pastalikek65/docforge/internal/frontmatter"
	"github.com/Pastalikek65/docforge/internal/site"
)

const maxText = 4096

type Entry struct {
	Path     string   `json:"path"`
	Title    string   `json:"title"`
	Headings []string `json:"headings"`
	Text     string   `json:"text"`
}

// Build walks the navigation tree and produces one searchable entry per
// non-draft page. Body text is stripped of code fences and capped.
func Build(root string, tree *site.Node) []Entry {
	var out []Entry
	var walk func(n *site.Node)
	walk = func(n *site.Node) {
		if n.Page != nil {
			out = append(out, buildEntry(root, n.Page))
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(tree)
	return out
}

func buildEntry(root string, p *site.Page) Entry {
	src, err := os.ReadFile(filepath.Join(root, p.RelPath))
	if err != nil {
		return Entry{Path: p.URLPath, Title: p.Title}
	}
	_, body := frontmatter.Extract(src)
	headings, text := extract(body)
	return Entry{
		Path:     p.URLPath,
		Title:    p.Title,
		Headings: headings,
		Text:     capText(text),
	}
}

// extract strips fenced code blocks, returns heading lines and prose text.
func extract(body []byte) ([]string, string) {
	var headings []string
	var text strings.Builder
	inFence := false
	for _, line := range strings.Split(string(body), "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		if h, ok := headingText(trimmed); ok {
			headings = append(headings, h)
			continue
		}
		if trimmed != "" {
			if text.Len() > 0 {
				text.WriteByte(' ')
			}
			text.WriteString(strings.Join(strings.Fields(trimmed), " "))
		}
	}
	return headings, collapseSpace(text.String())
}

func headingText(line string) (string, bool) {
	if !strings.HasPrefix(line, "#") {
		return "", false
	}
	level := 0
	for level < len(line) && level < 6 && line[level] == '#' {
		level++
	}
	if level >= len(line) || line[level] != ' ' {
		return "", false
	}
	return strings.TrimSpace(line[level:]), true
}

func collapseSpace(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func capText(s string) string {
	if len(s) <= maxText {
		return s
	}
	cut := s[:maxText]
	if i := strings.LastIndexByte(cut, ' '); i > 0 {
		cut = cut[:i]
	}
	return cut
}

// Serve marshals entries to JSON for the /-/search.json endpoint.
func Serve(entries []Entry) ([]byte, error) {
	return json.Marshal(entries)
}
