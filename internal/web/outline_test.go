package web_test

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/szymonrychu/any-sdd/internal/sdd"
)

type outlineService struct {
	docService
	tree      []sdd.OutlineNode
	key       sdd.CardKey
	header    *sdd.ImplPlan
	note      string
	published int
}

func (f *outlineService) Outline(_ context.Context, _ sdd.Principal, _ string, key sdd.CardKey) ([]sdd.OutlineNode, error) {
	f.key = key
	return f.tree, nil
}

func (f *outlineService) PublishOutline(_ context.Context, _ sdd.Principal, _ string, key sdd.CardKey, header *sdd.ImplPlan, note string) (sdd.Document, error) {
	f.key, f.header, f.note, f.published = key, header, note, f.published+1
	return sdd.Document{DocMeta: sdd.DocMeta{Version: 4}}, nil
}

func node(id int, title, body string, kids ...sdd.OutlineNode) sdd.OutlineNode {
	return sdd.OutlineNode{Card: sdd.Card{ID: id, Title: title, Body: body}, Children: kids}
}

func TestOutlineDocRendersEachCardWithLink(t *testing.T) {
	f := &outlineService{tree: []sdd.OutlineNode{
		node(1, "Root <b>idea</b>", "## sub heading\n\n<script>alert(1)</script>\n\n**bold** text",
			node(2, "Child", "child body")),
	}}
	base := start(t, f, local())
	resp, body := get(t, base+"/specs/alpha/outline/research/doc?topic=a+b")
	if resp.StatusCode != 200 {
		t.Fatalf("status %d", resp.StatusCode)
	}
	wantAll(t, body, "<h1>Root &lt;b&gt;idea&lt;/b&gt;</h1>", "<h2>Child</h2>", "<h2>sub heading</h2>", "<strong>bold</strong>",
		`href="/specs/alpha/outline/research?card=1&amp;topic=a&#43;b"`, `href="/specs/alpha/outline/research?card=2&amp;topic=a&#43;b"`)
	if strings.Contains(body, "<script>alert") {
		t.Errorf("raw script not dropped:\n%s", body)
	}
	if f.key != (sdd.CardKey{Kind: sdd.DocResearch, Topic: "a b"}) {
		t.Errorf("key %+v", f.key)
	}
}

func TestOutlinePublishPostsAndRedirects(t *testing.T) {
	tests := []struct {
		name   string
		kind   string
		form   url.Values
		header *sdd.ImplPlan
	}{
		{"plan has no header", "plan", url.Values{"note": {"n1"}, "goal": {"ignored"}}, nil},
		{"impl_plan header", "impl_plan", url.Values{"note": {"n1"}, "goal": {"g"}, "tech_stack": {"go"}, "constraints": {"c1\n\nc2"}},
			&sdd.ImplPlan{Goal: "g", TechStack: "go", Constraints: []string{"c1", "c2"}}},
		{"impl_plan empty header reuses latest", "impl_plan", url.Values{"note": {"n1"}}, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := &outlineService{}
			base := start(t, f, local())
			tc.form.Set("csrf", "t")
			resp := postDoc(t, base+"/specs/alpha/outline/"+tc.kind+"/publish", tc.form, "t")
			if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/specs/alpha/docs/"+tc.kind+"?version=4" {
				t.Fatalf("status %d location %q", resp.StatusCode, resp.Header.Get("Location"))
			}
			if f.published != 1 || f.note != "n1" || f.key.Kind != sdd.DocKind(tc.kind) {
				t.Errorf("publish %d note %q key %+v", f.published, f.note, f.key)
			}
			if (f.header == nil) != (tc.header == nil) || (tc.header != nil && (f.header.Goal != tc.header.Goal || f.header.TechStack != tc.header.TechStack || strings.Join(f.header.Constraints, ",") != strings.Join(tc.header.Constraints, ","))) {
				t.Errorf("header %+v, want %+v", f.header, tc.header)
			}
		})
	}
}

func TestOutlinePublishNeedsCSRF(t *testing.T) {
	f := &outlineService{}
	resp := postDoc(t, start(t, f, local())+"/specs/alpha/outline/plan/publish", url.Values{"note": {"x"}}, "t")
	if resp.StatusCode == http.StatusSeeOther || f.published != 0 {
		t.Errorf("status %d published %d", resp.StatusCode, f.published)
	}
}

func TestOutlineDocPrefillsImplPlanHeader(t *testing.T) {
	base := start(t, &outlineService{}, local())
	_, body := get(t, base+"/specs/alpha/outline/impl_plan/doc")
	wantAll(t, body, `value="ship it"`, "c1\nc2</textarea>", `action="/specs/alpha/outline/impl_plan/publish"`, `name="csrf"`)
}
