package site

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFile(t *testing.T, root, rel, content string) {
	t.Helper()
	full := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestBuildNestedHierarchy(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "index.md", "# Home\n\nwelcome")
	writeFile(t, root, "guide/index.md", "---\ntitle: Guides\n---\nall guides")
	writeFile(t, root, "guide/setup.md", "# Setup\n\nsteps")
	writeFile(t, root, "guide/advanced/config.md", "---\ntitle: Config\n---\nbody")

	tree, errs := Build(root)
	if len(errs) != 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	if tree.Page == nil || tree.Page.Title != "Home" || tree.Page.URLPath != "" {
		t.Fatalf("root page wrong: %+v", tree.Page)
	}
	if len(tree.Children) != 1 {
		t.Fatalf("root children = %d, want 1", len(tree.Children))
	}
	guide := tree.Children[0]
	if guide.Name != "Guides" {
		t.Errorf("guide name = %q, want Guides (from index frontmatter)", guide.Name)
	}
	if guide.Page == nil || guide.Page.URLPath != "guide" {
		t.Errorf("guide landing page wrong: %+v", guide.Page)
	}
	if len(guide.Children) != 2 {
		t.Fatalf("guide children = %d, want 2", len(guide.Children))
	}

	advanced := findChild(t, guide, "advanced")
	cfg := findChild(t, advanced, "config")
	if cfg.Page.Title != "Config" {
		t.Errorf("config title = %q, want Config", cfg.Page.Title)
	}
	if cfg.Page.URLPath != "guide/advanced/config" {
		t.Errorf("config URLPath = %q", cfg.Page.URLPath)
	}
	if cfg.Page.RelPath != "guide/advanced/config.md" {
		t.Errorf("config RelPath = %q", cfg.Page.RelPath)
	}
}

func findChild(t *testing.T, n *Node, name string) *Node {
	t.Helper()
	for _, c := range n.Children {
		if strings.EqualFold(c.Name, name) || (c.Page != nil && strings.EqualFold(c.Page.Title, name)) {
			return c
		}
	}
	t.Fatalf("child %q not found in %+v", name, childNames(n))
	return nil
}

func childNames(n *Node) []string {
	var out []string
	for _, c := range n.Children {
		out = append(out, c.Name)
	}
	return out
}

func TestBuildOrdering(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "b.md", "# B")
	writeFile(t, root, "a.md", "---\norder: 2\n---\n# A")
	writeFile(t, root, "c.md", "---\norder: 1\n---\n# C")
	writeFile(t, root, "zz.md", "# Z")

	tree, errs := Build(root)
	if len(errs) != 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	var got []string
	for _, c := range tree.Children {
		got = append(got, c.Page.Title)
	}
	want := []string{"C", "A", "B", "Z"} // ordered pages first (order asc), then alphabetical
	for i := range want {
		if i >= len(got) || got[i] != want[i] {
			t.Fatalf("order = %v, want %v", got, want)
		}
	}
}

func TestBuildDraftExcluded(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "index.md", "# Home")
	writeFile(t, root, "secret.md", "---\ntitle: Secret\ndraft: true\n---\nhidden")
	writeFile(t, root, "public.md", "# Public")

	tree, errs := Build(root)
	if len(errs) != 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	for _, c := range tree.Children {
		if c.Page != nil && c.Page.Title == "Secret" {
			t.Fatalf("draft page leaked into tree")
		}
	}
	if len(tree.Children) != 1 {
		t.Fatalf("children = %d, want 1 (only public)", len(tree.Children))
	}
}

func TestBuildTitleFallbacks(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "no-heading.md", "just text, no heading")
	tree, _ := Build(root)
	if len(tree.Children) != 1 {
		t.Fatalf("children = %d, want 1", len(tree.Children))
	}
	got := tree.Children[0].Page.Title
	if got != "No Heading" {
		t.Errorf("title = %q, want humanized %q", got, "No Heading")
	}
}

func TestBuildHumanizedSectionName(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "api-reference/endpoint.md", "# Endpoint")
	tree, errs := Build(root)
	if len(errs) != 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	if len(tree.Children) != 1 {
		t.Fatalf("children = %d, want 1", len(tree.Children))
	}
	if tree.Children[0].Name != "Api Reference" {
		t.Errorf("section name = %q, want %q", tree.Children[0].Name, "Api Reference")
	}
}

func TestBuildEmptyDir(t *testing.T) {
	root := t.TempDir()
	tree, errs := Build(root)
	if len(errs) != 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	if tree == nil || len(tree.Children) != 0 || tree.Page != nil {
		t.Fatalf("empty dir should give bare root node, got %+v", tree)
	}
}

func TestBuildSkipsDotAndUnderscoreDirs(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "keep.md", "# Keep")
	writeFile(t, root, ".git/config.md", "# Hidden")
	writeFile(t, root, "_drafts/wip.md", "# WIP")
	writeFile(t, root, ".hidden.md", "# Dotfile")

	tree, _ := Build(root)
	if len(tree.Children) != 1 {
		t.Fatalf("children = %+v, want only keep.md", childNames(tree))
	}
	if tree.Children[0].Page.Title != "Keep" {
		t.Errorf("title = %q", tree.Children[0].Page.Title)
	}
}

func TestBuildSymlinkLoopSafe(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "real/page.md", "# Page")
	loop := filepath.Join(root, "real", "loop")
	if err := os.Symlink(root, loop); err != nil {
		t.Skipf("symlink unsupported: %v", err)
	}
	tree, errs := Build(root)
	if len(errs) != 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	real := findChild(t, tree, "real")
	if len(real.Children) != 1 {
		t.Fatalf("loop dir should be skipped, children = %v", childNames(real))
	}
}

func TestBuildUnreadableFileReportsError(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "ok.md", "# OK")
	writeFile(t, root, "bad.md", "# Bad")
	if err := os.Chmod(filepath.Join(root, "bad.md"), 0o000); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chmod(filepath.Join(root, "bad.md"), 0o644) }()
	if os.Geteuid() == 0 {
		t.Skip("root can read anything; chmod trick does not apply")
	}
	_, errs := Build(root)
	if len(errs) == 0 {
		t.Fatal("want an error for unreadable file")
	}
}
