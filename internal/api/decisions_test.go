package api_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/szymonrychu/any-sdd/internal/api"
	"github.com/szymonrychu/any-sdd/internal/sdd"
)

// decisionSvc records the input of AddDecision.
type decisionSvc struct {
	sdd.Service
	got sdd.DecisionInput
}

func (d *decisionSvc) AddDecision(_ context.Context, _ sdd.Principal, _ string, in sdd.DecisionInput) (sdd.Decision, error) {
	d.got = in
	return sdd.Decision{ID: 1}, nil
}

func TestDecisionAddPassesCard(t *testing.T) {
	svc := &decisionSvc{}
	ts := newServer(t, &fake{}, func(o *api.Options) { o.Service = svc })
	body := `{"target":"s","question":"Which?","options":["a","b"],"card":42}`
	if code, out, _ := do(t, http.MethodPost, ts.URL+"/api/v1/decisions", body); code != http.StatusCreated {
		t.Fatalf("status %d: %s", code, out)
	}
	if svc.got.Card != 42 || svc.got.Recommended != -1 || svc.got.Chosen != -1 {
		t.Errorf("input = %+v, want card 42 with defaults", svc.got)
	}
}
