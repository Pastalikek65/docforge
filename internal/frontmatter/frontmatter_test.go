package frontmatter

import (
	"strings"
	"testing"
)

func TestExtract(t *testing.T) {
	cases := []struct {
		name     string
		src      string
		wantMeta Meta
		wantBody string
	}{
		{
			name:     "no frontmatter",
			src:      "# Hello\n\nbody",
			wantMeta: Meta{},
			wantBody: "# Hello\n\nbody",
		},
		{
			name: "title only",
			src:  "---\ntitle: My Page\n---\nbody here",
			wantMeta: Meta{
				Title: "My Page",
			},
			wantBody: "body here",
		},
		{
			name: "order sets HasOrder",
			src:  "---\ntitle: T\norder: 3\n---\nx",
			wantMeta: Meta{
				Title:    "T",
				Order:    3,
				HasOrder: true,
			},
			wantBody: "x",
		},
		{
			name: "draft true",
			src:  "---\ndraft: true\n---\nhidden",
			wantMeta: Meta{
				Draft: true,
			},
			wantBody: "hidden",
		},
		{
			name:     "malformed yaml returns zero meta and full source",
			src:      "---\ntitle: [unclosed\n---\nbody",
			wantMeta: Meta{},
			wantBody: "---\ntitle: [unclosed\n---\nbody",
		},
		{
			name: "crlf line endings",
			src:  "---\r\ntitle: CRLF Page\r\n---\r\nbody",
			wantMeta: Meta{
				Title: "CRLF Page",
			},
			wantBody: "body",
		},
		{
			name: "bom prefix",
			src:  "\ufeff---\ntitle: BOM\n---\nbody",
			wantMeta: Meta{
				Title: "BOM",
			},
			wantBody: "body",
		},
		{
			name:     "unterminated block treated as no frontmatter",
			src:      "---\ntitle: Nope\nstill going",
			wantMeta: Meta{},
			wantBody: "---\ntitle: Nope\nstill going",
		},
		{
			name: "dot terminator",
			src:  "---\ntitle: Dots\n...\nbody",
			wantMeta: Meta{
				Title: "Dots",
			},
			wantBody: "body",
		},
		{
			name:     "dashes must be on first line",
			src:      "text\n---\ntitle: Late\n---\nbody",
			wantMeta: Meta{},
			wantBody: "text\n---\ntitle: Late\n---\nbody",
		},
		{
			name: "description and negative order",
			src:  "---\ntitle: D\ndescription: A page\norder: -2\n---\nbody",
			wantMeta: Meta{
				Title:       "D",
				Description: "A page",
				Order:       -2,
				HasOrder:    true,
			},
			wantBody: "body",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gotMeta, gotBody := Extract([]byte(tc.src))
			if gotMeta != tc.wantMeta {
				t.Errorf("meta mismatch:\n got %+v\nwant %+v", gotMeta, tc.wantMeta)
			}
			if string(gotBody) != tc.wantBody {
				t.Errorf("body mismatch:\n got %q\nwant %q", string(gotBody), tc.wantBody)
			}
		})
	}
}

func TestExtractEmptyFrontmatterBlock(t *testing.T) {
	meta, body := Extract([]byte("---\n---\nbody"))
	if meta != (Meta{}) {
		t.Errorf("want zero meta, got %+v", meta)
	}
	if string(body) != "body" {
		t.Errorf("body = %q, want %q", string(body), "body")
	}
}

func TestExtractNonStringValuesIgnored(t *testing.T) {
	_, body := Extract([]byte("---\ntitle: 42\ndraft: notabool\n---\nbody"))
	if !strings.Contains(string(body), "body") {
		t.Errorf("unexpected body %q", string(body))
	}
}
