package web

import (
	"cmp"
	"context"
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
	Spec     sdd.Spec     `json:"spec"`
	Blocked  bool         `json:"blocked"`
	Progress sdd.Progress `json:"progress"`
	Actions  []action     `json:"actions"`
	// Moves lists the statuses a card can be dropped on, space separated.
	Moves string `json:"moves"`
	// Prev and Next name the neighbours in the lane, for the move buttons.
	Prev string `json:"-"`
	Next string `json:"-"`
}

// boardColumn holds the specs of one status.
type boardColumn struct {
	Status sdd.SpecStatus `json:"status"`
	Specs  []boardCard    `json:"specs"`
}

func (h *handler) boardColumns(ctx context.Context, p sdd.Principal, label string) ([]boardColumn, error) {
	specs, err := h.o.Service.ListSpecs(ctx, p, sdd.SpecFilter{Label: label})
	if err != nil {
		return nil, err
	}
	slices.SortStableFunc(specs, func(a, b sdd.Spec) int { return cmp.Compare(a.Priority, b.Priority) })
	cols := make([]boardColumn, len(specStatuses))
	for i, st := range specStatuses {
		cols[i].Status = st
		cols[i].Specs = []boardCard{}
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
	for _, col := range cols {
		for i := range col.Specs {
			if i > 0 {
				col.Specs[i].Prev = col.Specs[i-1].Spec.Name
			}
			if i+1 < len(col.Specs) {
				col.Specs[i].Next = col.Specs[i+1].Spec.Name
			}
		}
	}
	return cols, nil
}

func (h *handler) boardData(p sdd.Principal, r *http.Request) (map[string]any, error) {
	cols, err := h.boardColumns(r.Context(), p, "")
	if err != nil {
		return nil, err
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
