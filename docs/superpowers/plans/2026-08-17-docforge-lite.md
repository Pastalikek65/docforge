# DocForge-Lite Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A single static Go binary that serves a directory of Markdown files as a styled HTML documentation site with automatic sidebar navigation, client-side search, and live reload over WebSockets.

**Architecture:** Pure Go `net/http` server. On boot and on every fsnotify change, the docs directory is scanned into an immutable `*site.Tree` and a search index, swapped atomically under an `RWMutex`. All CSS/JS/favicon embedded via `go:embed`. WebSocket hub broadcasts `{"type":"reload"}` after each swap.

**Tech Stack:** Go 1.24 · goldmark v1.8.5 + goldmark-highlighting v2.0.0-20230729083705 (chroma v2.20.0 — v2.27.0 rejected: requires Go 1.25 toolchain) · gorilla/websocket v1.5.3 · fsnotify v1.10.1 · gopkg.in/yaml.v3 · html/template · standard library `net/http`.

**Spec:** `docs/superpowers/specs/2026-08-17-docforge-lite-design.md`

## Global Constraints

- `CGO_ENABLED=0` for every build/test target (host is aarch64 with CGO default-on; dynamic binary otherwise).
- `GOFLAGS=-p=1` and `GOMAXPROCS=1` on this host in Makefile/CI (low-RAM, toolchain segfaults otherwise).
- Go module: `github.com/Pastalikek65/docforge` (matches prior repos' naming; adjust if remote differs — local-only for now).
- Integration/integration tests use 15s budgets minimum (host swaps heavily).
- No external runtime file dependencies: all served assets come from `go:embed`.
- Default bind `127.0.0.1` (explicit opt-in for `0.0.0.0`).
- No comments in code unless explaining a non-obvious gotcha.
- One commit per task, TDD red→green within each task.

---

### Task 1: Project scaffold, Makefile, embedded assets

**Files:**
- Create: `go.mod` (module `github.com/Pastalikek65/docforge`, go 1.24)
- Create: `.gitignore`
- Create: `Makefile`
- Create: `assets/embed.go`, `assets/embed_test.go`
- Create: `assets/style.css`, `assets/app.js`, `assets/favicon.svg`

- [ ] **Step 1: go.mod + deps**
  Run `go mod init github.com/Pastalikek65/docforge`, then `go get` pinned versions: goldmark@v1.8.5, goldmark-highlighting/v2@latest (resolves pseudo-version v2.0.0-20230729083705-37449abec8cc — no tags exist), chroma/v2@v2.20.0, gorilla/websocket@v1.5.3, fsnotify/fsnotify@v1.10.1, yaml.v3@v3.0.1. Use `GOTOOLCHAIN=local` (chroma newer than v2.20 demands Go 1.25).

- [ ] **Step 2: Failing embed test**

```go
// assets/embed_test.go
package assets

import "testing"

func TestAssetsEmbedded(t *testing.T) {
	for name, b := range map[string][]byte{
		"style.css":   StyleCSS,
		"app.js":      AppJS,
		"favicon.svg": FaviconSVG,
	} {
		if len(b) == 0 {
			t.Fatalf("%s embedded empty", name)
		}
	}
	if FS == nil { t.Fatal("FS nil") }
}
```

- [ ] **Step 3: Implement embed**
  `assets/embed.go`: `//go:embed style.css app.js favicon.svg` — expose `FS fs.FS = embedded`, `StyleCSS`, `AppJS`, `FaviconSVG` []byte.
  `style.css`: ~250-line clean docs theme — CSS custom properties, light/dark via `prefers-color-scheme`, fixed sidebar (collapsible < 800px), `.df-search` input, `.df-overlay` search results panel, content max-width 46rem, chroma code blocks with `.highlight` background + horizontal scroll, `code` inline styling, tables bordered, task-list checkboxes.
  `app.js`: placeholder exporting nothing (real client in Task 7; keep it a no-op IIFE so embed is non-trivial).
  `favicon.svg`: simple rounded-square "D" mark, inline SVG.

- [ ] **Step 4: Makefile**

```makefile
BIN := bin/docforge
GOFLAGS := -p=1
TESTFLAGS := -p=1 -count=1

build:
	CGO_ENABLED=0 GOFLAGS="$(GOFLAGS)" go build -trimpath -ldflags "-s -w" -o $(BIN) ./cmd/docforge
test:
	CGO_ENABLED=0 GOFLAGS="$(GOFLAGS)" go test $(TESTFLAGS) ./...
vet:
	CGO_ENABLED=0 go vet ./...
lint:
	CGO_ENABLED=0 /root/go25bin/golangci-lint run ./...
cross:
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags "-s -w" -o $(BIN)-linux-arm64 ./cmd/docforge
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o $(BIN)-linux-amd64 ./cmd/docforge
clean:
	rm -rf bin
.PHONY: build test vet lint cross clean
```

- [ ] **Step 5: verify** — `make test` (assets test passes), `make vet` clean, `git commit`.

---

### Task 2: Frontmatter extractor (`internal/frontmatter`)

**Files:**
- Create: `internal/frontmatter/frontmatter.go`, `internal/frontmatter/frontmatter_test.go`

**Interfaces:**
- Produces: `frontmatter.Meta` struct and `frontmatter.Extract(src []byte) (Meta, []byte)`

```go
type Meta struct {
	Title       string `yaml:"title"`
	Description string `yaml:"description"`
	Order       int    `yaml:"order"`
	HasOrder    bool   `yaml:"-"`
	Draft       bool   `yaml:"draft"`
}
func Extract(src []byte) (Meta, []byte)
```

Semantics: frontmatter must start at byte 0 as `---\n` (tolerate BOM/CRLF), end at a line that is `---` (or `...`); if absent, returns zero Meta and src unchanged. YAML unmarshal failure: zero Meta + src unchanged (caller logs at debug level). `HasOrder` true only when `order:` key present (yaml.v3: decode into struct with `Order *int`).

- [ ] **Step 1: Failing tests (table-driven)**
  Cases: no frontmatter; title-only; order sets HasOrder; draft true; malformed YAML → zero meta + original src; CRLF line endings; BOM prefix; unterminated block (no closing `---`) → treated as no frontmatter; `...` terminator.

- [ ] **Step 2: Run — FAIL.**
- [ ] **Step 3: Implement** (~80 lines: `bytes.HasPrefix` checks, manual line scan for terminator — do not regex; `yaml.Unmarshal` into helper struct with `Order *int`).
- [ ] **Step 4: Run — PASS. `go vet`.**
- [ ] **Step 5: Commit.**

---

### Task 3: Markdown engine (`internal/markdownx`)

**Files:**
- Create: `internal/markdownx/markdownx.go`, `internal/markdownx/markdownx_test.go`

**Interfaces:**
- Produces: `markdownx.Heading{ID, Text string, Level int}`, `markdownx.Render(src []byte) (string, []Heading)`, `markdownx.ChromaCSS() string`

```go
type Heading struct { ID, Text string; Level int }
func Render(src []byte) (string, []Heading)
func ChromaCSS() string
```

Implementation:
- goldmark v1.8 API pinned: `goldmark.New(goldmark.WithExtensions(extension.GFM, highlighting.NewHighlighting(highlighting.WithStyle("github"), ...))` — **verify exact constructor signatures against the resolved versions before finalizing imports** (`godoc`/source of installed modules).
- Heading IDs: custom `parser.IDs` implementation producing GitHub-style slugs (lowercase, spaces→`-`, strip punctuation, dedupe with `-1`, `-2` suffixes), registered via `parser.WithIDs(&slugger)` where slugger is created per Render call (stateful dedup map).
- Headings extracted by walking the AST (`md.Parser().Parse`) before render — reuse text content via `ast.Text` concatenation.
- Chroma CSS: once, `chromahtml.New(chromahtml.WithClasses(true)).WriteCSS` with the chosen style; memoized in package var.
- Raw HTML: goldmark default (no `WithUnsafe`) escapes HTML blocks — assert in test.

- [ ] **Step 1: Failing tests**
  - GFM table renders `<table>`; strikethrough `<del>`; task-list checkboxes; autolink `https://x.y` → `<a href=...>`.
  - Fenced code ```go gets `<div class="highlight">`/chroma classes.
  - `<script>alert(1)</script>` in markdown does NOT appear raw in output (escaped).
  - Headings: `# Hello World` → ID `hello-world`; duplicate headings → `hello-world-1`; returned `[]Heading` has correct Level/Text/ID.
  - `ChromaCSS()` non-empty and contains `.highlight`.

- [ ] **Step 2: Run — FAIL.**
- [ ] **Step 3: Implement** (~120 lines).
- [ ] **Step 4: Run — PASS. `go vet`.**
- [ ] **Step 5: Commit.**

---

### Task 4: Site scanner & navigation tree (`internal/site`)

**Files:**
- Create: `internal/site/site.go`, `internal/site/site_test.go`

**Interfaces:**
- Consumes: `frontmatter.Extract`, `markdownx.Heading`
- Produces:

```go
type Page struct {
	URLPath     string // "guide/setup" (extensionless, slash-separated, "" for root index)
	RelPath     string // "guide/setup.md" relative to docs root, slash-separated
	Title       string
	Description string
	Order       int
	Draft       bool
}
type Node struct {
	Name     string  // display name; section title from its index.md frontmatter/h1
	URLPath  string  // "" for root
	Page     *Page   // nil for pure sections without index.md
	Children []*Node // sorted: order asc, then title asc
}
func Build(root string) (*Node, []error) // returns tree + non-fatal warnings
```

Rules: recursive walk, skip dirs/files starting with `.` or `_`; only `.md`/`.markdown` files; `index.md` → node.Page at section level (root `index.md` → Page{URLPath:""}); drafts parsed but excluded from tree + flagged; title fallback frontmatter→first h1 (via a lightweight heading scan reusing markdownx, or pass headings through)→humanized filename; symlink cycles guarded by tracking seen dir inodes (os.SameFile).

- [ ] **Step 1: Failing tests**
  Fixture helpers build temp trees: nested 3-deep; ordering by frontmatter `order` then name; draft page absent from children but warnings empty (silent exclusion); `index.md` becomes section landing page; no-index section gets humanized dir name; empty dir → root node, no children; dot-dir skipped; symlink loop → terminates without error.

- [ ] **Step 2: Run — FAIL.**
- [ ] **Step 3: Implement** (~150 lines; `filepath.WalkDir`, manual recursion for symlink safety).
- [ ] **Step 4: Run — PASS. `go vet`.**
- [ ] **Step 5: Commit.**

---

### Task 5: File watcher (`internal/watch`) + live-reload hub (`internal/livereload`)

**Files:**
- Create: `internal/watch/watch.go`, `internal/watch/watch_test.go`
- Create: `internal/livereload/hub.go`, `internal/livereload/hub_test.go`

**Interfaces:**
- Produces:

```go
// watch
type Watcher struct{ /* fsnotify + debounce state */ }
func New(root string, onChange func(), logf func(format string, args ...any)) (*Watcher, error)
func (w *Watcher) Run(ctx context.Context) // blocks; adds watches for new dirs
// internal: 100ms debounce timer coalescing events → single onChange

// livereload
type Hub struct{ /* channels */ }
func NewHub() *Hub
func (h *Hub) Run(ctx context.Context)
func (h *Hub) Upgrade(w http.ResponseWriter, r *http.Request) error // gorilla upgrade → read loop client
func (h *Hub) Reload()     // broadcast {"type":"reload"}, drop slow clients
func (h *Hub) ClientCount() int
```

- `watch.New` adds root and all existing subdirs up front; `Run` watches for Create events on dirs → add watch recursively. Ignores CHMOD. Filters: only `.md` files + dir ops trigger onChange. Debounce: reset-on-event timer (100ms).
- Hub: `register/unregister/broadcast` channels; write deadline 5s on broadcast with non-blocking send to a per-client buffered chan (size 8) → slow client gets dropped.

- [ ] **Step 1: Failing tests**
  - watch: create temp dir with a.md, start Watcher with counter, modify file (atomic rename-write), expect exactly 1 call within 5s; touch non-md file → no call; create subdir with md inside → its changes also detected.
  - hub: start hub, make two fake conns via `httptest.Server` + websocket.Dialer, `Reload()`, both receive message; close one conn, `Reload()` again, remaining conn still receives; `ClientCount()` transitions 2→1 (poll-based assert with deadline).

- [ ] **Step 2: Run — FAIL.**
- [ ] **Step 3: Implement** (~100 + ~110 lines).
- [ ] **Step 4: Run — PASS** (watch tests may need retry-loop asserts; fsnotify on tmpfs inotify quirks). `go vet`.
- [ ] **Step 5: Commit.**

---

### Task 6: Search index (`internal/search`), renderer (`internal/render`), HTTP server (`internal/server`), main (`cmd/docforge/main.go`)

**Files:**
- Create: `internal/search/search.go`, `internal/search/search_test.go`
- Create: `internal/render/render.go`, `internal/render/templates.go`, `internal/render/render_test.go`
- Create: `internal/server/server.go`, `internal/server/server_test.go`
- Create: `cmd/docforge/main.go`
- Create: `testdata/docs/` sample tree (served by smoke runs + README example)

**Interfaces:**
- `search.Build(root string, tree *site.Node) []search.Entry` where `Entry{Path, Title string; Headings []string; Text string}` (text = markdown stripped of code fences + frontmatter, whitespace-collapsed, max 4KB per entry); `search.Serve(entries)` marshals to JSON.
- `render.Renderer` with `Page(w, data)`, `NotFound(w, reqPath)`, `Error(w, status, msg)` — built from `html/template` with funcs: `crumb` (split URLPath), sidebar partial walking `*site.Node` marking active path.
- `server.Server{DocsRoot, Title string, Hub *livereload.Hub, LiveReload bool}`:
  - `Reload()` — rebuild site tree + search index, swap under RWMutex (returns rebuild duration log line).
  - `ServeHTTP` routes: exact `/-/ws` (upgrade if hub != nil and LiveReload), `/-/assets/{style.css|app.js|favicon.svg}` with `Cache-Control: public,max-age=3600` + ETag, `/-/search.json`, everything else → page handler.
  - Page handler: normalize request path (strip leading `/`, strip trailing `/`, strip trailing `.md`), reject if contains `..` or `\` or null byte; look up page by URLPath in a `map[string]*docEntry` rebuilt atomically with tree; render markdown → template. URLPath not found → 404 template. If URLPath is a section (dir) without index.md → 404 (keep simple; nav links always point at real pages).
  - `docEntry{page *site.Page; html string; headings []markdownx.Heading}` — HTML pre-rendered at rebuild time (pages render on rebuild, not per request: docs sites are small; keeps serve path allocation-free).

- [ ] **Step 1: Failing tests**
  - search: sample tree → index contains all non-draft pages; text excludes code fence contents; 4KB cap enforced.
  - render: render sample page → contains title, breadcrumb links, sidebar with active class on current node, description meta tag; 404 contains the requested path (escaped).
  - server (httptest): `/guide/setup` and `/guide/setup.md` and `/guide/setup/` all return 200 with `<h1`; `/../etc/passwd` and `%2e%2e%2f` variants → 404/400; `/-/assets/style.css` 200 + correct Content-Type + cache header; `/-/search.json` valid JSON array; unknown path → 404 page containing "Not found"; concurrent `Reload()` + reads do not race (`go test -race` if memory allows, else serial).
- [ ] **Step 2: Run — FAIL.**
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run — PASS. `go vet`.**
- [ ] **Step 5: `cmd/docforge/main.go`** — flags `--dir` (default `./docs`, required check), `--bind` (127.0.0.1), `--port` (8080), `--title` (fallback "Documentation"), `--no-livereload`; env fallbacks `DOCFORGE_DIR/BIND/PORT/TITLE/NO_LIVERELOAD` (flag > env > default); initial build with fail-fast on missing dir; start hub + watcher goroutines; `http.Server` with `ReadHeaderTimeout 5s`; shutdown on SIGINT/SIGTERM (ctx 5s); access log line per rebuild.
- [ ] **Step 6: Smoke** — `make build`, run against `testdata/docs`, curl `/` and a nested page, then commit.

---

### Task 7: Browser-side JS (live-reload + search) — `assets/app.js`

**Files:**
- Modify: `assets/app.js` (full implementation), `assets/style.css` (search overlay styles if missing)

- [ ] **Step 1: Implement app.js** (~150 lines, no dependencies):
  - Live reload: if `document.body.dataset.livereload === "1"`, open `ws(s?)://host/-/ws`; on message `{"type":"reload"}` → save scrollY to sessionStorage, `location.reload()`; on restore (same URL) → scrollTo; exponential backoff 500ms→30s reconnect, jitter.
  - Search: input `#df-search` in sidebar; on input (150ms debounce) fetch `/-/search.json` once (cached), rank: query tokens all-must-match; score = title match*100 + heading*20 + text*1 per token, case-insensitive indexOf; render top-12 into `#df-results` overlay panel; click → navigate; Escape/blur closes; `/` focuses search (unless typing in an input).
  - `data-livereload` attr set by render template when LiveReload enabled.
- [ ] **Step 2: Browser smoke via playwright** — serve `testdata/docs`, open root, assert sidebar + article render (snapshot); type search query, assert results list; modify a file, assert page auto-reloads (console/network evidence).

---

### Task 8: End-to-end integration suite (`integration/`)

**Files:**
- Create: `integration/integration_test.go` (package integration_test)

- [ ] **Step 1: TestMain** builds real binary (`go build -o tmp/docforge-test ../cmd/docforge` with CGO_ENABLED=0), defers cleanup.
- [ ] **Step 2: helpers** — `startServer(t, docsDir) (baseURL string, stop func())` picking a free port via `net.Listen` probe; `get(t, url)`; `dialWS(t, url)`.
- [ ] **Step 3: E2E tests:**
  1. `TestServesRenderedMarkdown`: temp docs (nested, frontmatter title, code fence) → GET page asserts `<h1`, sidebar section, `class="highlight"`, meta description.
  2. `TestLiveReloadOnFileChange`: dial WS → rewrite a page file → expect reload message ≤10s → GET again shows new content. Also create a new page → new nav link appears after reload.
  3. `TestLiveReloadOnFileDelete`: delete page → reload event; GET old URL → 404; nav link gone.
  4. `TestSearchIndexReflectsChanges`: initial search.json; add file with unique token; after WS reload, search.json contains token; drafts absent.
- [ ] **Step 4: `GOFLAGS=-p=1 go test ./integration/ -v` PASS.** Commit.

---

### Task 9: README, lint, static check, final review

**Files:**
- Create: `README.md`

- [ ] **Step 1: README** — what/why, quickstart (binary + `go run`), screenshot description of layout, CLI flags table + env vars, frontmatter reference table, docs directory conventions, keyboard shortcut (`/`), build from source (`make build/cross`), limitations (single-user, no auth, no static export).
- [ ] **Step 2: `make lint` clean** (golangci-lint v2 at `/root/go25bin/golangci-lint`; add `.golangci.yml` minimal config if needed).
- [ ] **Step 3: `make cross` + `file bin/docforge-linux-*`** → "statically linked" both.
- [ ] **Step 4: Final code-reviewer subagent pass** on full diff; address findings.
- [ ] **Step 5: Memory note** → `repos/local/docforge.md` + `memory_save`.

---

## Self-Review

1. **Spec coverage:** Step 1 (assets/build) → Task 1+6; Step 2 (parser+frontmatter+nav) → Tasks 2,3,4; Step 3 (watcher+WS) → Task 5; Step 4 (server+templates) → Task 6+7; Step 5 (E2E) → Task 8; Step 6 (README) → Task 9. All covered.
2. **Placeholders:** Task 7 app.js and style.css contents specified behaviorally; CSS is presentational — exact bytes generated at implementation time (acceptable per plan granularity; behavior contract is fixed).
3. **Type consistency:** `frontmatter.Meta`, `markdownx.Heading/Render/ChromaCSS`, `site.Node/Page/Build`, `watch.New/Run`, `livereload.Hub/NewHub/Run/Reload/Upgrade/ClientCount`, `search.Build/Entry`, `render.Renderer/Page/NotFound`, `server.Server/Reload` — used consistently across Tasks 2-8. One risk flagged inline: goldmark v1.8 vs goldmark-highlighting constructor compat — Task 3 Step 3 requires verifying against installed module sources before finalizing.
