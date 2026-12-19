package web_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/szymonrychu/any-sdd/internal/api"
	"github.com/szymonrychu/any-sdd/internal/auth"
	"github.com/szymonrychu/any-sdd/internal/auth/authtest"
	"github.com/szymonrychu/any-sdd/internal/config"
	"github.com/szymonrychu/any-sdd/internal/sdd"
	"github.com/szymonrychu/any-sdd/internal/web"
)

func startViews(t *testing.T, svc sdd.Service, authn api.Authenticator) string {
	t.Helper()
	srv := api.New(api.Options{Service: svc, Auth: authn})
	ts := httptest.NewServer(web.Views(svc, srv.JSON))
	t.Cleanup(ts.Close)
	return ts.URL
}

func TestViewsRequireToken(t *testing.T) {
	iss := authtest.New(t)
	v, err := auth.New(context.Background(),
		config.Auth{OIDC: config.OIDC{Issuer: iss.URL, Audience: authtest.Audience}, Claims: config.Claims{Groups: "groups"}},
		config.Tenancy{Tenants: []config.TenantConfig{
			{Name: "default", Groups: []string{"sdd-users"}},
			{Name: "live-test", Groups: []string{"sdd-live"}},
		}}, func(p sdd.Principal) sdd.Principal { return p })
	if err != nil {
		t.Fatal(err)
	}
	base := startViews(t, &fakeService{}, v.Authenticate)
	resp, body := get(t, base+"/views/graph-style")
	if resp.StatusCode != http.StatusUnauthorized || !strings.HasPrefix(resp.Header.Get("Content-Type"), "application/json") || !strings.Contains(body, `"error"`) {
		t.Fatalf("no token: %d %q %s", resp.StatusCode, resp.Header.Get("Content-Type"), body)
	}
	tok := iss.Token(t, map[string]any{"groups": []string{"sdd-users", "sdd-live"}})
	if resp, body := get(t, base+"/views/graph-style", "Authorization", "Bearer "+tok); resp.StatusCode != http.StatusForbidden || strings.TrimSpace(body) != `{"error":"forbidden"}` {
		t.Fatalf("two tenants, none selected: %d %s", resp.StatusCode, body)
	}
}

func TestBoardView(t *testing.T) {
	svc := &boardService{specs: []sdd.Spec{
		{ID: 1, Name: "s-draft", Title: "T1", Status: sdd.SpecDraft},
		{ID: 2, Name: "s-review", Title: "T2", Status: sdd.SpecReview, Progress: &sdd.Progress{Done: 1, Total: 4, Percent: 25}},
	}}
	resp, body := get(t, startViews(t, svc, local())+"/views/board")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d %s", resp.StatusCode, body)
	}
	var v struct {
		Columns []struct {
			Status string
			Specs  []struct {
				Spec     struct{ Name string }
				Progress struct{ Done, Total int }
				Actions  []struct{ Status, Label, Class string }
				Moves    string
			}
		}
	}
	if err := json.Unmarshal([]byte(body), &v); err != nil {
		t.Fatal(err)
	}
	if len(v.Columns) != 6 || v.Columns[0].Status != "draft" || v.Columns[1].Status != "review" {
		t.Fatalf("columns %+v", v.Columns)
	}
	if got := v.Columns[0].Specs; len(got) != 1 || got[0].Spec.Name != "s-draft" {
		t.Errorf("draft column %+v", got)
	}
	rev := v.Columns[1].Specs
	if len(rev) != 1 || rev[0].Spec.Name != "s-review" || rev[0].Progress.Done != 1 || rev[0].Progress.Total != 4 {
		t.Fatalf("review column %+v", rev)
	}
	want := []struct{ Status, Label, Class string }{{"draft", "Back to draft", ""}, {"archived", "Archive", "secondary"}}
	if !slices.Equal(rev[0].Actions, want) || rev[0].Moves != "draft archived approved" {
		t.Errorf("review actions %+v moves %q", rev[0].Actions, rev[0].Moves)
	}
}

func TestBoardViewLanesFollowPriority(t *testing.T) {
	svc := &boardService{specs: []sdd.Spec{
		{ID: 1, Name: "low", Status: sdd.SpecDraft, Priority: 3},
		{ID: 2, Name: "top", Status: sdd.SpecDraft, Priority: 1},
		{ID: 3, Name: "mid", Status: sdd.SpecDraft, Priority: 2},
	}}
	_, body := get(t, startViews(t, svc, local())+"/views/board")
	var v struct {
		Columns []struct {
			Specs []struct{ Spec struct{ Name string } }
		}
	}
	if err := json.Unmarshal([]byte(body), &v); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, s := range v.Columns[0].Specs {
		got = append(got, s.Spec.Name)
	}
	if !slices.Equal(got, []string{"top", "mid", "low"}) {
		t.Errorf("draft lane = %v, want top,mid,low", got)
	}
}

type specViewService struct{ graphService }

func (specViewService) GetSpec(context.Context, sdd.Principal, string) (sdd.SpecView, error) {
	return sdd.SpecView{Spec: sdd.Spec{ID: 5, Name: "alpha", Title: "Alpha", Status: sdd.SpecInProgress},
		Docs: []sdd.DocMeta{{Kind: sdd.DocResearch, Topic: "x", Version: 2}}}, nil
}

func (specViewService) ListDocs(context.Context, sdd.Principal, string, sdd.DocKind) ([]sdd.DocMeta, error) {
	return []sdd.DocMeta{{Kind: sdd.DocResearch, Topic: "x", Version: 1}, {Kind: sdd.DocResearch, Topic: "y", Version: 3}, {Kind: sdd.DocResearch, Topic: "x", Version: 2}}, nil
}

func (specViewService) ListDecisions(context.Context, sdd.Principal, sdd.DecisionFilter) ([]sdd.Decision, error) {
	return nil, nil
}

type taskViewService struct{ taskService }

func (taskViewService) ListComments(context.Context, sdd.Principal, string) ([]sdd.Comment, error) {
	return []sdd.Comment{{ID: 1, Body: "first"}}, nil
}

func TestTaskView(t *testing.T) {
	resp, body := get(t, startViews(t, &taskViewService{}, local())+"/views/task/T-7")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d %s", resp.StatusCode, body)
	}
	var v struct {
		Task      struct{ ID int }
		BlockedBy []struct {
			Href  string
			Other struct{ Title string }
		} `json:"blocked_by"`
		DependsOn []struct{} `json:"depends_on"`
		Children  []struct{ Href string }
		Next      []string
		Comments  []struct{ Body string }
	}
	if err := json.Unmarshal([]byte(body), &v); err != nil {
		t.Fatal(err)
	}
	if v.Task.ID != 7 || len(v.BlockedBy) != 1 || v.BlockedBy[0].Href != "/tasks/9" || v.BlockedBy[0].Other.Title != "Other" ||
		len(v.DependsOn) != 0 || len(v.Children) != 1 || v.Children[0].Href != "/tasks/9" ||
		!slices.Equal(v.Next, []string{"todo", "review", "dropped"}) || len(v.Comments) != 1 || v.Comments[0].Body != "first" {
		t.Errorf("task view %s", body)
	}
}

func TestSpecView(t *testing.T) {
	resp, body := get(t, startViews(t, &specViewService{}, local())+"/views/spec/alpha")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d %s", resp.StatusCode, body)
	}
	var v struct {
		View      struct{ Spec struct{ Name string } }
		Documents []struct {
			Kind, Topic string
			Versions    []struct{ Version int }
		}
		Graph struct {
			Nodes []struct {
				ID, Class, Slot string
				BlockedBy       []string `json:"blocked_by"`
			}
			Edges []struct {
				ID, Label string
				Open      bool
			}
		}
		Nodes []struct{ URL string }
	}
	if err := json.Unmarshal([]byte(body), &v); err != nil {
		t.Fatal(err)
	}
	type edge struct {
		ID, Label string
		Open      bool
	}
	wantEdges := []edge{{"T-2>part_of>T-1", "part_of", false}, {"T-2>depends_on>S-9", "depends_on", true}, {"S-5>contains>T-1", "contains", false}}
	var edges []edge
	for _, e := range v.Graph.Edges {
		edges = append(edges, edge(e))
	}
	if !slices.Equal(edges, wantEdges) {
		t.Errorf("edges %+v, want %+v", edges, wantEdges)
	}
	if n := v.Graph.Nodes[2]; n.ID != "T-2" || n.Class != "todo blocked" || n.Slot != "todo" || !slices.Equal(n.BlockedBy, []string{"S-9"}) {
		t.Errorf("dependent node %+v", n)
	}
	urls := []string{}
	for _, n := range v.Nodes {
		urls = append(urls, n.URL)
	}
	if len(v.Documents) != 1 || v.Documents[0].Kind != "research" || v.Documents[0].Topic != "x" || len(v.Documents[0].Versions) != 2 ||
		v.Documents[0].Versions[0].Version != 2 || v.Documents[0].Versions[1].Version != 1 {
		t.Errorf("documents %+v", v.Documents)
	}
	if v.View.Spec.Name != "alpha" || !slices.Equal(urls, []string{"/specs/alpha", "/tasks/1", "/tasks/2", "/specs/S-9"}) {
		t.Errorf("view %+v nodes %v", v.View, urls)
	}
}
