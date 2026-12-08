package web_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/szymonrychu/any-sdd/internal/sdd"
)

type graphService struct {
	fakeService
	hist sdd.HistoryFilter
}

func (g *graphService) Graph(_ context.Context, _ sdd.Principal, spec string) (sdd.Graph, error) {
	if spec != "alpha" {
		return sdd.Graph{}, sdd.ErrNotFound
	}
	a, b := sdd.Ref{Type: sdd.NodeTask, ID: 1}, sdd.Ref{Type: sdd.NodeTask, ID: 2}
	return sdd.Graph{
		Spec: "alpha",
		Nodes: []sdd.Node{
			{Ref: a, Title: "build <it>", Status: "done", Done: 1, Total: 1},
			{Ref: b, Title: "ship", Status: "todo", Blocked: true, Done: 0, Total: 1},
		},
		Edges:   []sdd.Edge{{From: b, Relation: sdd.RelDependsOn, To: a}},
		Mermaid: "flowchart TD\n  T1 --> T2\n",
	}, nil
}

func (g *graphService) History(_ context.Context, _ sdd.Principal, f sdd.HistoryFilter) ([]sdd.Event, error) {
	g.hist = f
	return []sdd.Event{{
		Seq: 7, Spec: "alpha", Entity: sdd.Ref{Type: sdd.NodeTask, ID: 1}, Kind: sdd.EvTaskStatus, Actor: "ann",
		At: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC), Detail: map[string]string{"to": "done"},
	}}, nil
}

func TestGraphDataJSONShape(t *testing.T) {
	resp, body := get(t, start(t, &graphService{}, local())+"/specs/alpha/graph/data")
	if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "application/json" {
		t.Fatalf("status %d type %q", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	var g struct {
		Nodes []struct {
			ID, Label, Class, URL string
			Blocked               bool
		}
		Edges []struct{ Source, Target, Label string }
	}
	if err := json.Unmarshal([]byte(body), &g); err != nil {
		t.Fatal(err)
	}
	if len(g.Nodes) != 2 || g.Nodes[0].ID != "T-1" || g.Nodes[0].Class != "done" || g.Nodes[0].URL != "/tasks/1" {
		t.Errorf("nodes %+v", g.Nodes)
	}
	if n := g.Nodes[1]; n.Class != "todo blocked" || !n.Blocked {
		t.Errorf("blocked node %+v", n)
	}
	if len(g.Edges) != 1 || g.Edges[0].Source != "T-2" || g.Edges[0].Target != "T-1" || g.Edges[0].Label != "depends_on" {
		t.Errorf("edges %+v", g.Edges)
	}
	if resp, _ := get(t, start(t, &graphService{}, local())+"/specs/nope/graph/data"); resp.StatusCode != http.StatusNotFound {
		t.Errorf("unknown spec = %d, want 404", resp.StatusCode)
	}
}

func TestGraphPageListsNodesAndMermaid(t *testing.T) {
	_, body := get(t, start(t, &graphService{}, local())+"/specs/alpha/graph")
	wantAll(t, body, `data-src="/specs/alpha/graph/data"`, "build &lt;it&gt;", "blocked", "1/1", "flowchart TD\n  T1 --&gt; T2")
}

func TestHistoryPageFilters(t *testing.T) {
	g := &graphService{}
	base := start(t, g, local())
	_, body := get(t, base+"/history?spec=alpha&task=1&after=5")
	if g.hist.Spec != "alpha" || g.hist.Task != 1 || g.hist.After != 5 {
		t.Errorf("filter %+v", g.hist)
	}
	wantAll(t, body, "<td>7</td>", "ann", "task_status", "T-1", "to=done", "2026-12-01 10:00:00", "first page")
	if resp, _ := get(t, base+"/history?after=x"); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("bad after = %d, want 400", resp.StatusCode)
	}
}
