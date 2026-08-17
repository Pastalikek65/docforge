package site

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Pastalikek65/docforge/internal/frontmatter"
	"github.com/Pastalikek65/docforge/internal/markdownx"
)

type Page struct {
	URLPath     string
	RelPath     string
	Title       string
	Description string
	Order       int
	HasOrder    bool
	Draft       bool
}

type Node struct {
	Name     string
	URLPath  string
	Page     *Page
	Children []*Node
}

// Build scans root for markdown files and returns the navigation tree.
// Non-fatal problems (unreadable files) are returned as errors; the tree is
// still built from everything readable.
func Build(root string) (*Node, []error) {
	rootInfo, err := os.Stat(root)
	if err != nil {
		return &Node{}, []error{err}
	}
	b := &builder{}
	node, errs := b.buildDir(root, "", rootInfo)
	return node, errs
}

type builder struct {
	seen []os.FileInfo
}

func (b *builder) buildDir(absDir, relDir string, dirInfo os.FileInfo) (*Node, []error) {
	b.seen = append(b.seen, dirInfo)
	defer func() { b.seen = b.seen[:len(b.seen)-1] }()

	node := &Node{URLPath: relDir}
	if relDir != "" {
		node.Name = humanize(filepath.Base(absDir))
	}

	entries, err := os.ReadDir(absDir)
	if err != nil {
		return node, []error{err}
	}
	var errs []error

	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") {
			continue
		}
		full := filepath.Join(absDir, name)

		if e.Type()&os.ModeSymlink != 0 || e.IsDir() {
			stat, err := os.Stat(full)
			if err != nil {
				continue
			}
			if stat.IsDir() {
				if b.isAncestor(stat) {
					continue
				}
				child, childErrs := b.buildDir(full, joinPath(relDir, name), stat)
				errs = append(errs, childErrs...)
				if child.Page != nil || len(child.Children) > 0 {
					node.Children = append(node.Children, child)
				}
				continue
			}
		}

		if !isMarkdown(name) {
			continue
		}

		page, perr := b.buildPage(full, joinPath(relDir, name))
		if perr != nil {
			errs = append(errs, perr)
			continue
		}
		if page == nil {
			continue
		}
		if name == "index.md" || name == "index.markdown" {
			node.Page = page
		} else {
			node.Children = append(node.Children, &Node{
				Name:    page.Title,
				URLPath: page.URLPath,
				Page:    page,
			})
		}
	}

	if node.Page != nil {
		node.Name = node.Page.Title
	}
	sortChildren(node.Children)
	return node, errs
}

func (b *builder) isAncestor(info os.FileInfo) bool {
	for _, prev := range b.seen {
		if os.SameFile(prev, info) {
			return true
		}
	}
	return false
}

func (b *builder) buildPage(absPath, relPath string) (*Page, error) {
	src, err := os.ReadFile(absPath)
	if err != nil {
		return nil, err
	}
	meta, body := frontmatter.Extract(src)
	if meta.Draft {
		return nil, nil
	}

	title := meta.Title
	if title == "" {
		_, headings := markdownx.Render(body)
		for _, h := range headings {
			if h.Level == 1 {
				title = h.Text
				break
			}
		}
	}
	if title == "" {
		base := strings.TrimSuffix(filepath.Base(relPath), filepath.Ext(relPath))
		title = humanize(base)
	}

	urlPath := strings.TrimSuffix(relPath, filepath.Ext(relPath))
	if base := strings.TrimSuffix(filepath.Base(relPath), filepath.Ext(relPath)); base == "index" {
		urlPath = strings.TrimSuffix(urlPath, "index")
		urlPath = strings.TrimSuffix(urlPath, "/")
	}

	return &Page{
		URLPath:     urlPath,
		RelPath:     relPath,
		Title:       title,
		Description: meta.Description,
		Order:       meta.Order,
		HasOrder:    meta.HasOrder,
	}, nil
}

func sortChildren(nodes []*Node) {
	sort.SliceStable(nodes, func(i, j int) bool {
		a, b := nodes[i], nodes[j]
		aHas, bHas := hasOrder(a), hasOrder(b)
		if aHas && bHas {
			if a.Page.Order != b.Page.Order {
				return a.Page.Order < b.Page.Order
			}
			return displayName(a) < displayName(b)
		}
		if aHas != bHas {
			return aHas
		}
		return displayName(a) < displayName(b)
	})
}

func hasOrder(n *Node) bool {
	return n.Page != nil && n.Page.HasOrder
}

func displayName(n *Node) string {
	if n.Page != nil {
		return n.Page.Title
	}
	return n.Name
}

func isMarkdown(name string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	return ext == ".md" || ext == ".markdown"
}

func joinPath(base, name string) string {
	if base == "" {
		return filepath.ToSlash(name)
	}
	return base + "/" + filepath.ToSlash(name)
}

func humanize(s string) string {
	s = strings.ReplaceAll(s, "-", " ")
	s = strings.ReplaceAll(s, "_", " ")
	words := strings.Fields(s)
	for i, w := range words {
		r := []rune(w)
		words[i] = strings.ToUpper(string(r[0])) + string(r[1:])
	}
	return strings.Join(words, " ")
}
