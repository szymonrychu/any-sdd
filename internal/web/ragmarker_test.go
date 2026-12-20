package web_test

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/szymonrychu/any-sdd/internal/api"
	"github.com/szymonrychu/any-sdd/internal/web"
)

func TestRAGMarkerLinksToTheDocument(t *testing.T) {
	f := newDecisionService()
	f.body = "See [[rag:research/any sdd.md]] [[rag:research/a&b_c/rag-links.md]] [[rag:research/x.md]].\n\n```\n[[rag:fenced/x.md]]\n```\n"
	for _, ragURL := range []string{"https://rag.example.com/", ""} {
		auth := local()
		ui := web.New(web.Options{Service: f, Auth: auth, RAGURL: ragURL})
		ts := httptest.NewServer(api.New(api.Options{Service: f, Auth: auth, UI: ui}).Handler())
		_, body := get(t, ts.URL+"/specs/alpha/outline/plan/doc?version=2")
		ts.Close()
		if ragURL == "" {
			wantAll(t, body, "[[rag:research/x.md]]")
			if strings.Contains(body, "<a href=\"/documents") || strings.Contains(body, "rag.example.com") {
				t.Errorf("link without rag.url:\n%s", body)
			}
			continue
		}
		wantAll(t, body, `href="https://rag.example.com/documents/research/x.md"`, `href="https://rag.example.com/documents/research/a&amp;b_c/rag-links.md"`,
			`>research/a&amp;b_c/rag-links.md</a>`, `rel="noopener"`, "[[rag:research/any sdd.md]]", "[[rag:fenced/x.md]]")
	}
}
