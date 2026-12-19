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
	moveErr   error
	moved     []string
}

func (f *boardService) MoveSpec(_ context.Context, _ sdd.Principal, name, rel string, before bool) (sdd.Spec, error) {
	pos := "after"
	if before {
		pos = "before"
	}
	f.moved = append(f.moved, name+" "+pos+" "+rel)
	return sdd.Spec{Name: name}, f.moveErr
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
		drag   string
		review bool
	}{
		{sdd.SpecDraft, "review archived", false},
		{sdd.SpecReview, "draft archived approved", true},
		{sdd.SpecDone, "in_progress archived", false},
	} {
		t.Run(string(c.status), func(t *testing.T) {
			f := &boardService{specs: []sdd.Spec{{ID: 1, Name: "alpha", Title: "A", Status: c.status}}}
			_, body := get(t, start(t, f, local())+"/")
			wantAll(t, body, `action="/specs/alpha/status"`, `name="back" value="/"`, `name="csrf"`, `<a href="/" class="on" aria-current="page">Board</a>`,
				`draggable="true"`, `data-moves="`+c.drag+`"`, `data-status="`+string(c.status)+`"`, `<script src="/static/board.js?v=`)
			if strings.Contains(body, "<button") {
				t.Errorf("card has a move button:\n%s", body)
			}
			if n := strings.Count(body, `<input type="hidden" name="status" value="">`); n != 1 {
				t.Errorf("%d hidden status inputs, want 1", n)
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

func TestBoardLanesFollowPriorityAndCardsNameTheirSpec(t *testing.T) {
	f := &boardService{specs: []sdd.Spec{
		{ID: 1, Name: "low", Title: "T", Status: sdd.SpecDraft, Priority: 3},
		{ID: 2, Name: "top", Title: "T", Status: sdd.SpecDraft, Priority: 1},
		{ID: 3, Name: "mid", Title: "T", Status: sdd.SpecDraft, Priority: 2},
		{ID: 4, Name: "moved", Title: "T", Status: sdd.SpecReview, Priority: 2},
		{ID: 5, Name: "other", Title: "T", Status: sdd.SpecReview, Priority: 4},
		{ID: 6, Name: "first", Title: "T", Status: sdd.SpecReview, Priority: 1},
	}}
	_, body := get(t, start(t, f, local())+"/")
	last := -1
	for _, n := range []string{"top", "mid", "low", "first", "moved", "other"} {
		i := strings.Index(body, `data-spec="`+n+`"`)
		if i < 0 || i < last {
			t.Fatalf("card %s is missing or out of priority order (at %d after %d):\n%s", n, i, last, body)
		}
		last = i
	}
}

func TestBoardMovePostsRelativeMove(t *testing.T) {
	f := &boardService{}
	base := start(t, f, local())
	for _, pos := range []string{"before", "after"} {
		resp, _ := post(t, base+"/specs/alpha/move", url.Values{"relative": {"beta"}, "position": {pos}, "back": {"/"}}, "tok")
		if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/" {
			t.Errorf("move %s = %d %q", pos, resp.StatusCode, resp.Header.Get("Location"))
		}
	}
	if got := strings.Join(f.moved, ","); got != "alpha before beta,alpha after beta" {
		t.Errorf("moves = %s", got)
	}
	resp, _ := post(t, base+"/specs/alpha/move", url.Values{"relative": {"beta"}, "position": {"sideways"}, "back": {"/"}}, "tok")
	if resp.StatusCode != http.StatusBadRequest || len(f.moved) != 2 {
		t.Errorf("bad position = %d with %d moves", resp.StatusCode, len(f.moved))
	}
	f.moveErr = fmt.Errorf("%w: needs the write role", sdd.ErrForbidden)
	resp, body := post(t, base+"/specs/alpha/move", url.Values{"relative": {"beta"}, "position": {"before"}, "back": {"/"}}, "tok")
	if resp.StatusCode != http.StatusForbidden {
		t.Errorf("read-only move = %d, want 403", resp.StatusCode)
	}
	wantAll(t, body, `class="err"`, `id="col-draft"`)
}

func TestBoardCardsHaveStepButtons(t *testing.T) {
	f := &boardService{specs: []sdd.Spec{
		{ID: 1, Name: "a", Title: "T", Status: sdd.SpecDraft, Priority: 1},
		{ID: 2, Name: "b", Title: "T", Status: sdd.SpecDraft, Priority: 2},
		{ID: 3, Name: "c", Title: "T", Status: sdd.SpecDraft, Priority: 3},
		{ID: 4, Name: "solo", Title: "T", Status: sdd.SpecReview, Priority: 4},
	}}
	_, body := get(t, start(t, f, local())+"/")
	card := func(n string) string {
		i := strings.Index(body, `data-spec="`+n+`"`)
		return body[i : i+strings.Index(body[i:], "</article>")]
	}
	step := func(rel, pos string) string {
		return `<input type="hidden" name="relative" value="` + rel + `"><input type="hidden" name="position" value="` + pos + `">`
	}
	if c := card("a"); strings.Contains(c, `name="position" value="before"`) || !strings.Contains(c, step("b", "after")) {
		t.Errorf("first card needs only a down step:\n%s", c)
	}
	if c := card("b"); !strings.Contains(c, step("a", "before")) || !strings.Contains(c, step("c", "after")) {
		t.Errorf("middle card needs both steps:\n%s", c)
	}
	if c := card("c"); strings.Contains(c, `name="position" value="after"`) || !strings.Contains(c, step("b", "before")) {
		t.Errorf("last card needs only an up step:\n%s", c)
	}
	if c := card("solo"); strings.Contains(c, `class="bstep"`) {
		t.Errorf("lone card has step buttons:\n%s", c)
	}
}
