package web

import (
	"net/http"
	"slices"
	"strings"

	"github.com/szymonrychu/any-sdd/internal/sdd"
)

// registerBoard adds the board, the home page.
func registerBoard(page pageRegistrar) {
	page("GET /{$}", (*handler).boardPage)
}

// boardCard is one spec on the board.
type boardCard struct {
	Spec     sdd.Spec
	Blocked  bool
	Progress sdd.Progress
	Actions  []action
	// Moves lists the statuses a card can be dropped on, space separated.
	Moves string
}

// boardColumn holds the specs of one status.
type boardColumn struct {
	Status sdd.SpecStatus
	Specs  []boardCard
}

// boardData lists every spec once, newest ID first, grouped by status.
func (h *handler) boardData(p sdd.Principal, r *http.Request) (map[string]any, error) {
	specs, err := h.o.Service.ListSpecs(r.Context(), p, sdd.SpecFilter{})
	if err != nil {
		return nil, err
	}
	sortSpecs(specs, "id", true)
	cols := make([]boardColumn, len(specStatuses))
	for i, st := range specStatuses {
		cols[i].Status = st
	}
	for _, s := range specs {
		i := slices.Index(specStatuses, s.Status)
		if i < 0 {
			continue
		}
		c := boardCard{Spec: s, Blocked: specBlocked(s), Actions: lifecycleActions(s.Status)}
		moves := make([]string, 0, len(c.Actions)+1)
		for _, a := range c.Actions {
			moves = append(moves, string(a.Status))
		}
		if s.Status == sdd.SpecReview {
			moves = append(moves, string(sdd.SpecApproved)) // opens the approvals page, never moves directly
		}
		c.Moves = strings.Join(moves, " ")
		if s.Progress != nil {
			c.Progress = *s.Progress
		}
		cols[i].Specs = append(cols[i].Specs, c)
	}
	return map[string]any{"Title": "Board", "Subject": p.Subject, "Columns": cols}, nil
}

func (h *handler) boardPage(p sdd.Principal, w http.ResponseWriter, r *http.Request) error {
	d, err := h.boardData(p, r)
	if err != nil {
		return err
	}
	h.render(w, r, http.StatusOK, "board.html", d)
	return nil
}
