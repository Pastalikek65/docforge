# DocForge-Lite

A single-binary Markdown documentation server. Serve a directory of `.md`
files as a styled HTML site with automatic sidebar navigation, built-in
client-side search, and live reload over WebSockets — no Node.js, no Python,
no config files, no runtime dependencies.

## Why

Docs generators like MkDocs and Docusaurus drag in heavy toolchains. DocForge
compiles to one static binary with the CSS/JS/favicon embedded inside it.
Copy the binary, point it at a folder, done.

## Quickstart

```bash
# from source
make build
./bin/docforge --dir ./docs --port 8080

# or directly with go
go run ./cmd/docforge --dir ./docs
```

Open http://127.0.0.1:8080 and edit your markdown — the browser reloads
itself on every save.

## CLI flags

| Flag | Env var | Default | Description |
|------|---------|---------|-------------|
| `--dir` | `DOCFORGE_DIR` | `./docs` | directory of markdown files |
| `--bind` | `DOCFORGE_BIND` | `127.0.0.1` | listen address (use `0.0.0.0` to expose) |
| `--port` | `DOCFORGE_PORT` | `8080` | listen port |
| `--title` | `DOCFORGE_TITLE` | `Documentation` | sidebar brand / page title |
| `--no-livereload` | `DOCFORGE_NO_LIVERELOAD` | off | disable file watcher + WebSocket reload |

Flags override env vars; env vars override defaults.

## Frontmatter

Each page may start with a YAML frontmatter block:

```markdown
---
title: My Page        # sidebar label (fallback: first # heading, then filename)
description: Summary  # meta description + intro line above the article
order: 2              # explicit position in sidebar (lower first)
draft: true           # excluded from navigation, search and routing
---
```

Missing or malformed frontmatter is tolerated — the page renders with
defaults.

## Docs directory conventions

- `index.md` becomes the landing page of the root or of its section.
- Folders become collapsible sidebar sections, named after their `index.md`
  title (or the humanized folder name).
- Pages sort by `order` frontmatter, then alphabetically by title.
- Files/dirs starting with `.` or `_` are ignored. `.markdown` works too.
- Links are clean and extensionless: `/guide/setup` (`.md` also accepted).

## Features

- **GitHub Flavored Markdown**: tables, strikethrough, task lists, autolinks,
  plus fenced code blocks with syntax highlighting (chroma, GitHub theme).
- **Automatic navigation**: sidebar tree built from the folder hierarchy,
  active-page highlighting, breadcrumbs, heading anchors on hover.
- **Client-side search**: press `/` (or Ctrl+K) for the search overlay.
  A JSON index is rebuilt on every change; matching ranks title > headings >
  body. Zero external JS.
- **Live reload**: fsnotify watcher (100 ms debounce) → WebSocket broadcast →
  the browser reloads and restores scroll position. The client reconnects
  with backoff across server restarts.
- **Single binary**: all assets embedded via `go:embed`. `CGO_ENABLED=0`
  builds are fully static.

## Endpoints

| Route | Purpose |
|-------|---------|
| `/`, `/a/b` | rendered pages |
| `/-/assets/{style.css,app.js,favicon.svg}` | embedded assets (ETag + 1h cache) |
| `/-/search.json` | search index |
| `/-/ws` | live-reload WebSocket |

## Build

```bash
make build        # bin/docforge (static, CGO off)
make test         # unit + integration suites
make vet
make lint         # golangci-lint
make cross        # bin/docforge-linux-{arm64,amd64}
```

Verify a static binary: `file bin/docforge` → `statically linked`.

## Limitations

- Single user, local-network tool: no authentication, no write API.
- No static-site export (it's a server, not a generator).
- One theme (light/dark follow `prefers-color-scheme`).
- Rebuild is all-or-nothing on each change — fine for documentation-sized
  trees, not for book-length corpora.
