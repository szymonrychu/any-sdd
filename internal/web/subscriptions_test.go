package web_test

import (
	"context"
	"net/url"
	"testing"
	"time"

	"github.com/szymonrychu/any-sdd/internal/sdd"
)

// The spec page lists subscriptions; these fakes have none.

func (*fakeService) ListSubscriptions(context.Context, sdd.Principal, string) ([]sdd.Subscription, error) {
	return nil, nil
}

func (*editService) ListSubscriptions(context.Context, sdd.Principal, string) ([]sdd.Subscription, error) {
	return nil, nil
}

func (*specDocsService) ListSubscriptions(context.Context, sdd.Principal, string) ([]sdd.Subscription, error) {
	return nil, nil
}

func (*decisionService) ListSubscriptions(context.Context, sdd.Principal, string) ([]sdd.Subscription, error) {
	return nil, nil
}

type subscriptionService struct {
	*decisionService
	subs  []sdd.Subscription
	ended []int64
}

func (f *subscriptionService) ListSubscriptions(context.Context, sdd.Principal, string) ([]sdd.Subscription, error) {
	return f.subs, nil
}

func (f *subscriptionService) EndSubscription(_ context.Context, _ sdd.Principal, id int64) (sdd.Subscription, error) {
	f.ended = append(f.ended, id)
	return sdd.Subscription{ID: id, State: sdd.SubEnded}, nil
}

func TestTheSpecPageShowsSubscriptionsAndEndsOne(t *testing.T) {
	at := time.Date(2026, 12, 20, 9, 30, 0, 0, time.UTC)
	f := &subscriptionService{decisionService: newDecisionService(), subs: []sdd.Subscription{
		{ID: 5, Spec: "alpha", Agent: "kagent/x", Session: "sess-1", Level: 2, State: sdd.SubFailed, LastError: "any-agents answered 400 <b>", LastDeliveredAt: &at},
		{ID: 6, Spec: "alpha", Agent: "kagent/y", Level: 1, State: sdd.SubEnded},
	}}
	base := start(t, f, local())
	_, body := get(t, base+"/specs/alpha")
	wantAll(t, body, "kagent/x", "sess-1", "failed", "any-agents answered 400 &lt;b&gt;", "2026-12-20 09:30", `action="/specs/alpha/subscriptions/5/end"`, "kagent/y", "ended")
	resp, _ := post(t, base+"/specs/alpha/subscriptions/5/end", url.Values{"back": {"/specs/alpha"}}, "tok")
	if resp.StatusCode != 303 || resp.Header.Get("Location") != "/specs/alpha" || len(f.ended) != 1 || f.ended[0] != 5 {
		t.Fatalf("end = %d %q, ended %v", resp.StatusCode, resp.Header.Get("Location"), f.ended)
	}
	if resp, _ := post(t, base+"/specs/alpha/subscriptions/5/end", url.Values{}, ""); resp.StatusCode != 403 || len(f.ended) != 1 {
		t.Fatalf("without the CSRF token: %d, ended %v", resp.StatusCode, f.ended)
	}
}
