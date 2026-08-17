package render

import (
	"fmt"
	"html"
	"html/template"
	"net/http"
	"strings"

	"github.com/Pastalikek65/docforge/internal/markdownx"
	"github.com/Pastalikek65/docforge/internal/site"
)

type Crumb struct {
	Label string
	Path  string
}

type PageData struct {
	SiteTitle   string
	Title       string
	Description string
	Content     string
	Tree        *site.Node
	ActivePath  string
	LiveReload  bool
}

type Renderer struct {
	page     *template.Template
	notFound *template.Template
}

func New(_ string) *Renderer {
	funcs := template.FuncMap{
		"raw":   func(s string) template.HTML { return template.HTML(s) },
		"crumb": Crumbs,
	}
	page := template.Must(template.New("page").Funcs(funcs).Parse(pageTemplate))
	nf := template.Must(template.New("notfound").Funcs(funcs).Parse(notFoundTemplate))
	return &Renderer{page: page, notFound: nf}
}

func (r *Renderer) Page(w http.ResponseWriter, req *http.Request, data PageData) {
	view := struct {
		PageData
		Sidebar template.HTML
		Crumbs  []Crumb
		CodeCSS template.CSS
	}{
		PageData: data,
		Sidebar:  template.HTML(RenderSidebar(data.Tree, data.ActivePath)),
		Crumbs:   Crumbs(data.ActivePath),
		CodeCSS:  template.CSS(markdownx.ChromaCSS()),
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_ = r.page.Execute(w, view)
}

func (r *Renderer) NotFound(w http.ResponseWriter, req *http.Request, siteTitle string, tree *site.Node, liveReload bool) {
	if siteTitle == "" {
		siteTitle = "Documentation"
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusNotFound)
	view := struct {
		SiteTitle  string
		Path       string
		Sidebar    template.HTML
		LiveReload bool
	}{
		SiteTitle:  siteTitle,
		Path:       req.URL.Path,
		Sidebar:    template.HTML(RenderSidebar(tree, "")),
		LiveReload: liveReload,
	}
	_ = r.notFound.Execute(w, view)
}

func Crumbs(urlPath string) []Crumb {
	crumbs := []Crumb{{Label: "Home", Path: "/"}}
	if urlPath == "" {
		return crumbs
	}
	parts := strings.Split(urlPath, "/")
	acc := ""
	for _, p := range parts {
		if acc == "" {
			acc = p
		} else {
			acc += "/" + p
		}
		crumbs = append(crumbs, Crumb{
			Label: humanize(p),
			Path:  "/" + acc,
		})
	}
	return crumbs
}

// RenderSidebar builds the navigation HTML for the whole tree, marking the
// active page with the df-active class.
func RenderSidebar(tree *site.Node, activePath string) string {
	if tree == nil {
		return ""
	}
	var b strings.Builder
	b.WriteString(`<ul class="df-nav">`)
	writeNode(&b, tree, activePath, true)
	b.WriteString(`</ul>`)
	return b.String()
}

func writeNode(b *strings.Builder, n *site.Node, activePath string, isRoot bool) {
	if !isRoot {
		open := containsPath(n, activePath)
		if len(n.Children) > 0 && n.Page != nil {
			b.WriteString(`<li class="df-nav-section"><details`)
			if open {
				b.WriteString(` open`)
			}
			fmt.Fprintf(b, `><summary><a href="/%s">%s</a></summary><ul>`,
				n.Page.URLPath, html.EscapeString(n.Page.Title))
			for _, c := range n.Children {
				writeNode(b, c, activePath, false)
			}
			b.WriteString(`</ul></details></li>`)
			return
		}
		if len(n.Children) > 0 {
			b.WriteString(`<li class="df-nav-section"><details`)
			if open {
				b.WriteString(` open`)
			}
			fmt.Fprintf(b, `><summary>%s</summary><ul>`, html.EscapeString(n.Name))
			for _, c := range n.Children {
				writeNode(b, c, activePath, false)
			}
			b.WriteString(`</ul></details></li>`)
			return
		}
		if n.Page != nil {
			cls := ""
			if n.Page.URLPath == activePath {
				cls = ` class="df-active"`
			}
			fmt.Fprintf(b, `<li><a href="/%s"%s>%s</a></li>`,
				n.Page.URLPath, cls, html.EscapeString(n.Page.Title))
			return
		}
		return
	}
	if n.Page != nil {
		cls := ""
		if n.Page.URLPath == activePath {
			cls = ` class="df-active"`
		}
		fmt.Fprintf(b, `<li><a href="/"%s>%s</a></li>`,
			cls, html.EscapeString(titleOr(n.Page.Title, "Home")))
	}
	for _, c := range n.Children {
		writeNode(b, c, activePath, false)
	}
}

func containsPath(n *site.Node, activePath string) bool {
	if n.Page != nil && n.Page.URLPath == activePath {
		return true
	}
	for _, c := range n.Children {
		if containsPath(c, activePath) {
			return true
		}
	}
	return false
}

func titleOr(s, fallback string) string {
	if s == "" {
		return fallback
	}
	return s
}

func humanize(s string) string {
	words := strings.Fields(strings.ReplaceAll(strings.ReplaceAll(s, "-", " "), "_", " "))
	for i, w := range words {
		words[i] = strings.ToUpper(w[:1]) + w[1:]
	}
	return strings.Join(words, " ")
}
