package client_test

import (
	"testing"

	"github.com/szymonrychu/any-sdd/internal/sdd"
)

func TestSubscriptionsRoundTripOverTheAPI(t *testing.T) {
	c := realServe(t)
	ctx, none := t.Context(), sdd.Principal{}
	sub, err := c.Subscribe(ctx, none, sdd.SubscribeInput{Spec: "s", Agent: "kagent/x", Level: sdd.LevelWatch})
	if err != nil || sub.State != sdd.SubActive || sub.Agent != "kagent/x" || sub.Level != sdd.LevelWatch {
		t.Fatalf("subscribe = %+v, %v", sub, err)
	}
	list, err := c.ListSubscriptions(ctx, none, "s")
	if err != nil || len(list) != 1 || list[0].ID != sub.ID {
		t.Fatalf("list = %+v, %v", list, err)
	}
	ended, err := c.EndSubscription(ctx, none, sub.ID)
	if err != nil || ended.State != sdd.SubEnded {
		t.Fatalf("end = %+v, %v", ended, err)
	}
	if list, _ = c.ListSubscriptions(ctx, none, "s"); list[0].State != sdd.SubEnded {
		t.Fatalf("listed after end = %+v", list)
	}
}
