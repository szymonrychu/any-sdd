package mcpserver_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/damnedmaker/any-sdd/internal/mcpserver"
	"github.com/damnedmaker/any-sdd/internal/sdd"
)

// fakeSvc embeds the interface: a test overrides only what it calls, any other
// call panics.
type fakeSvc struct {
	sdd.Service
	putDoc    func(spec string, in sdd.DocInput) (sdd.Document, error)
	getSpec   func() (sdd.SpecView, error)
	listSpecs func() ([]sdd.Spec, error)
	graph     func() (sdd.Graph, error)
	history   func() ([]sdd.Event, error)
}

func (f fakeSvc) Graph(context.Context, sdd.Principal, string) (sdd.Graph, error) { return f.graph() }

func (f fakeSvc) History(context.Context, sdd.Principal, sdd.HistoryFilter) ([]sdd.Event, error) {
	return f.history()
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

// cardSvc keeps the cards of one tree and records the publish call.
type cardSvc struct {
	sdd.Service
	cards     []sdd.Card
	pubKey    sdd.CardKey
	pubHeader *sdd.ImplPlan
	pubNote   string
}

func (c *cardSvc) AddCardTree(_ context.Context, _ sdd.Principal, _ string, key sdd.CardKey, parent, _ int, nodes []sdd.CardNode) ([]sdd.Card, error) {
	var added []sdd.Card
	var walk func(parent int, ns []sdd.CardNode)
	walk = func(parent int, ns []sdd.CardNode) {
		for i, n := range ns {
			card := sdd.Card{ID: len(c.cards) + 1, Kind: key.Kind, Parent: parent, Position: i, Title: n.Title, Body: n.Body}
			c.cards = append(c.cards, card)
			added = append(added, card)
			walk(card.ID, n.Children)
		}
	}
	walk(parent, nodes)
	return added, nil
}

func (c *cardSvc) Outline(context.Context, sdd.Principal, string, sdd.CardKey) ([]sdd.OutlineNode, error) {
	var build func(parent int) []sdd.OutlineNode
	build = func(parent int) []sdd.OutlineNode {
		var out []sdd.OutlineNode
		for _, card := range c.cards {
			if card.Parent == parent {
				out = append(out, sdd.OutlineNode{Card: card, Children: build(card.ID)})
			}
		}
		return out
	}
	return build(0), nil
}

func (c *cardSvc) PublishOutline(_ context.Context, _ sdd.Principal, _ string, key sdd.CardKey, header *sdd.ImplPlan, note string) (sdd.Document, error) {
	c.pubKey, c.pubHeader, c.pubNote = key, header, note
	return sdd.Document{Kind: key.Kind, Version: 1}, nil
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
	readers := []string{"spec_list", "spec_get", "doc_get", "task_get", "task_list", "graph", "history", "outline_get", "comment_list", "link_list", "todo_list", "decision_list", "subscription_list"}
	writers := []string{"spec_create", "spec_update", "spec_move", "doc_put", "approve", "task_create", "task_update", "edge_add", "edge_remove",
		"card_add", "card_update", "card_move", "card_delete", "card_split", "card_join", "card_tree_add", "outline_publish",
		"outline_import", "task_tree_create", "comment_add", "link_add", "link_remove", "todo_add", "todo_withdraw", "todo_reopen", "decision_add", "decision_decide", "card_explode", "subscribe", "unsubscribe"}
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
		{"agent approval keeps its fixed text only", fmt.Errorf("%w: group %s", sdd.ErrAgentApproval, secret), sdd.ErrAgentApproval.Error()},
		{"web approval keeps its link", fmt.Errorf("%w: https://sdd.example.com/x", sdd.ErrWebApproval), sdd.ErrWebApproval.Error() + ": https://sdd.example.com/x"},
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

// Structured output is validated against the declared schema, so these fail
// when the schema does not match the JSON the domain types encode to.
func TestRefsAndNilMapsPassOutputValidation(t *testing.T) {
	spec := sdd.Ref{Type: sdd.NodeSpec, ID: 3}
	task := sdd.Ref{Type: sdd.NodeTask, ID: 7}
	cs := connect(t, fakeSvc{
		graph: func() (sdd.Graph, error) {
			return sdd.Graph{Spec: "s", Nodes: []sdd.Node{{Ref: spec, Title: "s"}, {Ref: task, Title: "t"}},
				Edges: []sdd.Edge{{From: task, Relation: sdd.RelDependsOn, To: spec}}}, nil
		},
		history: func() ([]sdd.Event, error) {
			return []sdd.Event{{Seq: 1, Spec: "s", Entity: task, Kind: "task_created"}}, nil
		},
		getSpec: func() (sdd.SpecView, error) { return sdd.SpecView{Spec: sdd.Spec{Name: "s"}}, nil },
	})
	for tool, args := range map[string]map[string]any{
		"graph":    {"spec": "s"},
		"history":  {"spec": "s"},
		"spec_get": {"spec": "s"},
	} {
		res := call(t, cs, tool, args)
		if res.IsError {
			t.Errorf("%s: %v", tool, res.Content[0].(*mcp.TextContent).Text)
			continue
		}
		raw, _ := json.Marshal(res.StructuredContent)
		if tool != "spec_get" && !strings.Contains(string(raw), `"T-7"`) {
			t.Errorf("%s output = %s, want ref T-7", tool, raw)
		}
	}
}

func TestMissingEntityIsNamed(t *testing.T) {
	cs := connect(t, fakeSvc{getSpec: func() (sdd.SpecView, error) {
		return sdd.SpecView{}, fmt.Errorf("lookup: %w", sdd.NotFound("spec %s", "nope"))
	}})
	res := call(t, cs, "spec_get", map[string]any{"spec": "nope"})
	if text := res.Content[0].(*mcp.TextContent).Text; !res.IsError || text != "not found: spec nope" {
		t.Errorf("result = %v %q, want the error naming the spec", res.IsError, text)
	}
}

func TestEnumArgumentsAreDeclaredAndChecked(t *testing.T) {
	cs := connect(t, fakeSvc{})
	res, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range res.Tools {
		if tool.Name != "task_update" {
			continue
		}
		raw, _ := json.Marshal(tool.InputSchema)
		if !strings.Contains(string(raw), `"enum":["todo","in_progress","review","done","dropped"]`) {
			t.Errorf("task_update schema = %s, want the status enum", raw)
		}
	}
	got := call(t, cs, "task_update", map[string]any{"task": "T-1", "status": "doing"})
	if !got.IsError || !strings.Contains(got.Content[0].(*mcp.TextContent).Text, "status") {
		t.Errorf("result = %+v, want a validation error naming status", got)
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

func TestCardTreeAddOutlinePublishRoundTrip(t *testing.T) {
	svc := &cardSvc{}
	cs := connect(t, svc)
	key := map[string]any{"spec": "S-1", "kind": "impl_plan"}
	with := func(extra map[string]any) map[string]any {
		m := map[string]any{}
		for k, v := range key {
			m[k] = v
		}
		for k, v := range extra {
			m[k] = v
		}
		return m
	}
	res := call(t, cs, "card_tree_add", with(map[string]any{"nodes": []any{
		map[string]any{"title": "root", "children": []any{
			map[string]any{"title": "a", "body": "text"},
			map[string]any{"title": "b"},
		}},
	}}))
	if res.IsError {
		t.Fatalf("card_tree_add: %v", res.Content[0].(*mcp.TextContent).Text)
	}
	if b, _ := json.Marshal(res.StructuredContent); !strings.Contains(string(b), `"title":"b"`) || len(svc.cards) != 3 {
		t.Fatalf("card_tree_add stored %d cards, result %s, want 3 cards listed", len(svc.cards), b)
	}
	res = call(t, cs, "outline_get", key)
	if res.IsError {
		t.Fatalf("outline_get: %v", res.Content[0].(*mcp.TextContent).Text)
	}
	b, _ := json.Marshal(res.StructuredContent)
	var out struct {
		Items []struct {
			Title    string `json:"title"`
			Children []struct {
				Title string `json:"title"`
			} `json:"children"`
		} `json:"items"`
	}
	if err := json.Unmarshal(b, &out); err != nil || len(out.Items) != 1 || out.Items[0].Title != "root" || len(out.Items[0].Children) != 2 || out.Items[0].Children[1].Title != "b" {
		t.Fatalf("outline = %s (%v), want root with children a, b", b, err)
	}
	res = call(t, cs, "outline_publish", with(map[string]any{"note": "v1", "impl_plan": map[string]any{"goal": "g", "architecture": "a", "tech_stack": "go"}}))
	if res.IsError {
		t.Fatalf("outline_publish: %v", res.Content[0].(*mcp.TextContent).Text)
	}
	if svc.pubKey.Kind != sdd.DocImplPlan || svc.pubNote != "v1" || svc.pubHeader == nil || svc.pubHeader.Goal != "g" {
		t.Fatalf("publish got key %+v header %+v note %q", svc.pubKey, svc.pubHeader, svc.pubNote)
	}
}

// recSvc records the arguments each card service call receives.
type recSvc struct {
	sdd.Service
	got string
}

func (r *recSvc) rec(format string, a ...any) { r.got = fmt.Sprintf(format, a...) }

func (r *recSvc) AddCard(_ context.Context, _ sdd.Principal, spec string, in sdd.CardInput) (sdd.Card, error) {
	r.rec("%s %s %d %d %q %q", spec, in.Kind, in.Parent, in.Position, in.Title, in.Body)
	return sdd.Card{}, nil
}

func (r *recSvc) UpdateCard(_ context.Context, _ sdd.Principal, spec string, id int, p sdd.CardPatch) (sdd.Card, error) {
	r.rec("%s %d title=%q body=%v", spec, id, *p.Title, p.Body)
	return sdd.Card{}, nil
}

func (r *recSvc) MoveCard(_ context.Context, _ sdd.Principal, spec string, id, parent, pos int) (sdd.Card, error) {
	r.rec("%s %d %d %d", spec, id, parent, pos)
	return sdd.Card{}, nil
}

func (r *recSvc) DeleteCard(_ context.Context, _ sdd.Principal, spec string, id int) error {
	r.rec("%s %d", spec, id)
	return nil
}

func (r *recSvc) SplitCard(_ context.Context, _ sdd.Principal, spec string, id, at int, title string) (sdd.Card, error) {
	r.rec("%s %d %d %q", spec, id, at, title)
	return sdd.Card{}, nil
}

func (r *recSvc) JoinCard(_ context.Context, _ sdd.Principal, spec string, id int) (sdd.Card, error) {
	r.rec("%s %d", spec, id)
	return sdd.Card{}, nil
}

func (r *recSvc) ExplodeCard(_ context.Context, _ sdd.Principal, spec string, id, splitLevel int) ([]sdd.Card, error) {
	r.rec("%s %d %d", spec, id, splitLevel)
	return nil, nil
}

func TestCardToolsBindArguments(t *testing.T) {
	tests := []struct {
		tool string
		args map[string]any
		want string
	}{
		{"card_add", map[string]any{"spec": "S-1", "kind": "plan", "parent": 2, "position": 1, "title": "t", "body": "b"}, `S-1 plan 2 1 "t" "b"`},
		{"card_update", map[string]any{"spec": "S-1", "card": 4, "title": "new"}, `S-1 4 title="new" body=<nil>`},
		{"card_move", map[string]any{"spec": "S-1", "card": 4, "parent": 2, "position": 3}, "S-1 4 2 3"},
		{"card_delete", map[string]any{"spec": "S-1", "card": 4}, "S-1 4"},
		{"card_split", map[string]any{"spec": "S-1", "card": 4, "at": 7, "title": "tail"}, `S-1 4 7 "tail"`},
		{"card_join", map[string]any{"spec": "S-1", "card": 4}, "S-1 4"},
		{"card_explode", map[string]any{"spec": "S-1", "card": 4, "split_level": 2}, "S-1 4 2"},
	}
	for _, tc := range tests {
		t.Run(tc.tool, func(t *testing.T) {
			svc := &recSvc{}
			res := call(t, connect(t, svc), tc.tool, tc.args)
			if res.IsError {
				t.Fatalf("%s: %v", tc.tool, res.Content[0].(*mcp.TextContent).Text)
			}
			if svc.got != tc.want {
				t.Fatalf("%s bound %q, want %q", tc.tool, svc.got, tc.want)
			}
		})
	}
}

type importSvc struct {
	sdd.Service
	spec string
	got  sdd.OutlineImport
}

func (i *importSvc) ImportOutline(_ context.Context, _ sdd.Principal, spec string, in sdd.OutlineImport) ([]sdd.Card, error) {
	i.spec, i.got = spec, in
	return []sdd.Card{{ID: 7}, {ID: 8}, {ID: 9}}, nil
}

func TestOutlineImportForwardsAndTakesCustomKinds(t *testing.T) {
	svc := &importSvc{}
	cs := connect(t, svc)
	res := call(t, cs, "outline_import", map[string]any{"spec": "s", "kind": "adr", "from_document": true, "split_level": 2, "replace": true, "title": "T"})
	if res.IsError {
		t.Fatal(res.Content[0].(*mcp.TextContent).Text)
	}
	raw, _ := json.Marshal(res.StructuredContent)
	want := sdd.OutlineImport{CardKey: sdd.CardKey{Kind: "adr"}, Title: "T", SplitLevel: 2, Replace: true, FromDocument: true}
	if string(raw) != `{"cards":3,"root":7}` || svc.spec != "s" || svc.got != want {
		t.Errorf("output = %s, forwarded %q %+v", raw, svc.spec, svc.got)
	}
	res = call(t, cs, "outline_import", map[string]any{"spec": "s", "kind": "Bad Kind", "markdown": "# x"})
	if !res.IsError {
		t.Errorf("bad kind accepted: %+v", res)
	}
}

type docSvc struct {
	sdd.Service
	gotVersion int
}

func (d *docSvc) ListDocs(context.Context, sdd.Principal, string, sdd.DocKind) ([]sdd.DocMeta, error) {
	return []sdd.DocMeta{{Kind: sdd.DocResearch, Version: 3, Topic: "b"}, {Kind: sdd.DocResearch, Version: 2, Topic: "a"}}, nil
}

func (d *docSvc) GetDoc(_ context.Context, _ sdd.Principal, _ string, kind sdd.DocKind, version int) (sdd.Document, error) {
	d.gotVersion = version
	return sdd.Document{DocMeta: sdd.DocMeta{Kind: kind, Version: version}}, nil
}

func TestDocGetByResearchTopic(t *testing.T) {
	svc := &docSvc{}
	cs := connect(t, svc)
	if res := call(t, cs, "doc_get", map[string]any{"spec": "s", "kind": "research", "topic": "a"}); res.IsError || svc.gotVersion != 2 {
		t.Errorf("topic a: %+v version %d, want 2", res, svc.gotVersion)
	}
	res := call(t, cs, "doc_get", map[string]any{"spec": "s", "kind": "research", "topic": "zzz"})
	if text := res.Content[0].(*mcp.TextContent).Text; !res.IsError || !strings.HasPrefix(text, "not found: research topic") {
		t.Errorf("missing topic = %q", text)
	}
}

type partSvc struct{ sdd.Service }

func (partSvc) GetDoc(context.Context, sdd.Principal, string, sdd.DocKind, int) (sdd.Document, error) {
	return sdd.Document{DocMeta: sdd.DocMeta{Kind: sdd.DocPlan, Version: 1}, Body: "# Plan\n\n## A\n"}, nil
}

func (partSvc) Outline(context.Context, sdd.Principal, string, sdd.CardKey) ([]sdd.OutlineNode, error) {
	a := sdd.OutlineNode{Card: sdd.Card{ID: 2, Title: "A"}}
	return []sdd.OutlineNode{{Card: sdd.Card{ID: 1, Title: "Plan"}, Children: []sdd.OutlineNode{a}}}, nil
}

func TestDocGetContentsAndCard(t *testing.T) {
	cs := connect(t, partSvc{})
	structured := func(args map[string]any) string {
		args["spec"], args["kind"] = "s", "plan"
		res := call(t, cs, "doc_get", args)
		if res.IsError {
			t.Fatalf("%v: %+v", args, res.Content[0])
		}
		raw, _ := json.Marshal(res.StructuredContent)
		return string(raw)
	}
	if got := structured(map[string]any{}); !strings.Contains(got, `"body":"# Plan\n\n## A\n"`) || strings.Contains(got, "sections") {
		t.Errorf("whole = %s", got)
	}
	if got, want := structured(map[string]any{"toc": true}), `{"sections":[{"card":1,"level":1,"size":13,"title":"Plan"},{"card":2,"level":2,"size":5,"title":"A"}]}`; got != want {
		t.Errorf("toc = %s, want %s", got, want)
	}
	if got := structured(map[string]any{"card": 2}); !strings.Contains(got, `"body":"## A\n"`) {
		t.Errorf("card = %s", got)
	}
}

type taskListSvc struct{ sdd.Service }

func (taskListSvc) ListTasks(context.Context, sdd.Principal, sdd.TaskFilter) ([]sdd.Task, error) {
	parent := sdd.Ref{Type: sdd.NodeTask, ID: 1}
	return []sdd.Task{{ID: 2, Title: "t", Body: "long body", Evidence: "long proof", PartOf: &parent, DependsOn: []sdd.Ref{{Type: sdd.NodeSpec, ID: 4}}}}, nil
}

func TestTaskListBriefDropsBodiesKeepsLinks(t *testing.T) {
	cs := connect(t, taskListSvc{})
	res := call(t, cs, "task_list", map[string]any{"spec": "s", "brief": true})
	raw, _ := json.Marshal(res.StructuredContent)
	if res.IsError || strings.Contains(string(raw), "long body") || strings.Contains(string(raw), "long proof") || !strings.Contains(string(raw), `"part_of":"T-1"`) || !strings.Contains(string(raw), `"depends_on":["S-4"]`) {
		t.Errorf("task_list brief = %s", raw)
	}
}

type taskUpdateSvc struct {
	sdd.Service
	patch *sdd.TaskPatch
}

func (s taskUpdateSvc) UpdateTask(_ context.Context, _ sdd.Principal, _ sdd.TaskID, patch sdd.TaskPatch) (sdd.Task, error) {
	*s.patch = patch
	return sdd.Task{ID: 2, Evidence: *patch.Evidence}, nil
}

func TestTaskUpdateTakesEvidence(t *testing.T) {
	var patch sdd.TaskPatch
	cs := connect(t, taskUpdateSvc{patch: &patch})
	res := call(t, cs, "task_update", map[string]any{"task": "T-2", "status": "done", "evidence": "commit 1a2b3c"})
	raw, _ := json.Marshal(res.StructuredContent)
	if res.IsError || patch.Evidence == nil || *patch.Evidence != "commit 1a2b3c" || !strings.Contains(string(raw), `"evidence":"commit 1a2b3c"`) {
		t.Errorf("task_update = %s, patch %+v", raw, patch)
	}
}

type decisionListSvc struct{ sdd.Service }

func (decisionListSvc) ListDecisions(context.Context, sdd.Principal, sdd.DecisionFilter) ([]sdd.Decision, error) {
	return []sdd.Decision{{ID: 3, Spec: "s", Question: "Which?", Options: []string{"a", "b"}, OptionIDs: []int{1, 2}, Parent: 2, ParentOption: 1, State: "open", Recommended: 1, Chosen: -1, Note: "why"}}, nil
}

func TestDecisionListBrief(t *testing.T) {
	cs := connect(t, decisionListSvc{})
	res := call(t, cs, "decision_list", map[string]any{"spec": "s", "brief": true})
	raw, _ := json.Marshal(res.StructuredContent)
	if want := `{"items":[{"chosen":-1,"id":3,"options":["a","b"],"parent":2,"question":"Which?","recommended":1,"state":"open"}]}`; res.IsError || string(raw) != want {
		t.Errorf("brief = %s, want %s", raw, want)
	}
	res = call(t, cs, "decision_list", map[string]any{"spec": "s"})
	raw, _ = json.Marshal(res.StructuredContent)
	if res.IsError || !strings.Contains(string(raw), `"note":"why"`) || !strings.Contains(string(raw), `"option_ids":[1,2]`) {
		t.Errorf("full = %s", raw)
	}
}

type notesSvc struct {
	sdd.Service
	got sdd.DecisionInput
}

func (n *notesSvc) AddDecision(_ context.Context, _ sdd.Principal, _ string, in sdd.DecisionInput) (sdd.Decision, error) {
	n.got = in
	task := sdd.Ref{Type: sdd.NodeTask, ID: 2}
	return sdd.Decision{ID: 1, Spec: "s", Task: &task, Question: in.Question, Options: in.Options, Recommended: in.Recommended, Chosen: in.Chosen}, nil
}

func (n *notesSvc) ListComments(context.Context, sdd.Principal, string) ([]sdd.Comment, error) {
	return []sdd.Comment{{ID: 1, Spec: "s", Body: "on the spec"}}, nil
}

func TestDecisionAddDefaultsToOpenWithoutRecommendation(t *testing.T) {
	svc := &notesSvc{}
	cs := connect(t, svc)
	res := call(t, cs, "decision_add", map[string]any{"target": "T-2", "question": "Which?", "options": []string{"a", "b"}})
	if res.IsError || svc.got.Recommended != -1 || svc.got.Chosen != -1 {
		t.Fatalf("result %+v input %+v", res, svc.got)
	}
	call(t, cs, "decision_add", map[string]any{"target": "T-2", "question": "Which?", "options": []string{"a", "b"}, "recommended": 0, "chosen": 1})
	if svc.got.Recommended != 0 || svc.got.Chosen != 1 {
		t.Errorf("input %+v, want recommended 0 chosen 1", svc.got)
	}
	if res := call(t, cs, "comment_list", map[string]any{"target": "s"}); res.IsError {
		t.Errorf("comment_list: %v", res.Content[0].(*mcp.TextContent).Text)
	}
}

func TestDecisionAddPassesCard(t *testing.T) {
	svc := &notesSvc{}
	cs := connect(t, svc)
	res := call(t, cs, "decision_add", map[string]any{"target": "s", "question": "Which?", "options": []string{"a", "b"}, "card": 5})
	if res.IsError || svc.got.Card != 5 {
		t.Errorf("result %+v input %+v, want card 5", res, svc.got)
	}
}

type decideSvc struct {
	sdd.Service
	id  int64
	got sdd.DecideInput
	add sdd.DecisionInput
}

func (d *decideSvc) Decide(_ context.Context, _ sdd.Principal, id int64, in sdd.DecideInput) (sdd.Decision, error) {
	d.id, d.got = id, in
	return sdd.Decision{ID: id}, nil
}

func (d *decideSvc) AddDecision(_ context.Context, _ sdd.Principal, _ string, in sdd.DecisionInput) (sdd.Decision, error) {
	d.add = in
	return sdd.Decision{ID: 1}, nil
}

func TestDecisionDecideTakesChosenReplacedByOrWithdraw(t *testing.T) {
	svc := &decideSvc{}
	cs := connect(t, svc)
	call(t, cs, "decision_decide", map[string]any{"decision": 3, "chosen": 0, "note": "n"})
	if svc.id != 3 || svc.got.Chosen == nil || *svc.got.Chosen != 0 || svc.got.Note != "n" {
		t.Errorf("chosen: id %d input %+v", svc.id, svc.got)
	}
	call(t, cs, "decision_decide", map[string]any{"decision": 4, "replaced_by": 9})
	if svc.id != 4 || svc.got.Chosen != nil || svc.got.ReplacedBy != 9 {
		t.Errorf("replaced_by: id %d input %+v", svc.id, svc.got)
	}
	call(t, cs, "decision_decide", map[string]any{"decision": 5, "withdraw": true})
	if svc.id != 5 || !svc.got.Withdraw {
		t.Errorf("withdraw: id %d input %+v", svc.id, svc.got)
	}
}

func TestDecisionAddPassesReplaces(t *testing.T) {
	svc := &decideSvc{}
	cs := connect(t, svc)
	call(t, cs, "decision_add", map[string]any{"target": "s", "question": "Which?", "options": []string{"a", "b"}, "replaces": 11})
	if svc.add.Replaces != 11 {
		t.Errorf("input %+v, want replaces 11", svc.add)
	}
}

type moveSvc struct {
	sdd.Service
	order []string
}

func (m *moveSvc) ListSpecs(context.Context, sdd.Principal, sdd.SpecFilter) ([]sdd.Spec, error) {
	var out []sdd.Spec
	for _, n := range m.order {
		out = append(out, sdd.Spec{Name: n})
	}
	return out, nil
}

func (m *moveSvc) MoveSpec(_ context.Context, _ sdd.Principal, spec, rel string, before bool) (sdd.Spec, error) {
	if !slices.Contains(m.order, spec) || !slices.Contains(m.order, rel) {
		return sdd.Spec{}, sdd.NotFound("spec %s", spec)
	}
	m.order = slices.DeleteFunc(m.order, func(n string) bool { return n == spec })
	i := slices.Index(m.order, rel)
	if !before {
		i++
	}
	m.order = slices.Insert(m.order, i, spec)
	return sdd.Spec{Name: spec}, nil
}

func TestSpecMoveReordersSpecList(t *testing.T) {
	cs := connect(t, &moveSvc{order: []string{"a", "b", "c"}})
	if res := call(t, cs, "spec_move", map[string]any{"spec": "c", "relative_to": "a", "position": "before"}); res.IsError {
		t.Fatalf("tool error: %v", res.Content[0].(*mcp.TextContent).Text)
	}
	res := call(t, cs, "spec_list", nil)
	b, _ := json.Marshal(res.StructuredContent)
	var out struct{ Items []sdd.Spec }
	if err := json.Unmarshal(b, &out); err != nil || len(out.Items) != 3 || out.Items[0].Name != "c" || out.Items[1].Name != "a" {
		t.Fatalf("list = %s, want c,a,b", b)
	}
	if res := call(t, cs, "spec_move", map[string]any{"spec": "nope", "relative_to": "a", "position": "after"}); !res.IsError {
		t.Fatal("unknown spec: want a tool error")
	}
	if res := call(t, cs, "spec_move", map[string]any{"spec": "a", "relative_to": "b", "position": "beside"}); !res.IsError {
		t.Fatal("bad position: want a tool error")
	}
}

func TestDecisionTreeFieldsPassThrough(t *testing.T) {
	svc := &decideSvc{}
	cs := connect(t, svc)
	call(t, cs, "decision_add", map[string]any{"target": "s", "question": "Which?", "options": []string{"a", "b"}, "parent": 4, "parent_option": 2})
	if svc.add.Parent != 4 || svc.add.ParentOption != 2 {
		t.Errorf("input %+v, want parent 4 option 2", svc.add)
	}
	call(t, cs, "decision_decide", map[string]any{"decision": 4, "options": []map[string]any{{"id": 1, "text": "a"}, {"text": "c"}}})
	if want := []sdd.OptionEdit{{ID: 1, Text: "a"}, {Text: "c"}}; !reflect.DeepEqual(svc.got.Options, want) {
		t.Errorf("options = %+v, want %+v", svc.got.Options, want)
	}
}

// statusSvc lists one live and one archived spec, filtered by status.
type statusSvc struct{ sdd.Service }

func (statusSvc) ListSpecs(_ context.Context, _ sdd.Principal, f sdd.SpecFilter) ([]sdd.Spec, error) {
	all := []sdd.Spec{
		{ID: 1, Name: "live", Title: "Live", Status: sdd.SpecDraft, Labels: []string{"x"}, Priority: 1},
		{ID: 2, Name: "old", Title: "Old", Status: sdd.SpecArchived, Labels: []string{"x"}, Priority: 2},
	}
	return slices.DeleteFunc(all, func(s sdd.Spec) bool { return f.Status != "" && s.Status != f.Status }), nil
}

func TestSpecListArchivedAndBrief(t *testing.T) {
	cs := connect(t, statusSvc{})
	tools, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range tools.Tools {
		if schema, _ := json.Marshal(tool.OutputSchema); tool.Name == "spec_list" && !strings.Contains(string(schema), `"priority"`) {
			t.Errorf("spec_list items are untyped: %s", schema)
		}
	}
	for _, tc := range []struct {
		name  string
		args  map[string]any
		items int
		left  int
	}{
		{"default", nil, 1, 1},
		{"include_archived", map[string]any{"include_archived": true}, 2, 0},
		{"status archived", map[string]any{"status": "archived"}, 1, 0},
		{"brief", map[string]any{"brief": true}, 1, 1},
	} {
		res := call(t, cs, "spec_list", tc.args)
		b, _ := json.Marshal(res.StructuredContent)
		var out struct {
			Items []map[string]any `json:"items"`
			Left  int              `json:"archived_left_out"`
		}
		if err := json.Unmarshal(b, &out); err != nil || res.IsError || len(out.Items) != tc.items || out.Left != tc.left {
			t.Fatalf("%s: %s %v", tc.name, b, err)
		}
		if _, full := out.Items[0]["priority"]; full == (tc.name == "brief") {
			t.Errorf("%s: items = %s", tc.name, b)
		}
	}
}

type linkSvc struct {
	fakeSvc
	target  string
	added   sdd.LinkInput
	removed int64
}

func (l *linkSvc) AddLink(_ context.Context, _ sdd.Principal, target string, in sdd.LinkInput) (sdd.Link, error) {
	l.target, l.added = target, in
	return sdd.Link{ID: 4, Spec: "s", Kind: in.Kind, URL: in.URL}, nil
}

func (l *linkSvc) RemoveLink(_ context.Context, _ sdd.Principal, id int64) error {
	l.removed = id
	return nil
}

func TestLinkToolsBindArguments(t *testing.T) {
	svc := &linkSvc{}
	cs := connect(t, svc)
	res := call(t, cs, "link_add", map[string]any{"target": "T-1", "kind": "ci_run", "url": "https://example.com/run/1"})
	if res.IsError || svc.target != "T-1" || svc.added != (sdd.LinkInput{Kind: sdd.LinkCIRun, URL: "https://example.com/run/1"}) {
		t.Errorf("link_add: %+v, service got %q %+v", res, svc.target, svc.added)
	}
	if res := call(t, cs, "link_add", map[string]any{"target": "T-1", "kind": "branch", "url": "https://example.com"}); !res.IsError {
		t.Error("an unknown kind was accepted")
	}
	if res := call(t, cs, "link_remove", map[string]any{"link": 4}); res.IsError || svc.removed != 4 {
		t.Errorf("link_remove: %+v, removed %d", res, svc.removed)
	}
}

type todoSvc struct {
	fakeSvc
	added  sdd.TodoInput
	reason string
}

func (s *todoSvc) AddTodo(_ context.Context, _ sdd.Principal, _ string, in sdd.TodoInput) (sdd.Todo, error) {
	s.added = in
	return sdd.Todo{ID: 1, Spec: "s", State: sdd.TodoOpen, Tasks: in.Tasks}, nil
}

func (s *todoSvc) WithdrawTodo(_ context.Context, _ sdd.Principal, _ int64, reason string) (sdd.Todo, error) {
	s.reason = reason
	return sdd.Todo{ID: 1, State: sdd.TodoWithdrawn}, nil
}

func (s *todoSvc) ReopenTodo(context.Context, sdd.Principal, int64, string) (sdd.Todo, error) {
	return sdd.Todo{}, sdd.ErrTodoAgent
}

func TestTodoToolsBindArgumentsAndSayWhyAnAgentIsRefused(t *testing.T) {
	svc := &todoSvc{}
	cs := connect(t, svc)
	res := call(t, cs, "todo_add", map[string]any{"target": "s", "title": "a", "body": "b", "tasks": []string{"T-2"}})
	if res.IsError || svc.added.Body != "b" || len(svc.added.Tasks) != 1 || svc.added.Tasks[0] != (sdd.Ref{Type: sdd.NodeTask, ID: 2}) {
		t.Errorf("todo_add: %+v, service got %+v", res, svc.added)
	}
	if res := call(t, cs, "todo_withdraw", map[string]any{"todo": "T-1", "reason": "gone"}); res.IsError || svc.reason != "gone" {
		t.Errorf("todo_withdraw: %+v, reason %q", res, svc.reason)
	}
	res = call(t, cs, "todo_reopen", map[string]any{"todo": "T-1", "reason": "failed"})
	if text := res.Content[0].(*mcp.TextContent).Text; !res.IsError || text != sdd.ErrTodoAgent.Error() {
		t.Errorf("todo_reopen: error %v %q", res.IsError, text)
	}
}
