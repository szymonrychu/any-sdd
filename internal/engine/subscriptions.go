package engine

import (
	"context"
	"fmt"

	"github.com/szymonrychu/any-sdd/internal/sdd"
	"github.com/szymonrychu/any-sdd/internal/store"
)

// subscriber resolves who a Subscribe call is for and checks the caller may
// do it: an agent session subscribes itself and needs the write role; anyone
// else names the agent and needs the approve role.
func (e *Engine) subscriber(p sdd.Principal, in sdd.SubscribeInput) (agent, session string, err error) {
	if p.Agent != "" {
		if in.Agent != "" && in.Agent != p.Agent {
			return "", "", fmt.Errorf("%w: %s may subscribe only itself", sdd.ErrForbidden, p.Agent)
		}
		return p.Agent, p.Session, e.allow(p, sdd.RoleWrite)
	}
	if in.Agent == "" {
		return "", "", fmt.Errorf("%w: agent is required", sdd.ErrInvalid)
	}
	return in.Agent, "", e.allow(p, sdd.RoleApprove)
}

func upsertSubscription(ctx context.Context, tx *store.Tx, p sdd.Principal, s sdd.Spec, agent, session string, level int) (sdd.Subscription, error) {
	cursor, err := tx.SpecLastSeq(ctx, p.TenantID, s.ID)
	if err != nil {
		return sdd.Subscription{}, err
	}
	return tx.UpsertSubscription(ctx, p.TenantID, s.ID, agent, session, level, cursor, p.Subject)
}

// Subscribe creates or reuses the subscription of an agent on a spec; it
// starts after the spec's last event, and subscribing again changes the level.
func (e *Engine) Subscribe(ctx context.Context, p sdd.Principal, in sdd.SubscribeInput) (u sdd.Subscription, err error) {
	if err = in.Validate(); err != nil {
		return u, err
	}
	agent, session, err := e.subscriber(p, in)
	if err != nil {
		return u, err
	}
	err = e.st.Tx(ctx, func(tx *store.Tx) error {
		s, err := spec(ctx, tx, p.TenantID, in.Spec)
		if err != nil {
			return err
		}
		if err := writable(s); err != nil {
			return err
		}
		u, err = upsertSubscription(ctx, tx, p, s, agent, session, in.WakeLevel())
		return err
	})
	return u, err
}

// ListSubscriptions returns the subscriptions of a spec (name or S-<id>), or of
// the whole tenant when spec is empty, oldest first.
func (e *Engine) ListSubscriptions(ctx context.Context, p sdd.Principal, ref string) (out []sdd.Subscription, err error) {
	err = e.read(ctx, p, sdd.RoleRead, func(tx *store.Tx) error {
		var id sdd.SpecID
		if ref != "" {
			s, err := spec(ctx, tx, p.TenantID, ref)
			if err != nil {
				return err
			}
			id = s.ID
		}
		out, err = tx.ListSubscriptions(ctx, p.TenantID, id)
		return err
	})
	return out, err
}

// EndSubscription ends a subscription: its own agent may, and so may an approver.
func (e *Engine) EndSubscription(ctx context.Context, p sdd.Principal, id int64) (u sdd.Subscription, err error) {
	err = e.st.Tx(ctx, func(tx *store.Tx) error {
		if u, err = tx.GetSubscription(ctx, p.TenantID, id); err != nil {
			return err
		}
		if p.Agent == "" || p.Agent != u.Agent {
			if err := e.allow(p, sdd.RoleApprove); err != nil {
				return err
			}
		} else if err := e.allow(p, sdd.RoleWrite); err != nil {
			return err
		}
		if err = tx.EndSubscription(ctx, p.TenantID, id); err != nil {
			return err
		}
		u.State = sdd.SubEnded
		return nil
	})
	return u, err
}
