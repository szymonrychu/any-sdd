package engine

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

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

func upsertSubscription(ctx context.Context, tx *store.Tx, p sdd.Principal, s sdd.Spec, agent, session, origin string, level int) (sdd.Subscription, error) {
	cursor, err := tx.SpecLastSeq(ctx, p.TenantID, s.ID)
	if err != nil {
		return sdd.Subscription{}, err
	}
	return tx.UpsertSubscription(ctx, p.TenantID, s.ID, agent, session, origin, level, cursor, p.Subject)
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
		u, err = upsertSubscription(ctx, tx, p, s, agent, session, "", in.WakeLevel())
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
// It clears the origin, so subscribeWakeAgent restarts it only on approval, for
// an agent in notify.start.
func (e *Engine) EndSubscription(ctx context.Context, p sdd.Principal, id int64) (u sdd.Subscription, err error) {
	err = e.st.Tx(ctx, func(tx *store.Tx) error {
		if u, err = tx.GetSubscription(ctx, p.TenantID, id); err != nil {
			return err
		}
		switch {
		case p.Agent == "":
			if err := e.allow(p, sdd.RoleApprove); err != nil {
				return err
			}
		case p.Agent != u.Agent:
			return fmt.Errorf("%w: %s may end only its own subscription", sdd.ErrForbidden, p.Agent)
		default:
			if err := e.allow(p, sdd.RoleWrite); err != nil {
				return err
			}
		}
		if err = tx.EndSubscriptionClearingOrigin(ctx, p.TenantID, id); err != nil {
			return err
		}
		u.State, u.Origin = sdd.SubEnded, ""
		return nil
	})
	return u, err
}

// DueSubscriptions returns tenant t's active subscriptions whose next attempt
// has come. The subscription methods that follow are trusted worker APIs: no
// principal or role check, never exposed through sdd.Service. Each is one
// statement guarded by the state it read, so two workers during a rollout do
// not deliver the same batch twice; on SQLite the guards always pass.
func (e *Engine) DueSubscriptions(ctx context.Context, t sdd.TenantID) (out []sdd.Subscription, err error) {
	err = e.st.Read(ctx, func(tx *store.Tx) error {
		out, err = tx.DueSubscriptions(ctx, t, e.now().UnixMilli())
		return err
	})
	return out, err
}

// PendingSpecEvents returns at most limit events of the spec after seq, in
// seq order and settled, with the spec's current status.
func (e *Engine) PendingSpecEvents(ctx context.Context, t sdd.TenantID, specName string, after int64, limit int) (out []sdd.Event, status sdd.SpecStatus, err error) {
	err = e.st.Read(ctx, func(tx *store.Tx) error {
		s, err := tx.SpecByName(ctx, t, specName)
		if err != nil {
			return err
		}
		status = s.Status
		out, err = tx.Events(ctx, t, store.EventQuery{SpecID: s.ID, After: after, Limit: limit})
		return err
	})
	return e.settled(out), status, err
}

// AdvanceCursor moves a subscription's cursor from old to to.
func (e *Engine) AdvanceCursor(ctx context.Context, t sdd.TenantID, id, old, to int64) (ok bool, err error) {
	err = e.st.Tx(ctx, func(tx *store.Tx) error { ok, err = tx.AdvanceCursor(ctx, t, id, old, to); return err })
	return ok, err
}

// StartBatch records the events after old up to to as the batch being delivered.
func (e *Engine) StartBatch(ctx context.Context, t sdd.TenantID, id, old, to int64) (ok bool, err error) {
	err = e.st.Tx(ctx, func(tx *store.Tx) error { ok, err = tx.StartBatch(ctx, t, id, old, to); return err })
	return ok, err
}

// FinishBatch completes the batch ending at to. The session read before the
// call is replaced by newSession, or cleared when the delivery spawned a new
// session, unless a later subscribe changed it.
func (e *Engine) FinishBatch(ctx context.Context, t sdd.TenantID, id, to int64, readSession, newSession string, spawned bool) (ok bool, err error) {
	if spawned {
		newSession = ""
	}
	err = e.st.Tx(ctx, func(tx *store.Tx) error {
		ok, err = tx.FinishBatch(ctx, t, id, to, readSession, newSession)
		return err
	})
	return ok, err
}

// BackOff records a failed delivery attempt and delays the next one until until.
func (e *Engine) BackOff(ctx context.Context, t sdd.TenantID, id int64, msg string, until time.Time) error {
	return e.st.Tx(ctx, func(tx *store.Tx) error { return tx.BackOff(ctx, t, id, msg, until.UnixMilli()) })
}

// FailSubscription stops a subscription for good with msg; subscribe resets it.
func (e *Engine) FailSubscription(ctx context.Context, t sdd.TenantID, id int64, msg string) error {
	return e.st.Tx(ctx, func(tx *store.Tx) error { return tx.FailSubscription(ctx, t, id, msg) })
}

// EndGoneSession ends a subscription whose session is gone, unless a later
// subscribe changed the session.
func (e *Engine) EndGoneSession(ctx context.Context, t sdd.TenantID, id int64, session string) (ok bool, err error) {
	err = e.st.Tx(ctx, func(tx *store.Tx) error { ok, err = tx.EndGoneSession(ctx, t, id, session); return err })
	return ok, err
}

// Startable tells whether a new session may be started for the subscription:
// bound that it still is active and holds session, allowed that the batch is
// not an approval of a spec labeled wake:none.
func (e *Engine) Startable(ctx context.Context, t sdd.TenantID, id int64, session string, approval bool) (bound, allowed bool, err error) {
	err = e.st.Read(ctx, func(tx *store.Tx) error {
		u, err := tx.GetSubscription(ctx, t, id)
		if err != nil || u.State != sdd.SubActive || u.Session != session {
			return err
		}
		bound = true
		s, err := tx.SpecByID(ctx, t, u.SpecID)
		allowed = !approval || sdd.WakeAgentOf(s.Labels, u.Agent) != ""
		return err
	})
	return bound, allowed, err
}

// FailUnnamedStart fails a subscription whose start named no session, unless a
// subscribe has bound one meanwhile.
func (e *Engine) FailUnnamedStart(ctx context.Context, t sdd.TenantID, id int64, msg string) error {
	return e.st.Tx(ctx, func(tx *store.Tx) error { return tx.FailSessionless(ctx, t, id, msg) })
}

// StopSubscription ends a subscription without a caller, as archiving a spec does.
func (e *Engine) StopSubscription(ctx context.Context, t sdd.TenantID, id int64) error {
	return e.st.Tx(ctx, func(tx *store.Tx) error { return tx.EndSubscription(ctx, t, id) })
}

// AnsweredDecisions returns, per decision of the spec that agent already acted
// on, the seq it acted at: the first answer event with seq at most upTo (it
// was woken after it) or the first answer agent gave itself, whichever is
// lower. A changed answer wakes the agent only when its seq is above that, so
// an agent answer after the change does not make the change wake it. It reads
// the decision events only. Trusted worker API, no principal.
func (e *Engine) AnsweredDecisions(ctx context.Context, t sdd.TenantID, specName string, upTo int64, agent string) (out map[int64]int64, err error) {
	err = e.st.Read(ctx, func(tx *store.Tx) error {
		s, err := tx.SpecByName(ctx, t, specName)
		if err != nil {
			return err
		}
		evs, err := tx.Events(ctx, t, store.EventQuery{SpecID: s.ID, Kind: sdd.EvDecision})
		if err != nil {
			return err
		}
		out = map[int64]int64{}
		for _, ev := range evs {
			id, ok := ev.DecisionID()
			if !ok || !ev.IsAnswer() || ev.Seq > upTo && (agent == "" || ev.Detail["agent"] != agent) {
				continue
			}
			if at, ok := out[id]; !ok || ev.Seq < at {
				out[id] = ev.Seq
			}
		}
		return nil
	})
	return out, err
}

// WakeContext returns the context of a wake message about the spec: its link,
// the decisions answered in the window (wokeTo, to] and its unfinished tasks.
// wokeTo is the end of the subscription's last delivered batch (0 before the
// first), so a wake lists every answer given since the previous wake, those of
// batches that did not wake included, and the first wake lists them all; an
// answer that lands after to waits for the next wake. The decisions come in
// the order of their latest answer in the window, newest last. Trusted worker
// API, no principal.
func (e *Engine) WakeContext(ctx context.Context, t sdd.TenantID, specName string, wokeTo, to int64) (out sdd.WakeContext, err error) {
	err = e.st.Read(ctx, func(tx *store.Tx) error {
		s, err := tx.SpecByName(ctx, t, specName)
		if err != nil {
			return err
		}
		out.Link = e.specLink(t, s.Name)
		evs, err := tx.Events(ctx, t, store.EventQuery{SpecID: s.ID, Kind: sdd.EvDecision, After: wokeTo, Until: to})
		if err != nil {
			return err
		}
		answeredAt := map[int64]int64{}
		for _, ev := range evs {
			if id, ok := ev.DecisionID(); ok && ev.IsAnswer() {
				answeredAt[id] = ev.Seq
			}
		}
		ds, err := decisionsOf(ctx, tx, t, s)
		if err != nil {
			return err
		}
		// the answered ones are a filtered copy: the open tasks below need every decision
		answered := slices.DeleteFunc(slices.Clone(ds), func(d sdd.Decision) bool { return d.State != sdd.DecisionDecided || answeredAt[d.ID] == 0 })
		slices.SortFunc(answered, func(a, b sdd.Decision) int { return cmp.Compare(answeredAt[a.ID], answeredAt[b.ID]) })
		for _, d := range answered {
			wd := sdd.WakeDecision{ID: d.ID, Question: d.Question, Answer: d.Answer}
			if d.Chosen >= 0 && d.Chosen < len(d.Options) {
				wd.Answer = d.Options[d.Chosen]
			}
			if d.Task != nil {
				wd.Task = d.Task.String()
			}
			out.Answered = append(out.Answered, wd)
		}
		ts, err := tx.ListTasks(ctx, t, store.TaskQuery{SpecID: s.ID})
		if err != nil {
			return err
		}
		if ts, err = withBlocked(ctx, tx, t, ts, ds); err != nil {
			return err
		}
		for _, k := range ts {
			if k.Status == sdd.TaskTodo || k.Status == sdd.TaskInProgress || k.Status == sdd.TaskReview {
				out.Open = append(out.Open, sdd.WakeTask{Ref: k.Ref().String(), Title: k.Title, Status: k.Status, Blocked: k.Blocked})
			}
		}
		return nil
	})
	return out, err
}

// subscribeWakeAgent subscribes the spec's wake agent (the tenant's entry of
// notify.wake_agents, or the agent of a wake:<agent> label; none when the
// tenant has no entry or the label is wake:none) at level 2 with origin review, starting after the
// spec's last event. An active or ended subscription of that agent that has
// no origin (made by the agent or an approver) is left as it is, and so is an
// active one with origin review; a failed one restarts with origin review.
// Active origin-review subscriptions of any other agent, left by an earlier
// label, are ended; subscriptions without that origin are never touched. On
// approval an ended subscription of an agent in notify.start restarts even
// without origin: the approval starts a new session of it. An active one of such
// an agent at level 1 or 3 is raised to level 2, so the approval gets it worked.
func (e *Engine) subscribeWakeAgent(ctx context.Context, tx *store.Tx, p sdd.Principal, s sdd.Spec, approving bool) error {
	def := e.cfg.Notify.WakeAgents[string(p.TenantID)]
	if def == "" {
		return nil
	}
	agent := sdd.WakeAgentOf(s.Labels, def)
	subs, err := tx.ListSubscriptions(ctx, p.TenantID, s.ID)
	if err != nil {
		return err
	}
	for _, u := range subs {
		if u.State == sdd.SubActive && u.Origin == sdd.OriginReview && u.Agent != agent {
			if err := tx.EndSubscription(ctx, p.TenantID, u.ID); err != nil {
				return err
			}
		}
	}
	if agent == "" {
		return nil
	}
	// the agent's or an approver's own subscription is left as it is, active or
	// ended on purpose; a failed one is no choice, so it restarts as the wake
	// subscription and the approval still wakes the agent
	restart := approving && e.cfg.Notify.Start[agent] != ""
	u, err := tx.SubscriptionOf(ctx, p.TenantID, s.ID, agent)
	switch {
	case errors.Is(err, sdd.ErrNotFound):
	case err != nil:
		return err
	case restart && u.State == sdd.SubActive && u.Level != sdd.LevelWork:
		_, err = upsertSubscription(ctx, tx, p, s, agent, "", u.Origin, sdd.LevelWork)
		return err
	case u.Origin == "" && u.State != sdd.SubFailed && (u.State != sdd.SubEnded || !restart):
		return nil
	}
	_, err = upsertSubscription(ctx, tx, p, s, agent, "", sdd.OriginReview, sdd.LevelWork)
	return err
}
