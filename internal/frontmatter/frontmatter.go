package frontmatter

import (
	"bytes"

	"gopkg.in/yaml.v3"
)

type Meta struct {
	Title       string `yaml:"title"`
	Description string `yaml:"description"`
	Order       int    `yaml:"-"`
	HasOrder    bool   `yaml:"-"`
	Draft       bool   `yaml:"draft"`
}

type rawMeta struct {
	Title       string  `yaml:"title"`
	Description string  `yaml:"description"`
	Order       *int    `yaml:"order"`
	Draft       bool    `yaml:"draft"`
}

func Extract(src []byte) (Meta, []byte) {
	block, rest, ok := splitBlock(src)
	if !ok {
		return Meta{}, src
	}
	var raw rawMeta
	if err := yaml.Unmarshal(block, &raw); err != nil {
		return Meta{}, src
	}
	meta := Meta{
		Title:       raw.Title,
		Description: raw.Description,
		Draft:       raw.Draft,
	}
	if raw.Order != nil {
		meta.Order = *raw.Order
		meta.HasOrder = true
	}
	return meta, rest
}

// splitBlock returns the YAML block bytes and the remaining body when src
// starts with a "---" frontmatter fence closed by "---" or "...".
func splitBlock(src []byte) ([]byte, []byte, bool) {
	s := bytes.TrimPrefix(src, []byte("\xef\xbb\xbf"))
	open := []byte("---")
	if !bytes.HasPrefix(s, open) {
		return nil, nil, false
	}
	rest := s[len(open):]
	if len(rest) == 0 {
		return nil, nil, false
	}
	// fence must end the first line
	if rest[0] != '\n' && rest[0] != '\r' {
		return nil, nil, false
	}

	lines := splitLines(s)
	// lines[0] is the opening fence; find the closing fence.
	closeIdx := -1
	for i := 1; i < len(lines); i++ {
		trimmed := trimCR(lines[i])
		if trimmed == "---" || trimmed == "..." {
			closeIdx = i
			break
		}
	}
	if closeIdx == -1 {
		return nil, nil, false
	}

	block := lines[1:closeIdx]
	var blockBytes []byte
	for _, l := range block {
		blockBytes = append(blockBytes, l...)
		blockBytes = append(blockBytes, '\n')
	}

	bodyStart := 0
	for i := 0; i <= closeIdx; i++ {
		bodyStart += len(lines[i]) + 1
	}
	if bodyStart > len(s) {
		bodyStart = len(s)
	}
	return blockBytes, s[bodyStart:], true
}

func splitLines(s []byte) [][]byte {
	return bytes.Split(s, []byte("\n"))
}

func trimCR(b []byte) string {
	return string(bytes.TrimRight(b, "\r"))
}
