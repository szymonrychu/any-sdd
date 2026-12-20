package notify

import "github.com/szymonrychu/any-sdd/internal/sdd"

func isLink(k sdd.EventKind) bool { return k == sdd.EvEdgeAdded || k == sdd.EvEdgeRemoved }

func ownerAnswer(ev sdd.Event) bool {
	if ev.Kind == sdd.EvApproval {
		return true
	}
	if ev.Kind != sdd.EvDecision {
		return false
	}
	switch ev.Detail["op"] {
	case "decided", "answered", "info_requested":
		return true
	}
	return false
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
// level, and whether they wake it. Level 1 wakes on any event about the spec,
// level 2 on the work allowlist while the spec is actionable (approved or in
// progress) or an owner answered something the agent waits on, level 3 on the
// move to done. The agent's own writes and links never count.
func wakes(level int, agent string, status sdd.SpecStatus, batch []sdd.Event) ([]sdd.Event, bool) {
	m := matching(level, agent, batch)
	if len(m) == 0 {
		return nil, false
	}
	if level != sdd.LevelWork || status == sdd.SpecApproved || status == sdd.SpecInProgress {
		return m, true
	}
	for _, ev := range m {
		if ownerAnswer(ev) {
			return m, true
		}
	}
	return m, false
}
