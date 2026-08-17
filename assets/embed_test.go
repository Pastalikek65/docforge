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
	if FS == nil {
		t.Fatal("FS nil")
	}
}
