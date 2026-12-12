package web

import (
	"bytes"
	"html/template"

	"github.com/yuin/goldmark"
)

// md renders markdown with raw HTML disabled: goldmark drops raw HTML unless
// html.WithUnsafe is set, which is never done here.
var md = goldmark.New()

// renderMarkdown turns untrusted markdown into safe HTML.
func renderMarkdown(src string) template.HTML {
	var buf bytes.Buffer
	if err := md.Convert([]byte(src), &buf); err != nil {
		return template.HTML(template.HTMLEscapeString(src))
	}
	return template.HTML(buf.String())
}
