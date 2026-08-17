# DocForge-Lite — Design Spec

**Date:** 2026-08-17
**Status:** Approved
**Owner:** DocForge (local tooling)
**Scope:** Single-binary Markdown documentation server in Go.

---

## 1. Goal

Replace heavy docs toolchains (MkDocs/Docusaurus) with one static Go binary that:

- Scans a directory of Markdown files and serves them as styled HTML.
- Builds an automatic sidebar navigation tree from folder hierarchy + frontmatter.
- Provides client-side search over an embedded JSON index.
- Live-reloads connected browsers via WebSocket on file mutations.
- Distributes as a single static binary with **zero** external runtime file
  dependencies (HTML/CSS/JS embedded via `go:embed`).

Non-goals: auth, multi-user, static-site build/export, TOML/JSON config file,
custom themes, plugin system.

## 2. Decisions (confirmed with user)

| Topic | Decision |
|-------|----------|
| Language | Go (host aarch64, Go toolchain battle-tested here) |
| Markdown | goldmark + GFM extensions + chroma highlighting |
| Assets | `go:embed` (CSS/JS/favicon) — no runtime file deps |
| Search | Server builds JSON index; tiny embedded JS does ranked substring match |
| Reload | WebSocket full-page reload + scroll-position restore |
| Config | CLI flags only (env fallback), no config file |
| Frontmatter | YAML, fields: `title`, `description`, `order`, `draft` |
| Concurrency | Rebuild whole tree on change, swap under RWMutex (no in-place mutation) |

## 3. Dependencies (pinned on resolution)

- `github.com/yuin/goldmark` — Markdown -> HTML, GFM via extension bundle.
- `github.com/yuin/goldmark-highlighting/v2` — chroma-backed code highlighting.
- `github.com/alecthomas/chroma/v2` — syntax highlighter engine.
- `github.com/gorilla/websocket` — WebSocket server.
- `github.com/fsnotify/fsnotify` — filesystem watcher.
- `gopkg.in/yaml.v3` — frontmatter YAML parsing.

## 4. Architecture

```
docforge/
├── cmd/docforge/main.go        # flags, wiring, graceful shutdown
├── assets/                     # embedded
│   ├── embed.go                # //go:embed style.css app.js favicon.svg
│   ├── style.css               # clean docs theme (light+dark, responsive sidebar)
│   ├── app.js                  # WS live-reload client + search overlay
│   └── favicon.svg
├── internal/
│   ├── config/                 # flags -> Config
│   ├── frontmatter/            # YAML frontmatter extraction
│   ├── markdownx/              # goldmark GFM + chroma + heading anchors
│   ├── site/                   # dir scan -> DocTree (nav hierarchy)
│   ├── render/                 # html/template page shell + 404
│   ├── search/                 # JSON search index builder
│   ├── watch/                  # fsnotify watcher + debounce
│   ├── livereload/             # WebSocket hub broadcast
│   └── server/                 # HTTP mux + path routing + RWMutex tree swap
├── integration/                # E2E: builds real binary, mutates files
├── Makefile
└── README.md
```

### Component contracts

- **frontmatter.Extract(src []byte) (Meta, []byte, error)** — `Meta{Title, Description string, Order int, Draft bool, HasOrder bool}`; returns body bytes with the frontmatter stripped. Malformed YAML -> warning, zero-value meta, body unchanged.
- **markdownx.Render(src []byte) (html string, headings []Heading, err error)** — returns rendered HTML and extracted headings (for anchors + TOC + search). HTML in source is escaped.
- **site.Build(root string) (*Tree, error)** — walks root, skips dot-dirs and drafts, builds ordered Node tree. Each `Page` holds URL path (clean, extensionless), Title, Meta, file path. `index.md` maps to the section root. Titles fall back: frontmatter -> first `# h1` -> filename.
- **watch.Watch(root, emit func())** — recursive fsnotify; adds new dirs on create; 100ms debounce; calls `emit` once per coalesced burst.
- **livereload.Hub** — `Run(ctx)`, `Register/Unregister`, `Reload()` broadcasts `{"type":"reload"}` to all clients; safe with zero clients.
- **search.BuildIndex(tree *Tree, md map[string][]byte) []Entry** — entries `{path, title, headings[], text}` for search.json.
- **server.Server** — owns current `*Tree` + search index under an `RWMutex`; rebuilds and swaps on each watch event; then calls `hub.Reload()`.

### HTTP routes

| Route | Serves |
|-------|--------|
| `GET /` | `index.md` content in page shell (styled 404 if missing) |
| `GET /a/b/` | section index or redirect to section landing |
| `GET /a/b` | page `a/b.md` in shell; also accepts `a/b.md` |
| `GET /-/assets/*` | embedded CSS/JS/favicon |
| `GET /-/search.json` | search index |
| `GET /-/ws` | WebSocket upgrade (live reload) |

Path sanitization: reject/clean any traversal escaping the docs root.

### Live-reload flow

fsnotify event -> debounce(100ms) -> rebuild `Tree` + search index ->
swap under RWMutex -> `hub.Reload()` -> every connected browser reloads the
current page (scroll restored from `sessionStorage`). `app.js` reconnects with
exponential backoff so server restarts are transparent.

## 5. Error handling

- Bad frontmatter: warn, render with defaults, never 500.
- Missing index/page: styled 404, HTTP 404.
- Path traversal: 400/404, never serve outside root.
- WS client drops: hub unregisters without blocking other clients.
- Empty docs dir: server still boots, shows empty-state landing.

## 6. Testing strategy

- Unit tests per `internal/*` package (table-driven).
- Integration suite in `integration/` builds the real binary in `TestMain`
  (cronping pattern), boots it on a temp dir / random port, then:
  - E2E-1: fetch page -> assert article + sidebar + chroma code classes present.
  - E2E-2: connect WS -> modify/create/delete files -> assert reload event + new HTML reflects changes.
  - E2E-3: search.json reflects the mutation.
- Generous deadlines (host swaps heavily under pressure; use ~15s budgets).

## 7. Build & portability

- Makefile pins `CGO_ENABLED=0` (host aarch64 defaults CGO on -> dynamic binary).
- `GOFLAGS=-p=1` for the low-RAM box.
- Targets: `build`, `test`, `vet`, `lint`, `cross` (arm64+amd64), `clean`.
- Verify static link with `file bin/*` -> "statically linked".

## 8. Security

- All user-controlled strings pass through `html/template` (auto-escaped).
- Raw HTML in Markdown is not emitted as live markup.
- Search is read-only; no write endpoints.
- Bind defaults to `127.0.0.1`; `--bind 0.0.0.0` requires explicit opt-in.
