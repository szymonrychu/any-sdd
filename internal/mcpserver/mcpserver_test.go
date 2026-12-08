package mcpserver_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/szymonrychu/any-sdd/internal/mcpserver"
	"github.com/szymonrychu/any-sdd/internal/sdd"
)

// fakeSvc embeds the interface: a test overrides only what it calls, any other
// call panics.
type fakeSvc struct {
	sdd.Service
	putDoc    func(spec string, in sdd.DocInput) (sdd.Document, error)
	getSpec   func() (sdd.SpecView, error)
	listSpecs func() ([]sdd.Spec, error)
}

func (f fakeSvc) PutDoc(_ context.Context, _ sdd.Principal, spec string, in sdd.DocInput) (sdd.Document, error) {
	return f.putDoc(spec, in)
}

func (f fakeSvc) GetSpec(context.Context, sdd.Principal, string) (sdd.SpecView, error) {
	return f.getSpec()
}

func (f fakeSvc) ListSpecs(context.Context, sdd.Principal, sdd.SpecFilter) ([]sdd.Spec, error) {
	return f.listSpecs()
}

func connect(t *testing.T, svc sdd.Service) *mcp.ClientSession {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	srv := mcpserver.New(svc, mcpserver.Fixed(sdd.Principal{}), slog.New(slog.NewTextHandler(io.Discard, nil)), mcpserver.Options{})
	ct, st := mcp.NewInMemoryTransports()
	ss, err := srv.Connect(ctx, st, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ss.Close() })
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	return cs
}

func call(t *testing.T, cs *mcp.ClientSession, tool string, args map[string]any) *mcp.CallToolResult {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: tool, Arguments: args})
	if err != nil {
		t.Fatalf("protocol error, want a tool result: %v", err)
	}
	return res
}

func TestToolsListed(t *testing.T) {
	cs := connect(t, fakeSvc{})
	res, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	readers := []string{"spec_list", "spec_get", "doc_get", "task_get", "task_list", "graph", "history"}
	writers := []string{"spec_create", "spec_update", "doc_put", "approve", "task_create", "task_update", "edge_add", "edge_remove"}
	got := map[string]bool{}
	for _, tool := range res.Tools {
		got[tool.Name] = tool.Annotations != nil && tool.Annotations.ReadOnlyHint
	}
	if len(got) != len(readers)+len(writers) {
		t.Fatalf("tools = %v, want %d", got, len(readers)+len(writers))
	}
	for _, n := range readers {
		if ro, ok := got[n]; !ok || !ro {
			t.Errorf("%s: listed %v, read-only %v, want listed and read-only", n, ok, ro)
		}
	}
	for _, n := range writers {
		if ro, ok := got[n]; !ok || ro {
			t.Errorf("%s: listed %v, read-only %v, want listed and writable", n, ok, ro)
		}
	}
}

func TestToolErrorsArePublicMessages(t *testing.T) {
	const secret = "pq: relation specs at 10.0.0.7"
	cases := []struct {
		name string
		err  error
		want string
	}{
		{"not found", fmt.Errorf("%w: spec S-9 in tenant t1 (%s)", sdd.ErrNotFound, secret), "not found"},
		{"forbidden", fmt.Errorf("%w: group %s", sdd.ErrForbidden, secret), "forbidden"},
		{"unauthenticated", &sdd.Unauthenticated{Reason: secret}, "unauthenticated"},
		{"conflict keeps its rule text", fmt.Errorf("%w: draft to done is not allowed", sdd.ErrConflict), "conflict: draft to done is not allowed"},
		{"invalid keeps its rule text", fmt.Errorf("%w: title is required", sdd.ErrInvalid), "invalid input: title is required"},
		{"internal", errors.New(secret), "internal error"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			cs := connect(t, fakeSvc{getSpec: func() (sdd.SpecView, error) { return sdd.SpecView{}, c.err }})
			res := call(t, cs, "spec_get", map[string]any{"spec": "S-9"})
			if !res.IsError || len(res.Content) == 0 {
				t.Fatalf("result = %+v, want a tool error", res)
			}
			text := res.Content[0].(*mcp.TextContent).Text
			if text != c.want {
				t.Errorf("message = %q, want %q", text, c.want)
			}
			if strings.Contains(text, "10.0.0.7") || strings.Contains(text, "tenant") {
				t.Errorf("message leaks internals: %q", text)
			}
		})
	}
}

func TestDocPutPassesImplPlanFields(t *testing.T) {
	var gotSpec string
	var got sdd.DocInput
	cs := connect(t, fakeSvc{putDoc: func(spec string, in sdd.DocInput) (sdd.Document, error) {
		gotSpec, got = spec, in
		return sdd.Document{Body: in.Body}, nil
	}})
	res := call(t, cs, "doc_put", map[string]any{
		"spec": "S-3", "kind": "impl_plan", "body": "steps", "note": "first",
		"impl_plan": map[string]any{"goal": "g", "architecture": "a", "tech_stack": "go", "constraints": []string{"c1"}, "review_focus": []string{"r1", "r2"}},
	})
	if res.IsError {
		t.Fatalf("tool error: %v", res.Content[0].(*mcp.TextContent).Text)
	}
	want := sdd.DocInput{Kind: sdd.DocImplPlan, Body: "steps", Note: "first",
		ImplPlan: &sdd.ImplPlan{Goal: "g", Architecture: "a", TechStack: "go", Constraints: []string{"c1"}, ReviewFocus: []string{"r1", "r2"}}}
	b1, _ := json.Marshal(got)
	b2, _ := json.Marshal(want)
	if gotSpec != "S-3" || string(b1) != string(b2) {
		t.Fatalf("service got spec %q input %s, want S-3 %s", gotSpec, b1, b2)
	}
}

func TestBadReferenceIsInvalidInput(t *testing.T) {
	cs := connect(t, fakeSvc{})
	for tool, args := range map[string]map[string]any{
		"task_get": {"task": "S-1"},
		"edge_add": {"from": "T-1", "relation": "depends_on", "to": "nope"},
		"history":  {"task": "x"},
	} {
		res := call(t, cs, tool, args)
		if !res.IsError {
			t.Errorf("%s: want a tool error, got %+v", tool, res)
		}
		if tool == "task_get" {
			if msg := res.Content[0].(*mcp.TextContent).Text; !strings.HasPrefix(msg, "invalid input") {
				t.Errorf("task_get message = %q, want prefix \"invalid input\"", msg)
			}
		}
	}
}

func TestNilListsAreEmptyArrays(t *testing.T) {
	cs := connect(t, fakeSvc{listSpecs: func() ([]sdd.Spec, error) { return nil, nil }})
	res := call(t, cs, "spec_list", nil)
	if res.IsError {
		t.Fatalf("tool error: %v", res.Content[0].(*mcp.TextContent).Text)
	}
	if b, _ := json.Marshal(res.StructuredContent); !slices.Equal(b, []byte(`{"items":[]}`)) {
		t.Fatalf("structured = %s, want {\"items\":[]}", b)
	}
}
