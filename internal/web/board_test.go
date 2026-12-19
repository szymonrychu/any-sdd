package web_test

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/szymonrychu/any-sdd/internal/sdd"
)

// boardService lists specs (one per status, the in_progress one blocked, when
// none is set) and records the patch of a status move.
type boardService struct {
	sdd.Service
	specs     []sdd.Spec
	patch     sdd.SpecPatch
	updateErr error
}

func (f *boardService) UpdateSpec(_ context.Context, _ sdd.Principal, name string, p sdd.SpecPatch) (sdd.Spec, error) {
	f.patch = p
	return sdd.Spec{Name: name}, f.updateErr
}

func (f *boardService) ListSpecs(context.Context, sdd.Principal, sdd.SpecFilter) ([]sdd.Spec, error) {
	if f.specs != nil {
		return f.specs, nil
	}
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
	resp, body := get(t, start(t, &boardService{}, local())+"/")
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

func TestBoardCardMoves(t *testing.T) {
	for _, c := range []struct {
		status sdd.SpecStatus
		moves  []string
		drag   string
		review bool
	}{
		{sdd.SpecDraft, []string{"review", "archived"}, "review archived", false},
		{sdd.SpecReview, []string{"draft", "archived"}, "draft archived approved", true},
		{sdd.SpecDone, []string{"in_progress", "archived"}, "in_progress archived", false},
	} {
		t.Run(string(c.status), func(t *testing.T) {
			f := &boardService{specs: []sdd.Spec{{ID: 1, Name: "alpha", Title: "A", Status: c.status}}}
			_, body := get(t, start(t, f, local())+"/")
			wantAll(t, body, `action="/specs/alpha/status"`, `name="back" value="/"`, `name="csrf"`, `<a href="/" class="on" aria-current="page">Board</a>`,
				`draggable="true"`, `data-moves="`+c.drag+`"`, `data-status="`+string(c.status)+`"`, `<script src="/static/board.js" defer>`)
			if n := strings.Count(body, `name="status"`); n != len(c.moves) {
				t.Errorf("%d move buttons, want %d", n, len(c.moves))
			}
			for _, m := range c.moves {
				wantAll(t, body, `name="status" value="`+m+`"`)
			}
			if got := strings.Contains(body, `href="/specs/alpha/approvals"`); got != c.review {
				t.Errorf("approvals link = %v, want %v", got, c.review)
			}
			if got := strings.Contains(body, `data-approvals="/specs/alpha/approvals"`); got != c.review {
				t.Errorf("data-approvals = %v, want %v", got, c.review)
			}
		})
	}
}

func TestBoardMoveReturnsToBoard(t *testing.T) {
	f := &boardService{specs: []sdd.Spec{{ID: 1, Name: "alpha", Title: "A", Status: sdd.SpecDraft}}}
	base := start(t, f, local())
	form := func() url.Values { return url.Values{"status": {"review"}, "back": {"/"}} }
	resp, _ := post(t, base+"/specs/alpha/status", form(), "tok")
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/" || f.patch.Status == nil || *f.patch.Status != sdd.SpecReview {
		t.Errorf("move = %d %q patch %+v", resp.StatusCode, resp.Header.Get("Location"), f.patch)
	}
	f.updateErr = fmt.Errorf("%w: 2 tasks are still open", sdd.ErrConflict)
	resp, body := post(t, base+"/specs/alpha/status", form(), "tok")
	if resp.StatusCode != http.StatusConflict {
		t.Errorf("refused move = %d, want 409", resp.StatusCode)
	}
	wantAll(t, body, `class="err"`, "2 tasks are still open", `id="col-draft"`)
}
