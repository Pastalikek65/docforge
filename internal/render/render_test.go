package render

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Pastalikek65/docforge/internal/site"
)

func testTree() *site.Node {
	return &site.Node{
		Name: "",
		Page: &site.Page{URLPath: "", Title: "Home"},
		Children: []*site.Node{
			{
				Name: "Guide",
				Page: nil,
				Children: []*site.Node{
					{Name: "Install", URLPath: "guide/install", Page: &site.Page{URLPath: "guide/install", Title: "Install"}},
					{Name: "Config", URLPath: "guide/config", Page: &site.Page{URLPath: "guide/config", Title: "Config"}},
				},
			},
		},
	}
}

func TestRenderPage(t *testing.T) {
	r := New("DocForge")
	rec := httptest.NewRecorder()
	data := PageData{
		SiteTitle:   "DocForge",
		Title:       "Install",
		Description: "How to install",
		Content:     "<h1>Install</h1>",
		Tree:        testTree(),
		ActivePath:  "guide/install",
		LiveReload:  true,
	}
	req := httptest.NewRequest(http.MethodGet, "/guide/install", nil)
	r.Page(rec, req, data)

	body := rec.Body.String()
	if rec.Code != 200 {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	checks := map[string]string{
		"title":       "<title>Install · DocForge</title>",
		"description": `content="How to install"`,
		"h1":          "<h1>Install</h1>",
		"sidebar":     "df-nav",
		"active":      `df-active`,
		"livereload":  `data-livereload="1"`,
		"search":      `id="df-search"`,
		"script":      "/-/assets/app.js",
	}
	for name, want := range checks {
		if !strings.Contains(body, want) {
			t.Errorf("%s: missing %q", name, want)
		}
	}
	if !strings.Contains(body, `href="/guide/install"`) {
		t.Error("sidebar link to current page missing")
	}
	if !strings.Contains(body, ".chroma") {
		t.Error("chroma code CSS not injected")
	}
}

func TestRenderPageEscapesUserContent(t *testing.T) {
	r := New("DocForge")
	rec := httptest.NewRecorder()
	data := PageData{
		SiteTitle:  "DocForge",
		Title:      `<script>alert("t")</script>`,
		Content:    "<p>ok</p>",
		Tree:       testTree(),
		ActivePath: "x",
	}
	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	r.Page(rec, req, data)

	body := rec.Body.String()
	if strings.Contains(body, `<script>alert("t")</script>`) {
		t.Fatal("title not escaped")
	}
}

func TestRenderNotFound(t *testing.T) {
	r := New("DocForge")
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/missing/page", nil)
	r.NotFound(rec, req, "DocForge", testTree(), false)

	if rec.Code != 404 {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "missing/page") {
		t.Error("404 should include requested path")
	}
	if !strings.Contains(body, "Not found") {
		t.Error("404 should say Not found")
	}
}

func TestRenderNotFoundEscapesPath(t *testing.T) {
	r := New("DocForge")
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/<b>bad</b>", nil)
	r.NotFound(rec, req, "DocForge", testTree(), false)
	body := rec.Body.String()
	if strings.Contains(body, "<b>bad</b>") {
		t.Fatal("404 did not escape path")
	}
}

func TestCrumbs(t *testing.T) {
	crumbs := Crumbs("guide/advanced/config")
	want := []Crumb{
		{Label: "Home", Path: "/"},
		{Label: "Guide", Path: "/guide"},
		{Label: "Advanced", Path: "/guide/advanced"},
		{Label: "Config", Path: "/guide/advanced/config"},
	}
	if len(crumbs) != len(want) {
		t.Fatalf("crumbs = %+v, want %+v", crumbs, want)
	}
	for i := range want {
		if crumbs[i] != want[i] {
			t.Fatalf("crumb[%d] = %+v, want %+v", i, crumbs[i], want[i])
		}
	}
}

func TestCrumbsRoot(t *testing.T) {
	crumbs := Crumbs("")
	if len(crumbs) != 1 || crumbs[0].Path != "/" {
		t.Fatalf("crumbs = %+v", crumbs)
	}
}
