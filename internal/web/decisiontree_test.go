package web_test

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/szymonrychu/any-sdd/internal/sdd"
)

// treeService is a spec with decision 1 (roots), follow-ups 2 (under option 1,
// open once 1 is "own") and 3 (under option 2, locked) and 4 under 2.
type treeService struct{ *decisionService }

func newTreeService(status sdd.SpecStatus) *treeService {
	f := newDecisionService()
	f.status = status
	f.decisions = []sdd.Decision{
		{ID: 1, Spec: "alpha", Question: "Which image?", Options: []string{"own", "existing"}, OptionIDs: []int{1, 2}, Chosen: -1, State: "open"},
		{ID: 3, Spec: "alpha", Question: "Which registry?", Options: []string{"ghcr", "hub"}, OptionIDs: []int{1, 2}, Parent: 1, ParentOption: 2, Chosen: 1, Locked: true, State: "locked", DecidedBy: "owner"},
		{ID: 2, Spec: "alpha", Question: "Which base?", Options: []string{"alpine", "debian"}, OptionIDs: []int{1, 2}, Parent: 1, ParentOption: 1, Chosen: -1, Locked: true, State: "locked"},
		{ID: 4, Spec: "alpha", Question: "Which alpine?", Options: []string{"3.20", "3.21"}, OptionIDs: []int{1, 2}, Parent: 2, ParentOption: 1, Chosen: -1, Locked: true, State: "locked"},
		{ID: 5, Spec: "alpha", Question: "Second root?", Options: []string{"x", "y"}, OptionIDs: []int{1, 2}, Chosen: 0, State: "decided", DecidedBy: "owner"},
	}
	return &treeService{f}
}

// Decide answers decision 1 with option 1 and unlocks its follow-up 2.
func (f *treeService) Decide(ctx context.Context, p sdd.Principal, id int64, in sdd.DecideInput) (sdd.Decision, error) {
	d, err := f.decisionService.Decide(ctx, p, id, in)
	if id == 1 && in.Chosen != nil {
		f.decisions[0].Chosen, f.decisions[0].State = 0, "decided"
		f.decisions[2].Locked, f.decisions[2].State = false, "open"
	}
	return d, err
}

func TestReviewPageRendersTheTreeWithRolesAndFollowUpsUnderTheirOption(t *testing.T) {
	_, body := get(t, start(t, newTreeService(sdd.SpecReview), local())+"/specs/alpha/approvals")
	wantAll(t, body, `role="tree"`, `role="treeitem" aria-level="1" aria-expanded="true"`, `role="treeitem" aria-level="2" aria-expanded="true"`,
		`role="treeitem" aria-level="3"`, `role="group"`, `/static/tree.js?v=`, "Follow-up of decision 1 (existing)", "Follow-up of decision 1 (own)", "Step through")
	pos := func(s string) int { return strings.Index(body, s) }
	// root 1, then its follow-ups by option order (2 under own, 3 under existing), 4 under 2, then root 5
	order := []string{`id="decision-1"`, `id="decision-2"`, `id="decision-4"`, `id="decision-3"`, `id="decision-5"`}
	for i := 1; i < len(order); i++ {
		if pos(order[i-1]) < 0 || pos(order[i-1]) > pos(order[i]) {
			t.Errorf("%s does not come before %s", order[i-1], order[i])
		}
	}
}

func TestLockedFollowUpShowsLabelDormantAnswerAndNoForm(t *testing.T) {
	_, body := get(t, start(t, newTreeService(sdd.SpecReview), local())+"/specs/alpha/approvals")
	wantAll(t, body, "<b>Locked.</b> Unlocks when decision 1 is answered: existing.", "Answer kept from earlier, not in effect: hub.", "Which registry?")
	if strings.Contains(body, `decisions/3"`) {
		t.Errorf("a locked decision has a form:\n%s", body)
	}
}

func TestChangeAnswerOnlyWhileDraftOrReview(t *testing.T) {
	for status, want := range map[sdd.SpecStatus]bool{sdd.SpecDraft: true, sdd.SpecReview: true, sdd.SpecApproved: false, sdd.SpecInProgress: false, sdd.SpecDone: false} {
		_, body := get(t, start(t, newTreeService(status), local())+"/specs/alpha/approvals")
		if got := strings.Contains(body, "Change answer"); got != want {
			t.Errorf("status %s: Change answer shown = %v, want %v", status, got, want)
		}
	}
}

func TestAnOpenDecisionKeepsItsFormInEveryStatus(t *testing.T) {
	for _, status := range []sdd.SpecStatus{sdd.SpecDraft, sdd.SpecReview, sdd.SpecApproved, sdd.SpecInProgress, sdd.SpecDone} {
		_, body := get(t, start(t, newTreeService(status), local())+"/specs/alpha/approvals")
		if !strings.Contains(body, `action="/specs/alpha/decisions/1"`) {
			t.Errorf("status %s: the open decision has no form", status)
		}
	}
}

// stepAfterRoot is the step page once root 1 has its first option chosen:
// follow-up 2 is the first open decision, 3 and 4 stay locked.
func stepAfterRoot(t *testing.T) string {
	t.Helper()
	f := newTreeService(sdd.SpecReview)
	f.decisions[0].Chosen, f.decisions[0].State = 0, "decided"
	f.decisions[2].Locked, f.decisions[2].State = false, "open"
	_, body := get(t, start(t, f, local())+"/specs/alpha/decisions/step")
	return body
}

func TestStepShowsTheFirstOpenDecision(t *testing.T) {
	wantAll(t, stepAfterRoot(t), "Decision 2", "Which base?", `action="/specs/alpha/decisions/2"`)
}

func TestStepShowsTheParentAnswersAsABreadcrumb(t *testing.T) {
	wantAll(t, stepAfterRoot(t), `class="stepcrumbs"`, "Which image?", "<b>own</b>")
}

func TestStepLinksTheWholeTree(t *testing.T) {
	wantAll(t, stepAfterRoot(t), `href="/specs/alpha/approvals#decision-2"`, "Whole tree")
}

func TestStepAnswerComesBackToTheStepPage(t *testing.T) {
	wantAll(t, stepAfterRoot(t), ">Back<", `value="/specs/alpha/decisions/step?after=2"`)
}

func TestStepListsTheLockedQuestionsOpenly(t *testing.T) {
	body := stepAfterRoot(t)
	wantAll(t, body, `<section class="lockedlist"`, "2 locked questions",
		`<a href="/specs/alpha/approvals#decision-3">Decision 3</a>`, `<a href="/specs/alpha/approvals#decision-4">Decision 4</a>`)
}

func TestStepOfARootHasNoBreadcrumb(t *testing.T) {
	_, body := get(t, start(t, newTreeService(sdd.SpecReview), local())+"/specs/alpha/decisions/step")
	if strings.Contains(body, "stepcrumbs") {
		t.Errorf("a root has a breadcrumb:\n%s", body)
	}
}

func TestStepAfterAnsweringMovesToTheUnlockedFollowUp(t *testing.T) {
	f := newTreeService(sdd.SpecReview)
	base := start(t, f, local())
	_, body := get(t, base+"/specs/alpha/decisions/step")
	wantAll(t, body, "Decision 1", "Which image?", `value="/specs/alpha/decisions/step?after=1"`)
	resp, _ := post(t, base+"/specs/alpha/decisions/1", url.Values{"chosen": {"0"}, "back": {"/specs/alpha/decisions/step?after=1"}}, "tok")
	loc := resp.Header.Get("Location")
	if resp.StatusCode != http.StatusSeeOther || !strings.HasPrefix(loc, "/specs/alpha/decisions/step?after=1") {
		t.Fatalf("answer = %d %q", resp.StatusCode, loc)
	}
	_, body = get(t, base+loc)
	wantAll(t, body, "Decision 2", "Which base?", "Follow-up of decision 1 (own)")
}

func TestStepWithNothingOpenSaysSo(t *testing.T) {
	f := newTreeService(sdd.SpecReview)
	f.decisions = f.decisions[4:]
	_, body := get(t, start(t, f, local())+"/specs/alpha/decisions/step")
	wantAll(t, body, "No open decisions", "Whole tree")
}

func TestStepUnknownDecisionIsNotFound(t *testing.T) {
	base := start(t, newTreeService(sdd.SpecReview), local())
	if resp, _ := get(t, base+"/specs/alpha/decisions/step?d=99"); resp.StatusCode != http.StatusNotFound {
		t.Errorf("unknown decision: status %d", resp.StatusCode)
	}
}

func TestFollowUpOfARetiredParentSaysItStaysLocked(t *testing.T) {
	f := newTreeService(sdd.SpecReview)
	f.decisions[0].Withdrawn, f.decisions[0].State = true, "retired"
	_, body := get(t, start(t, f, local())+"/specs/alpha/approvals")
	wantAll(t, body, "Stays locked: decision 1 was replaced or withdrawn")
	if strings.Contains(body, "Unlocks when decision 1 is answered") {
		t.Errorf("a follow-up of a withdrawn parent promises to unlock:\n%s", body)
	}
}

func TestADeepLockedFollowUpNamesTheDecisionThatCanBeAnsweredNow(t *testing.T) {
	_, body := get(t, start(t, newTreeService(sdd.SpecReview), local())+"/specs/alpha/approvals")
	// 4 hangs under 2, which is itself locked until 1 is answered with "own"
	wantAll(t, body, `id="dl-4"><b>Locked.</b> Unlocks when decision 1 is answered: own.`)
}

func TestATreeItemIsDescribedByItsStateAndLock(t *testing.T) {
	_, body := get(t, start(t, newTreeService(sdd.SpecReview), local())+"/specs/alpha/approvals")
	wantAll(t, body, `aria-describedby="ds-1"`, `aria-describedby="ds-2 dl-2"`, `id="ds-2"`, `id="dl-2"`)
}
