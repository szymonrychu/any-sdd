package web

import (
	"strings"
	"testing"
)

func TestRenderMarkdownGFM(t *testing.T) {
	table := "| a | b |\n|:--|--:|\n| 1 | 2 |\n"
	tests := []struct {
		name    string
		src     string
		want    []string
		notWant []string
	}{
		{"table with align attribute", table, []string{"<table>", `align="left"`, `align="right"`}, []string{"style="}},
		{"strikethrough", "~~gone~~", []string{"<del>gone</del>"}, nil},
		{"autolink", "see https://example.com/x now", []string{`<a href="https://example.com/x">https://example.com/x</a>`}, nil},
		{"task list", "- [x] done\n- [ ] open\n", []string{`type="checkbox"`, "disabled", "checked"}, nil},
		{"raw html dropped", "<script>alert(1)</script>\n\n<b>x</b>", nil, []string{"<script", "<b>"}},
		{"javascript link has empty href", "[x](javascript:alert(1))", []string{`href=""`}, []string{"javascript:"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := string(renderMarkdown(tt.src))
			for _, w := range tt.want {
				if !strings.Contains(got, w) {
					t.Errorf("missing %q in:\n%s", w, got)
				}
			}
			for _, n := range tt.notWant {
				if strings.Contains(got, n) {
					t.Errorf("unexpected %q in:\n%s", n, got)
				}
			}
		})
	}
}
