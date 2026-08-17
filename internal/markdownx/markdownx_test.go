package markdownx

import (
	"strings"
	"testing"
)

func TestGFMExtensions(t *testing.T) {
	cases := []struct {
		name    string
		src     string
		contain string
	}{
		{"table", "| a | b |\n|---|---|\n| 1 | 2 |\n", "<table>"},
		{"strikethrough", "~~gone~~", "<del>gone</del>"},
		{"task list", "- [x] done\n- [ ] todo", `<input checked="" disabled="" type="checkbox">`},
		{"autolink", "see https://example.com now", `href="https://example.com"`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			html, _ := Render([]byte(tc.src))
			if !strings.Contains(html, tc.contain) {
				t.Errorf("Render(%q) missing %q:\n%s", tc.src, tc.contain, html)
			}
		})
	}
}

func TestCodeHighlighting(t *testing.T) {
	src := "```go\nfunc main() {}\n```\n"
	html, _ := Render([]byte(src))
	if !strings.Contains(html, `class="chroma"`) {
		t.Errorf("missing chroma wrapper:\n%s", html)
	}
	if !strings.Contains(html, "<pre") {
		t.Errorf("missing pre tag:\n%s", html)
	}
}

func TestRawHTMLEscaped(t *testing.T) {
	html, _ := Render([]byte("<script>alert(1)</script>"))
	if strings.Contains(html, "<script>") {
		t.Errorf("raw script tag not sanitized:\n%s", html)
	}
	if !strings.Contains(html, "raw HTML omitted") && !strings.Contains(html, "&lt;script&gt;") {
		t.Errorf("script tag should be omitted or escaped:\n%s", html)
	}
}

func TestHeadingIDsAndExtraction(t *testing.T) {
	src := "# Hello World\n\ntext\n\n## Hello World\n\n### Sub Section\n"
	html, headings := Render([]byte(src))

	if !strings.Contains(html, `id="hello-world"`) {
		t.Errorf("missing heading id hello-world:\n%s", html)
	}
	if !strings.Contains(html, `id="hello-world-1"`) {
		t.Errorf("duplicate heading should get -1 suffix:\n%s", html)
	}
	if !strings.Contains(html, `id="sub-section"`) {
		t.Errorf("missing heading id sub-section:\n%s", html)
	}

	want := []Heading{
		{ID: "hello-world", Text: "Hello World", Level: 1},
		{ID: "hello-world-1", Text: "Hello World", Level: 2},
		{ID: "sub-section", Text: "Sub Section", Level: 3},
	}
	if len(headings) != len(want) {
		t.Fatalf("headings = %+v, want %+v", headings, want)
	}
	for i := range want {
		if headings[i] != want[i] {
			t.Errorf("heading[%d] = %+v, want %+v", i, headings[i], want[i])
		}
	}
}

func TestHeadingIDsResetPerRender(t *testing.T) {
	html1, _ := Render([]byte("# Dup\n"))
	html2, _ := Render([]byte("# Dup\n"))
	if !strings.Contains(html1, `id="dup"`) || !strings.Contains(html2, `id="dup"`) {
		t.Errorf("id state leaked between renders:\n%s\n%s", html1, html2)
	}
}

func TestChromaCSS(t *testing.T) {
	css := ChromaCSS()
	if css == "" {
		t.Fatal("ChromaCSS empty")
	}
	if !strings.Contains(css, ".chroma") || !strings.Contains(css, "background") {
		t.Errorf("ChromaCSS looks wrong: %.100s...", css)
	}
	if css != ChromaCSS() {
		t.Error("ChromaCSS not memoized")
	}
}
