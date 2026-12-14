package web

import (
	"bytes"
	"html/template"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
)

// md renders GitHub flavoured markdown (tables, strikethrough, autolinks,
// task lists) with raw HTML disabled: goldmark drops raw HTML unless
// html.WithUnsafe is set, which is never done here. Table cell alignment is an
// align attribute, not the default style attribute, because the CSP
// (style-src 'self') blocks inline styles. extension.GFM takes no options, so
// its parts are listed.
var md = goldmark.New(goldmark.WithExtensions(
	extension.NewTable(extension.WithTableCellAlignMethod(extension.TableCellAlignAttribute)),
	extension.Strikethrough,
	extension.Linkify,
	extension.TaskList,
))

// renderMarkdown turns untrusted markdown into safe HTML.
func renderMarkdown(src string) template.HTML {
	var buf bytes.Buffer
	if err := md.Convert([]byte(src), &buf); err != nil {
		return template.HTML(template.HTMLEscapeString(src))
	}
	return template.HTML(buf.String())
}
