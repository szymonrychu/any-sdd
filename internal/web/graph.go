package web

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/szymonrychu/any-sdd/internal/sdd"
)

// registerGraph adds the deliverable graph and the history timeline.
func registerGraph(page pageRegistrar) {
	page("GET /specs/{spec}/graph", (*handler).graphPage)
	page("GET /specs/{spec}/graph/data", (*handler).graphData)
	page("GET /history", (*handler).historyPage)
}

func (h *handler) graphPage(p sdd.Principal, w http.ResponseWriter, r *http.Request) error {
	spec := r.PathValue("spec")
	g, err := h.o.Service.Graph(r.Context(), p, spec)
	if err != nil {
		return err
	}
	h.render(w, r, http.StatusOK, "graph.html", map[string]any{
		"Title": spec + " graph", "Subject": p.Subject, "Spec": spec, "Graph": g,
	})
	return nil
}

type graphNode struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Class string `json:"class"` // the status; "blocked" is added when blocked
	URL   string `json:"url,omitempty"`
}

type graphEdge struct {
	ID     string `json:"id"`
	Source string `json:"source"`
	Target string `json:"target"`
	Label  string `json:"label"`
}

// graphData is the JSON cytoscape draws: one node per graph node (a task links
// to its page), one edge per relation.
func (h *handler) graphData(p sdd.Principal, w http.ResponseWriter, r *http.Request) error {
	g, err := h.o.Service.Graph(r.Context(), p, r.PathValue("spec"))
	if err != nil {
		return err
	}
	out := struct {
		Nodes []graphNode `json:"nodes"`
		Edges []graphEdge `json:"edges"`
	}{Nodes: []graphNode{}, Edges: []graphEdge{}}
	for _, n := range g.Nodes {
		gn := graphNode{ID: n.Ref.String(), Label: n.Ref.String() + " " + n.Title, Class: n.Status}
		if n.Blocked {
			gn.Class += " blocked"
		}
		if n.Ref.Type == sdd.NodeTask {
			gn.URL = "/tasks/" + strconv.FormatInt(n.Ref.ID, 10)
		}
		out.Nodes = append(out.Nodes, gn)
	}
	for _, e := range g.Edges {
		out.Edges = append(out.Edges, graphEdge{
			ID: e.From.String() + ">" + string(e.Relation) + ">" + e.To.String(), Source: e.From.String(), Target: e.To.String(), Label: string(e.Relation),
		})
	}
	w.Header().Set("Content-Type", "application/json")
	return json.NewEncoder(w).Encode(out)
}

func (h *handler) historyPage(p sdd.Principal, w http.ResponseWriter, r *http.Request) error {
	q := r.URL.Query()
	f := sdd.HistoryFilter{Spec: q.Get("spec"), Limit: 50}
	if v := q.Get("task"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n < 0 {
			return sdd.ErrInvalid
		}
		f.Task = sdd.TaskID(n)
	}
	if v := q.Get("after"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n < 0 {
			return sdd.ErrInvalid
		}
		f.After = n
	}
	evs, err := h.o.Service.History(r.Context(), p, f)
	if err != nil {
		return err
	}
	var next int64 // the "newer" link continues after the last event shown
	if len(evs) == f.Limit {
		next = evs[len(evs)-1].Seq
	}
	h.render(w, r, http.StatusOK, "history.html", map[string]any{
		"Title": "History", "Subject": p.Subject, "Events": evs, "Filter": f, "Next": next,
	})
	return nil
}
