package markdownx

import (
	"bytes"
	"sync"

	chromahtml "github.com/alecthomas/chroma/v2/formatters/html"
	chromastyles "github.com/alecthomas/chroma/v2/styles"
	"github.com/yuin/goldmark"
	highlighting "github.com/yuin/goldmark-highlighting/v2"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
)

type Heading struct {
	ID    string
	Text  string
	Level int
}

const highlightStyle = "github"

func newMarkdown() goldmark.Markdown {
	return goldmark.New(
		goldmark.WithExtensions(
			extension.GFM,
			highlighting.NewHighlighting(
				highlighting.WithStyle(highlightStyle),
				highlighting.WithFormatOptions(chromahtml.WithClasses(true)),
			),
		),
		goldmark.WithParserOptions(parser.WithAutoHeadingID()),
	)
}

// Render converts markdown to HTML and extracts heading anchors. Raw HTML in
// the source is rendered as-is; callers must only feed trusted local files.
func Render(src []byte) (string, []Heading) {
	md := newMarkdown()
	doc := md.Parser().Parse(text.NewReader(src))
	var headings []Heading
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering || n.Kind() != ast.KindHeading {
			return ast.WalkContinue, nil
		}
		h := n.(*ast.Heading)
		if id, ok := h.AttributeString("id"); ok {
			headings = append(headings, Heading{
				ID:    string(id.([]byte)),
				Text:  headingText(h, src),
				Level: h.Level,
			})
		}
		return ast.WalkContinue, nil
	})
	var buf bytes.Buffer
	if err := md.Renderer().Render(&buf, src, doc); err != nil {
		return "", nil
	}
	return buf.String(), headings
}

func headingText(h *ast.Heading, src []byte) string {
	var b bytes.Buffer
	for c := h.FirstChild(); c != nil; c = c.NextSibling() {
		if t, ok := c.(*ast.Text); ok {
			b.Write(t.Value(src))
			if t.SoftLineBreak() {
				b.WriteString(" ")
			}
		}
	}
	return b.String()
}

var (
	chromaOnce sync.Once
	chromaCSS  string
)

func ChromaCSS() string {
	chromaOnce.Do(func() {
		var buf bytes.Buffer
		err := chromahtml.New(chromahtml.WithClasses(true)).WriteCSS(&buf, chromastyles.Get(highlightStyle))
		if err != nil {
			return
		}
		chromaCSS = buf.String()
	})
	return chromaCSS
}
