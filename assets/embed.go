package assets

import (
	"embed"
	"io/fs"
)

//go:embed style.css app.js favicon.svg
var embedded embed.FS

var (
	StyleCSS   = mustRead("style.css")
	AppJS      = mustRead("app.js")
	FaviconSVG = mustRead("favicon.svg")

	FS fs.FS = embedded
)

func mustRead(name string) []byte {
	b, err := embedded.ReadFile(name)
	if err != nil {
		panic(err)
	}
	return b
}
