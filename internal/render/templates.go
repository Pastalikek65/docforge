package render

const pageTemplate = `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Title}} · {{.SiteTitle}}</title>
{{if .Description}}<meta name="description" content="{{.Description}}">{{end}}
<link rel="icon" type="image/svg+xml" href="/-/assets/favicon.svg">
<link rel="stylesheet" href="/-/assets/style.css">
<style>{{.CodeCSS}}</style>
</head>
<body{{if .LiveReload}} data-livereload="1"{{end}}>
<div class="df-layout">
  <aside class="df-sidebar">
    <a class="df-brand" href="/">{{.SiteTitle}}</a>
    <input type="search" id="df-search" class="df-search" placeholder="Search… ( / )" autocomplete="off">
    <nav>{{.Sidebar}}</nav>
  </aside>
  <div class="df-main">
    <div class="df-topbar"><button id="df-menu-toggle" aria-label="Menu">☰</button></div>
    <article class="df-content">
      <div class="df-crumbs">
        {{range $i, $c := .Crumbs}}{{if $i}}<span class="sep">/</span>{{end}}<a href="{{$c.Path}}">{{$c.Label}}</a>{{end}}
      </div>
      {{if .Description}}<p class="df-desc">{{.Description}}</p>{{end}}
      {{.Content | raw}}
      <div class="df-overlay" id="df-overlay">
        <div class="df-panel">
          <input type="search" id="df-modal-search" placeholder="Search documentation" autocomplete="off">
          <ul id="df-results"></ul>
        </div>
      </div>
      <footer class="df-footer">DocForge-Lite — single-binary docs server</footer>
    </article>
  </div>
</div>
<script src="/-/assets/app.js"></script>
</body>
</html>
`

const notFoundTemplate = `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Not found · {{.SiteTitle}}</title>
<link rel="icon" type="image/svg+xml" href="/-/assets/favicon.svg">
<link rel="stylesheet" href="/-/assets/style.css">
</head>
<body{{if .LiveReload}} data-livereload="1"{{end}}>
<div class="df-layout">
  <aside class="df-sidebar">
    <a class="df-brand" href="/">{{.SiteTitle}}</a>
    <nav>{{.Sidebar}}</nav>
  </aside>
  <div class="df-main">
    <article class="df-content df-404">
      <h1>404</h1>
      <p>Not found: <code>{{.Path}}</code></p>
      <p><a href="/">Back to home</a></p>
    </article>
  </div>
</div>
<script src="/-/assets/app.js"></script>
</body>
</html>
`
