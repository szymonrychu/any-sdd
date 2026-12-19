package web_test

import (
	"context"
	"strings"
	"testing"

	"github.com/szymonrychu/any-sdd/internal/sdd"
)

// boardService lists one spec per status; the in_progress one is blocked.
type boardService struct {
	sdd.Service
}

func (boardService) ListSpecs(context.Context, sdd.Principal, sdd.SpecFilter) ([]sdd.Spec, error) {
	return []sdd.Spec{
		{ID: 1, Name: "s-draft", Title: "T1", Status: sdd.SpecDraft},
		{ID: 2, Name: "s-review", Title: "T2", Status: sdd.SpecReview},
		{ID: 3, Name: "s-approved", Title: "T3", Status: sdd.SpecApproved},
		{ID: 4, Name: "s-running", Title: "T4", Status: sdd.SpecInProgress, Blocked: true, Progress: &sdd.Progress{Done: 1, Total: 4, Percent: 25}},
		{ID: 5, Name: "s-done", Title: "T5", Status: sdd.SpecDone},
		{ID: 6, Name: "s-archived", Title: "T6", Status: sdd.SpecArchived},
	}, nil
}

func TestBoardGroupsSpecsByStatus(t *testing.T) {
	resp, body := get(t, start(t, boardService{}, local())+"/")
	if resp.StatusCode != 200 {
		t.Fatalf("status %d", resp.StatusCode)
	}
	statuses := []string{"draft", "review", "approved", "in_progress", "done", "archived"}
	at := func(s string) int {
		i := strings.Index(body, s)
		if i < 0 {
			t.Fatalf("page lacks %q:\n%s", s, body)
		}
		return i
	}
	for i, st := range statuses {
		head, card := at(`id="col-`+st+`"`), at("S-"+string(rune('1'+i)))
		next := len(body)
		if i+1 < len(statuses) {
			next = at(`id="col-` + statuses[i+1] + `"`)
		}
		if card < head || card > next {
			t.Errorf("S-%d is outside column %s", i+1, st)
		}
	}
	if d := strings.LastIndex(body[:at(`id="col-archived"`)], "<details"); d < 0 || strings.Contains(body[d:at(`id="col-archived"`)], "open") {
		t.Errorf("archived column is not a collapsed details:\n%s", body)
	}
	wantAll(t, body, `<span class="badge blocked">blocked</span>`, `<progress max="100" value="25">`)
}
