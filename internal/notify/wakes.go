package notify

import (
	"slices"

	"github.com/szymonrychu/any-sdd/internal/sdd"
)

func isLink(k sdd.EventKind) bool { return k == sdd.EvEdgeAdded || k == sdd.EvEdgeRemoved }

// answerOp reports whether ev records an answer to a decision.
func answerOp(ev sdd.Event) bool {
	return ev.Kind == sdd.EvDecision && (ev.Detail["op"] == "decided" || ev.Detail["op"] == "answered")
}

// ownerAnswer is owner input the agent may wait on; it is listed at level 2
// whatever the spec's status.
func ownerAnswer(ev sdd.Event) bool {
	if ev.Kind == sdd.EvApproval {
		return true
	}
	if ev.Kind != sdd.EvDecision {
		return false
	}
	switch ev.Detail["op"] {
	case "decided", "answered", "info_requested", "ready":
		return true
	}
	return false
}

// ownerTrigger is the part of ownerAnswer that wakes: a plain answer is only
// listed (the ready event wakes once the last open decision is answered), a
// changed answer wakes.
func ownerTrigger(ev sdd.Event) bool {
	return ownerAnswer(ev) && (!answerOp(ev) || ev.Detail["changed"] == "true")
}

// approves reports whether ev is the verdict approve.
func approves(ev sdd.Event) bool {
	return ev.Kind == sdd.EvApproval && ev.Detail["verdict"] == string(sdd.VerdictApprove)
}

func levelTwo(ev sdd.Event) bool {
	switch ev.Kind {
	case sdd.EvSpecStatus, sdd.EvTaskStatus, sdd.EvComment:
		return true
	case sdd.EvTaskCreated:
		return ev.Detail["kind"] == string(sdd.KindBlocker)
	}
	return ownerAnswer(ev)
}

func counts(level int, agent string, ev sdd.Event) bool {
	if ev.Detail["agent"] == agent || isLink(ev.Kind) {
		return false
	}
	switch level {
	case sdd.LevelWatch:
		return true
	case sdd.LevelDelivery:
		return ev.Kind == sdd.EvSpecStatus && ev.Detail["to"] == string(sdd.SpecDone)
	}
	return levelTwo(ev)
}

func matching(level int, agent string, batch []sdd.Event) []sdd.Event {
	var out []sdd.Event
	for _, ev := range batch {
		if counts(level, agent, ev) {
			out = append(out, ev)
		}
	}
	return out
}

func archives(batch []sdd.Event) bool {
	for _, ev := range batch {
		if ev.Kind == sdd.EvSpecStatus && ev.Detail["to"] == string(sdd.SpecArchived) {
			return true
		}
	}
	return false
}

// wakes returns the events of batch that count for a subscription of agent at
// level (the ones the message lists), and whether they wake it. Level 1 wakes
// on any event about the spec, level 3 on the move to done. Level 2 wakes on
// the work allowlist while the spec is actionable (approved or in progress)
// and otherwise only on owner input; a plain answer is listed but does not
// wake, the ready event and a changed answer do. A subscription any-sdd made
// at review time (origin review) wakes on the approve verdict alone until the
// spec is approved. The agent's own writes and links never count.
func wakes(level int, agent, origin string, status sdd.SpecStatus, batch []sdd.Event) ([]sdd.Event, bool) {
	listed := matching(level, agent, batch)
	if len(listed) == 0 {
		return nil, false
	}
	if level != sdd.LevelWork {
		return listed, true
	}
	if origin == sdd.OriginReview && (status == sdd.SpecDraft || status == sdd.SpecReview) {
		return listed, slices.ContainsFunc(listed, approves)
	}
	actionable := status == sdd.SpecApproved || status == sdd.SpecInProgress
	for _, ev := range listed {
		if ownerTrigger(ev) || actionable && !answerOp(ev) {
			return listed, true
		}
	}
	return listed, false
}
