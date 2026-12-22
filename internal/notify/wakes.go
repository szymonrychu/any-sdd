package notify

import (
	"slices"
	"strconv"

	"github.com/szymonrychu/any-sdd/internal/sdd"
)

func isLink(k sdd.EventKind) bool { return k == sdd.EvEdgeAdded || k == sdd.EvEdgeRemoved }

// ownerAnswer is owner input the agent may wait on; it is listed at level 2
// whatever the spec's status.
func ownerAnswer(ev sdd.Event) bool {
	return ev.Kind == sdd.EvApproval || ev.IsAnswer() || ev.IsReady() || ev.IsInfoRequest()
}

// ownerTrigger is the part of ownerAnswer that wakes: a plain answer is only
// listed (the ready event wakes once the last open decision is answered); a
// changed answer wakes only when the agent acted on the decision before the
// change, that is acted holds a lower seq (an answer event at or before the
// subscription's woke_to, so it was woken after it, or an answer the agent gave
// itself; one it gave after the change does not count).
func ownerTrigger(ev sdd.Event, acted map[int64]int64) bool {
	if !ev.IsAnswer() {
		return ownerAnswer(ev)
	}
	id, err := strconv.ParseInt(ev.Detail["decision"], 10, 64)
	at, ok := acted[id]
	return ev.IsChangedAnswer() && err == nil && ok && at < ev.Seq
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
// wake, the ready event does, and so does a changed answer the agent already
// acted on (acted). A subscription any-sdd made
// at review time (origin review) wakes on the approve verdict alone until the
// spec is approved. The agent's own writes and links never count.
func wakes(level int, agent, origin string, status sdd.SpecStatus, batch []sdd.Event, acted map[int64]int64) ([]sdd.Event, bool) {
	listed := matching(level, agent, batch)
	if len(listed) == 0 {
		return nil, false
	}
	if level != sdd.LevelWork {
		return listed, true
	}
	if origin == sdd.OriginReview && (status == sdd.SpecDraft || status == sdd.SpecReview) {
		return listed, slices.ContainsFunc(listed, sdd.Event.IsApproval)
	}
	actionable := status == sdd.SpecApproved || status == sdd.SpecInProgress
	for _, ev := range listed {
		if ownerTrigger(ev, acted) || actionable && !ev.IsAnswer() {
			return listed, true
		}
	}
	return listed, false
}
