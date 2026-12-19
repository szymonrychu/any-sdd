package web

import (
	"net/http"
	"slices"

	"github.com/szymonrychu/any-sdd/internal/api"
	"github.com/szymonrychu/any-sdd/internal/sdd"
)

type views struct {
	h *handler
}

func Views(svc sdd.Service, json func(int, api.Call) http.HandlerFunc) http.Handler {
	v := &views{h: &handler{o: Options{Service: svc}}}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /views/board", json(http.StatusOK, v.board))
	mux.HandleFunc("GET /views/task/{id}", json(http.StatusOK, v.task))
	mux.HandleFunc("GET /views/spec/{name}", json(http.StatusOK, v.spec))
	mux.HandleFunc("GET /views/graph-style", json(http.StatusOK, v.graphStyle))
	return mux
}

func (v *views) board(p sdd.Principal, r *http.Request) (any, error) {
	cols, err := v.h.boardColumns(r.Context(), p, r.URL.Query().Get("label"))
	if err != nil {
		return nil, err
	}
	return struct {
		Columns []boardColumn `json:"columns"`
	}{cols}, nil
}

type taskView struct {
	taskPageData
	Comments []sdd.Comment `json:"comments"`
}

func (v *views) task(p sdd.Principal, r *http.Request) (any, error) {
	d, err := v.h.buildTaskPage(r.Context(), p, r.PathValue("id"))
	if err != nil {
		return nil, err
	}
	cs, err := v.h.o.Service.ListComments(r.Context(), p, d.Task.Ref().String())
	if err != nil {
		return nil, err
	}
	if cs == nil {
		cs = []sdd.Comment{}
	}
	return taskView{taskPageData: d, Comments: cs}, nil
}

type docGroup struct {
	Kind     sdd.DocKind   `json:"kind"`
	Topic    string        `json:"topic"`
	Versions []sdd.DocMeta `json:"versions"`
}

type specView struct {
	specPage
	Documents []docGroup `json:"documents"`
	Graph     graphOut   `json:"graph"`
	Nodes     []nodeRow  `json:"nodes"`
}

func (v *views) documents(r *http.Request, p sdd.Principal, name string, rows []docRow) ([]docGroup, error) {
	out := []docGroup{}
	metas := map[sdd.DocKind][]sdd.DocMeta{}
	for _, d := range rows {
		if d.Meta == nil {
			continue
		}
		all, ok := metas[d.Kind]
		if !ok {
			var err error
			if all, err = v.h.o.Service.ListDocs(r.Context(), p, name, d.Kind); err != nil {
				return nil, err
			}
			metas[d.Kind] = all
		}
		g := docGroup{Kind: d.Kind, Topic: d.Topic, Versions: []sdd.DocMeta{}}
		for _, m := range all {
			if m.Topic == d.Topic {
				g.Versions = append(g.Versions, m)
			}
		}
		slices.SortFunc(g.Versions, func(a, b sdd.DocMeta) int { return b.Version - a.Version })
		out = append(out, g)
	}
	return out, nil
}

func (v *views) spec(p sdd.Principal, r *http.Request) (any, error) {
	name := r.PathValue("name")
	page, err := v.h.buildSpecPage(r.Context(), p, name)
	if err != nil {
		return nil, err
	}
	g, err := v.h.o.Service.Graph(r.Context(), p, name)
	if err != nil {
		return nil, err
	}
	docs, err := v.documents(r, p, name, page.Docs)
	if err != nil {
		return nil, err
	}
	return specView{specPage: page, Documents: docs, Graph: buildGraph(g), Nodes: nodeRows(g)}, nil
}

type styleRule struct {
	Selector string         `json:"selector"`
	Style    map[string]any `json:"style"`
}

type graphStyle struct {
	Layout    map[string]any    `json:"layout"`
	Slots     map[string]slot   `json:"slots"`
	Progress  map[string]string `json:"progress"`
	Selectors []styleRule       `json:"selectors"`
}

type slot struct {
	Fill   string `json:"fill"`
	Border string `json:"border"`
}

func (v *views) graphStyle(sdd.Principal, *http.Request) (any, error) {
	return graphStyleDoc, nil
}

var graphStyleDoc = graphStyle{
	Layout: map[string]any{"name": "dagre", "rankDir": "LR", "nodeSep": 12, "rankSep": 56, "edgeSep": 8},
	Slots: map[string]slot{
		"draft":       {Fill: "surface-container-high", Border: "outline"},
		"todo":        {Fill: "surface-container-high", Border: "outline"},
		"in_progress": {Fill: "tertiary-container", Border: "tertiary"},
		"review":      {Fill: "secondary-container", Border: "secondary"},
		"approved":    {Fill: "primary-container", Border: "primary"},
		"done":        {Fill: "primary-container", Border: "primary"},
		"dropped":     {Fill: "surface-container-high", Border: "outline-variant"},
		"archived":    {Fill: "surface-container-high", Border: "outline-variant"},
		"blocker":     {Fill: "error-container", Border: "error"},
	},
	Progress: map[string]string{"direction": "to-right", "done": "primary-container"},
	Selectors: []styleRule{
		{"node", map[string]any{
			"shape": "round-rectangle", "corner-radius": 6, "width": 232, "height": 30, "border-width": 1.5,
			"color": "on-surface", "font-size": 11, "text-wrap": "wrap", "text-valign": "center", "text-halign": "center",
			"text-justification": "left", "line-height": 1.27,
		}},
		{"node.spec", map[string]any{"width": 264, "font-size": 12, "font-weight": 600, "border-width": 2}},
		{"node.blocked", map[string]any{"border-color": "error", "border-style": "dashed", "border-width": 2, "background-color": "error-container"}},
		{"node.external", map[string]any{"border-style": "dotted", "opacity": 0.85}},
		{"node.dropped, node.archived", map[string]any{"opacity": 0.55}},
		{"edge", map[string]any{"width": 1.25, "line-color": "outline-variant", "curve-style": "taxi", "taxi-direction": "rightward", "taxi-turn": 18, "taxi-radius": 6}},
		{"edge.dep", map[string]any{"curve-style": "bezier", "line-style": "dashed", "line-dash-pattern": []int{5, 3}, "width": 1.5, "target-arrow-shape": "triangle", "target-arrow-color": "outline-variant", "arrow-scale": 0.8}},
		{"edge.dep.open", map[string]any{"line-color": "error", "target-arrow-color": "error"}},
		{"edge.tree.hl", map[string]any{"line-color": "primary"}},
		{"node.match", map[string]any{"border-color": "tertiary", "border-width": 3}},
		{"node:selected", map[string]any{"border-color": "primary", "border-width": 3, "border-style": "solid"}},
		{".faded", map[string]any{"opacity": 0.15}},
	},
}
