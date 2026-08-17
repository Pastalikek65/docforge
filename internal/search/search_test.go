package search

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Pastalikek65/docforge/internal/site"
)

func writeDoc(t *testing.T, root, rel, content string) {
	t.Helper()
	full := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestBuildIndex(t *testing.T) {
	root := t.TempDir()
	writeDoc(t, root, "index.md", "---\ntitle: Home\ndescription: Landing page\n---\n# Home\n\nIntro text.\n")
	writeDoc(t, root, "guide/setup.md", "# Setup\n\n## Prereq\n\nInstall first.\n")

	tree, errs := site.Build(root)
	if len(errs) != 0 {
		t.Fatalf("site build errors: %v", errs)
	}

	entries := Build(root, tree)
	if len(entries) != 2 {
		t.Fatalf("entries = %d, want 2: %+v", len(entries), entries)
	}

	homeIdx, setupIdx := -1, -1
	for i := range entries {
		switch entries[i].Path {
		case "":
			homeIdx = i
		case "guide/setup":
			setupIdx = i
		}
	}
	if homeIdx == -1 || setupIdx == -1 {
		t.Fatalf("missing entries: %+v", entries)
	}
	home, setup := entries[homeIdx], entries[setupIdx]
	if home.Title != "Home" {
		t.Errorf("home title = %q", home.Title)
	}
	if !strings.Contains(home.Text, "Intro text") {
		t.Errorf("home text = %q", home.Text)
	}
	if strings.Contains(home.Text, "Landing page") {
		t.Errorf("frontmatter leaked into text: %q", home.Text)
	}
	wantHeadings := []string{"Setup", "Prereq"}
	if len(setup.Headings) != len(wantHeadings) {
		t.Fatalf("setup headings = %v, want %v", setup.Headings, wantHeadings)
	}
}

func TestBuildIndexExcludesCodeFences(t *testing.T) {
	root := t.TempDir()
	writeDoc(t, root, "code.md", "# Page\n\nbefore\n\n```go\nSECRET_TOKEN := 1\n```\n\nafter\n")

	tree, _ := site.Build(root)
	entries := Build(root, tree)
	if len(entries) != 1 {
		t.Fatalf("entries = %d, want 1", len(entries))
	}
	if strings.Contains(entries[0].Text, "SECRET_TOKEN") {
		t.Errorf("code fence content leaked into text: %q", entries[0].Text)
	}
	if !strings.Contains(entries[0].Text, "before") || !strings.Contains(entries[0].Text, "after") {
		t.Errorf("prose around fence missing: %q", entries[0].Text)
	}
}

func TestBuildIndexTextCap(t *testing.T) {
	root := t.TempDir()
	long := strings.Repeat("word ", 2000) // ~10KB
	writeDoc(t, root, "big.md", "# Big\n\n"+long)

	tree, _ := site.Build(root)
	entries := Build(root, tree)
	if len(entries) != 1 {
		t.Fatalf("entries = %d, want 1", len(entries))
	}
	if len(entries[0].Text) > 4096 {
		t.Errorf("text length = %d, want <= 4096", len(entries[0].Text))
	}
}

func TestBuildIndexSkipsDrafts(t *testing.T) {
	root := t.TempDir()
	writeDoc(t, root, "public.md", "# Public\n")
	writeDoc(t, root, "hidden.md", "---\ndraft: true\n---\n# Hidden\n")

	tree, _ := site.Build(root)
	entries := Build(root, tree)
	for _, e := range entries {
		if e.Path == "hidden" {
			t.Fatalf("draft page in index: %+v", e)
		}
	}
	if len(entries) != 1 {
		t.Fatalf("entries = %d, want 1", len(entries))
	}
}

func TestServeJSON(t *testing.T) {
	entries := []Entry{{Path: "a", Title: "A"}}
	b, err := Serve(entries)
	if err != nil {
		t.Fatal(err)
	}
	var round []Entry
	if err := json.Unmarshal(b, &round); err != nil {
		t.Fatalf("Serve output not valid JSON: %v", err)
	}
	if len(round) != 1 || round[0].Path != "a" {
		t.Fatalf("round = %+v", round)
	}
}
