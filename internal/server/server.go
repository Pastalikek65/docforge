package server

import (
	"fmt"
	"hash/fnv"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/Pastalikek65/docforge/assets"
	"github.com/Pastalikek65/docforge/internal/frontmatter"
	"github.com/Pastalikek65/docforge/internal/livereload"
	"github.com/Pastalikek65/docforge/internal/markdownx"
	"github.com/Pastalikek65/docforge/internal/render"
	"github.com/Pastalikek65/docforge/internal/search"
	"github.com/Pastalikek65/docforge/internal/site"
)

type Config struct {
	DocsRoot   string
	Title      string
	Hub        *livereload.Hub
	LiveReload bool
	Logf       func(format string, args ...any)
}

type docEntry struct {
	page     *site.Page
	html     string
}

type snapshot struct {
	tree       *site.Node
	pages      map[string]*docEntry
	searchJSON []byte
}

type Server struct {
	cfg      Config
	renderer *render.Renderer

	mu   sync.RWMutex
	snap *snapshot
}

func New(cfg Config) (*Server, error) {
	if cfg.Logf == nil {
		cfg.Logf = func(string, ...any) {}
	}
	info, err := os.Stat(cfg.DocsRoot)
	if err != nil || !info.IsDir() {
		return nil, fmt.Errorf("docs directory %q is not accessible: %w", cfg.DocsRoot, err)
	}
	s := &Server{cfg: cfg, renderer: render.New(cfg.Title)}
	if err := s.Reload(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Server) Reload() error {
	start := time.Now()
	root, err := filepath.Abs(s.cfg.DocsRoot)
	if err != nil {
		return err
	}
	tree, errs := site.Build(root)
	pages := make(map[string]*docEntry)
	var walk func(n *site.Node)
	walk = func(n *site.Node) {
		if n.Page != nil {
			entry, rerr := s.renderPage(root, n.Page)
			if rerr != nil {
				s.cfg.Logf("render %s: %v", n.Page.RelPath, rerr)
			} else {
				pages[n.Page.URLPath] = entry
			}
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(tree)

	searchJSON, _ := search.Serve(search.Build(root, tree))

	snap := &snapshot{tree: tree, pages: pages, searchJSON: searchJSON}
	s.mu.Lock()
	s.snap = snap
	s.mu.Unlock()
	s.cfg.Logf("rebuild: %d pages in %s (%d warnings)", len(pages), time.Since(start).Round(time.Millisecond), len(errs))
	for _, e := range errs {
		s.cfg.Logf("warning: %v", e)
	}
	return nil
}

func (s *Server) renderPage(root string, p *site.Page) (*docEntry, error) {
	src, err := os.ReadFile(filepath.Join(root, p.RelPath))
	if err != nil {
		return nil, err
	}
	_, body := frontmatter.Extract(src)
	html, _ := markdownx.Render(body)
	return &docEntry{page: p, html: html}, nil
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	path := r.URL.Path
	switch {
	case path == "/-/ws":
		s.handleWS(w, r)
		return
	case strings.HasPrefix(path, "/-/assets/"):
		s.handleAsset(w, r, strings.TrimPrefix(path, "/-/assets/"))
		return
	case path == "/-/search.json":
		s.handleSearch(w)
		return
	}
	s.handlePage(w, r, path)
}

func (s *Server) handleWS(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Hub == nil || !s.cfg.LiveReload {
		http.NotFound(w, r)
		return
	}
	if err := s.cfg.Hub.Upgrade(w, r); err != nil {
		s.cfg.Logf("ws upgrade: %v", err)
	}
}

var assetTable = map[string]struct {
	data []byte
	mime string
}{
	"style.css":   {assets.StyleCSS, "text/css; charset=utf-8"},
	"app.js":      {assets.AppJS, "application/javascript; charset=utf-8"},
	"favicon.svg": {assets.FaviconSVG, "image/svg+xml"},
}

func (s *Server) handleAsset(w http.ResponseWriter, r *http.Request, name string) {
	a, ok := assetTable[name]
	if !ok {
		http.NotFound(w, r)
		return
	}
	h := fnv.New32a()
	_, _ = h.Write(a.data)
	etag := fmt.Sprintf(`"%x"`, h.Sum32())
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("Content-Type", a.mime)
	w.Header().Set("Cache-Control", "public, max-age=3600")
	w.Header().Set("ETag", etag)
	_, _ = w.Write(a.data)
}

func (s *Server) handleSearch(w http.ResponseWriter) {
	s.mu.RLock()
	data := s.snap.searchJSON
	s.mu.RUnlock()
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(data)
}

func (s *Server) handlePage(w http.ResponseWriter, r *http.Request, path string) {
	urlPath, ok := normalizePath(path)
	if !ok {
		http.NotFound(w, r)
		return
	}
	s.mu.RLock()
	snap := s.snap
	s.mu.RUnlock()

	entry, found := snap.pages[urlPath]
	if !found {
		s.renderer.NotFound(w, r, s.cfg.Title, snap.tree, s.cfg.LiveReload)
		return
	}
	s.renderer.Page(w, r, render.PageData{
		SiteTitle:   s.cfg.Title,
		Title:       entry.page.Title,
		Description: entry.page.Description,
		Content:     entry.html,
		Tree:        snap.tree,
		ActivePath:  urlPath,
		LiveReload:  s.cfg.LiveReload,
	})
}

// normalizePath strips the leading slash, trailing slash and .md suffix.
// It rejects traversal attempts and NUL bytes.
func normalizePath(p string) (string, bool) {
	if !strings.HasPrefix(p, "/") {
		return "", false
	}
	p = strings.TrimPrefix(p, "/")
	p = strings.TrimSuffix(p, "/")
	p = strings.TrimSuffix(p, ".md")
	if p == "" {
		return "", true
	}
	if strings.Contains(p, "..") || strings.Contains(p, "\\") || strings.Contains(p, "\x00") {
		return "", false
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == "" || strings.HasPrefix(seg, ".") {
			return "", false
		}
	}
	return p, true
}
