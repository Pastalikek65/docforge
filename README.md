# docforge

One binary, one folder of markdown files, a working docs site.

`docforge` scans a directory of `.md` files and serves them as styled HTML.
Sidebar navigation builds itself from the folder layout, search runs entirely
in the browser, and saving a file reloads every open tab over a WebSocket.
The CSS, JS and favicon are compiled into the binary, so there is nothing else
to ship.

I built this because MkDocs and Docusaurus both wanted a toolchain installed
before I could look at my own notes. This compiles to a static 12 MB
executable and runs on a NAS, a Raspberry Pi, or a proot jail.

## Quickstart

```console
$ git clone https://github.com/Pastalikek65/docforge && cd docforge
$ make build
$ ./bin/docforge --dir ./docs --port 8080
```

Open http://127.0.0.1:8080. Edit a file and watch the page reload itself.

The `testdata/docs` directory has a few pages to look at if you don't have
docs handy.

## Flags

| flag | env | default | meaning |
|------|-----|---------|---------|
| `--dir` | `DOCFORGE_DIR` | `./docs` | where the markdown lives |
| `--bind` | `DOCFORGE_BIND` | `127.0.0.1` | listen address; pass `0.0.0.0` to expose it |
| `--port` | `DOCFORGE_PORT` | `8080` | listen port |
| `--title` | `DOCFORGE_TITLE` | `Documentation` | sidebar brand |
| `--no-livereload` | `DOCFORGE_NO_LIVERELOAD=1` | off | skip the file watcher |

Flags win over env vars.

## Writing pages

Pages can start with YAML frontmatter:

```markdown
---
title: My Page      # sidebar label; falls back to the first heading, then the filename
description: What this page is about
order: 2            # lower sorts first; pages without order sort after by title
draft: true         # not shown anywhere: not in nav, not in search, not routable
---
```

Broken frontmatter does not crash anything. The page just renders with
defaults.

Folders become sections. A section's `index.md` is its landing page, and
files starting with `.` or `_` are ignored. URLs are clean (`/guide/setup`),
but `/guide/setup.md` works too.

## What you get out of the box

GitHub Flavored Markdown: tables, strikethrough, task lists, autolinks. Code
fences are highlighted with chroma using the GitHub palette, and headings get
hover anchors you can link to.

Search is a `/` or Ctrl+K away. The server writes a small JSON index on every
rebuild and the browser ranks results title > heading > body. No third-party
JS anywhere.

Live reload debounces filesystem events at 100 ms, rebuilds the tree, and
tells every connected browser to reload. The client keeps scroll position and
reconnects with backoff, so restarting the server does not strand anyone.

## Internals

| route | what it serves |
|-------|----------------|
| `/`, `/a/b` | rendered pages |
| `/-/assets/*` | embedded css/js/favicon, ETag + 1h cache |
| `/-/search.json` | the search index |
| `/-/ws` | the reload WebSocket |

Every change swaps an immutable snapshot under an RWMutex; the serve path
never touches disk.

## Building from source

```console
$ make test     # 10 packages, includes an integration suite driving the real binary
$ make lint     # golangci-lint v2
$ make cross    # bin/docforge-linux-{arm64,amd64}, both fully static
```

`file bin/docforge` should say `statically linked`. Go 1.24+.

## Where it won't help

No auth and no write API, so keep it off the public internet or put a proxy
in front. There is no static export; if you need a generated site, MkDocs is
still the right tool. One theme, tracking your OS dark mode. And rebuilds are
all-or-nothing, which is fine for a few hundred pages and wasteful beyond
that.

## License

MIT. See [LICENSE](LICENSE).
