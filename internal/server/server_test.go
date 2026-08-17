package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Pastalikek65/docforge/internal/livereload"
	"github.com/Pastalikek65/docforge/internal/search"
)

func testDocs(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	mk := func(rel, content string) {
		full := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mk("index.md", "# Home\n\nwelcome body")
	mk("guide/setup.md", "---\ntitle: Setup\ndescription: Setup steps\n---\n# Setup\n\n```go\ncode()\n```\n")
	mk("guide/nested/deep.md", "# Deep\n")
	mk("draft.md", "---\ndraft: true\n---\n# Draft\n")
	return root
}

func newTestServer(t *testing.T) (*Server, string) {
	t.Helper()
	root := testDocs(t)
	hub := livereload.NewHub()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go hub.Run(ctx)

	s, err := New(Config{
		DocsRoot:   root,
		Title:      "TestDocs",
		Hub:        hub,
		LiveReload: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	return s, root
}

func TestServePageVariants(t *testing.T) {
	s, _ := newTestServer(t)
	for _, path := range []string{"/", "/guide/setup", "/guide/setup.md", "/guide/setup/", "/guide/nested/deep/"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, req)
		if rec.Code != 200 {
			t.Errorf("%s: status = %d, want 200; body: %.200s", path, rec.Code, rec.Body.String())
			continue
		}
		if !strings.Contains(rec.Body.String(), "<h1") {
			t.Errorf("%s: no <h1 in body", path)
		}
	}
}

func TestServePageMetadataAndHighlight(t *testing.T) {
	s, _ := newTestServer(t)
	req := httptest.NewRequest(http.MethodGet, "/guide/setup", nil)
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	body := rec.Body.String()
	if !strings.Contains(body, `content="Setup steps"`) {
		t.Errorf("missing description meta:\n%.400s", body)
	}
	if !strings.Contains(body, "chroma") {
		t.Errorf("missing chroma-highlighting:\n%.400s", body)
	}
	if !strings.Contains(body, `href="/guide/setup"`) {
		t.Error("sidebar missing current page link")
	}
}

func TestPathTraversalBlocked(t *testing.T) {
	s, _ := newTestServer(t)
	paths := []string{
		"/../etc/passwd",
		"/..%2f..%2fetc%2fpasswd",
		"/%2e%2e/etc/passwd",
		"/guide/..%2f..%2fetc%2fpasswd",
	}
	for _, p := range paths {
		req := httptest.NewRequest(http.MethodGet, p, nil)
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, req)
		body := rec.Body.String()
		if strings.Contains(body, "root:") {
			t.Fatalf("%s leaked passwd contents", p)
		}
		if rec.Code != 404 && rec.Code != 400 {
			t.Errorf("%s: status = %d, want 404/400", p, rec.Code)
		}
	}
}

func TestAssetsServed(t *testing.T) {
	s, _ := newTestServer(t)
	req := httptest.NewRequest(http.MethodGet, "/-/assets/style.css", nil)
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("style.css status = %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/css") {
		t.Errorf("content-type = %q", ct)
	}
	if cc := rec.Header().Get("Cache-Control"); !strings.Contains(cc, "max-age") {
		t.Errorf("cache-control = %q", cc)
	}
	if rec.Header().Get("ETag") == "" {
		t.Error("missing ETag")
	}
}

func TestSearchJSONEndpoint(t *testing.T) {
	s, _ := newTestServer(t)
	req := httptest.NewRequest(http.MethodGet, "/-/search.json", nil)
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("status = %d", rec.Code)
	}
	var entries []search.Entry
	if err := json.Unmarshal(rec.Body.Bytes(), &entries); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	var found bool
	for _, e := range entries {
		if e.Path == "guide/setup" {
			found = true
		}
		if e.Path == "draft" {
			t.Fatal("draft leaked into search index")
		}
	}
	if !found {
		t.Fatalf("guide/setup not in index: %+v", entries)
	}
}

func TestUnknownPath404(t *testing.T) {
	s, _ := newTestServer(t)
	req := httptest.NewRequest(http.MethodGet, "/nope/nothing", nil)
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	if rec.Code != 404 {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "Not found") || !strings.Contains(body, "/nope/nothing") {
		t.Errorf("404 body wrong: %.200s", body)
	}
}

func TestReloadUpdatesContent(t *testing.T) {
	s, root := newTestServer(t)

	if err := os.WriteFile(filepath.Join(root, "newpage.md"), []byte("# Fresh\n\nbrand new content"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := s.Reload(); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodGet, "/newpage", nil)
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("status = %d after reload, want 200", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "brand new content") {
		t.Error("new content not served after Reload")
	}

	var entries []search.Entry
	req2 := httptest.NewRequest(http.MethodGet, "/-/search.json", nil)
	rec2 := httptest.NewRecorder()
	s.ServeHTTP(rec2, req2)
	_ = json.Unmarshal(rec2.Body.Bytes(), &entries)
	var found bool
	for _, e := range entries {
		if e.Path == "newpage" {
			found = true
		}
	}
	if !found {
		t.Error("newpage missing from rebuilt search index")
	}
}

func TestMissingDocsRootFailsFast(t *testing.T) {
	_, err := New(Config{DocsRoot: filepath.Join(t.TempDir(), "nope"), Title: "X"})
	if err == nil {
		t.Fatal("want error for missing docs dir")
	}
}
