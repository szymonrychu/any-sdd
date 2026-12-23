package sdd

import (
	"strings"
	"time"
)

// Wake levels of a subscription: 1 any event about the spec, 2 actionable work
// (the default), 3 the move to done.
const (
	LevelWatch    = 1
	LevelWork     = 2
	LevelDelivery = 3
)

// SubState is the state of a subscription.
type SubState string

// Subscription states.
const (
	SubActive SubState = "active"
	SubEnded  SubState = "ended"
	SubFailed SubState = "failed"
)

// OriginReview marks the subscription any-sdd creates for a spec's wake agent
// when the spec moves to review (S-89); a subscription an agent or approver
// made has the empty origin.
const OriginReview = "review"

// Subscription asks any-sdd to wake an agent about a spec.
type Subscription struct {
	ID              int64      `json:"id"`
	SpecID          SpecID     `json:"spec_id"`
	Spec            string     `json:"spec"`
	Agent           string     `json:"agent"`
	Session         string     `json:"session,omitempty"`
	Origin          string     `json:"origin,omitempty"`
	Level           int        `json:"level"`
	State           SubState   `json:"state"`
	Cursor          int64      `json:"cursor"`
	WokeTo          int64      `json:"woke_to,omitempty"`
	PendingFrom     int64      `json:"pending_from,omitempty"`
	PendingTo       int64      `json:"pending_to,omitempty"`
	Attempts        int        `json:"attempts,omitempty"`
	LastDeliveredAt *time.Time `json:"last_delivered_at,omitempty"`
	LastError       string     `json:"last_error,omitempty"`
	CreatedBy       string     `json:"created_by"`
	CreatedAt       time.Time  `json:"created_at"`
}

// SubscribeInput names the spec, the agent (empty for the calling agent) and
// the wake level (0 for the default, LevelWork).
type SubscribeInput struct {
	Spec  string `json:"spec"`
	Agent string `json:"agent,omitempty"`
	Level int    `json:"level,omitempty"`
}

// Validate checks the agent name and the level.
func (in SubscribeInput) Validate() error {
	if in.Spec == "" {
		return invalid("spec is required")
	}
	if in.Agent != "" && !ValidAgent(in.Agent) {
		return invalid("agent must be <namespace>/<name>")
	}
	if in.Level < 0 || in.Level > LevelDelivery {
		return invalid("level must be 1, 2 or 3")
	}
	return nil
}

// WakeLevel is the level, LevelWork when unset.
func (in SubscribeInput) WakeLevel() int {
	if in.Level == 0 {
		return LevelWork
	}
	return in.Level
}

// WakeLabel prefixes the spec label that names the agent to wake when the spec
// is approved; "wake:none" means nobody.
const WakeLabel = "wake:"

// parseWakeLabel reads one label: isWake tells it has the wake: prefix, ok that
// it is wake:none or wake:<agent> with a valid agent, and agent is that agent
// ("" for none and for a malformed one).
func parseWakeLabel(l string) (agent string, isWake, ok bool) {
	name, isWake := strings.CutPrefix(l, WakeLabel)
	switch {
	case !isWake:
		return "", false, false
	case name == "none":
		return "", true, true
	case ValidAgent(name):
		return name, true, true
	}
	return "", true, false
}

// WakeAgentOf resolves the agent any-sdd subscribes to a spec at review time:
// the agent of the first wake: label, "" for wake:none, else def. The engine
// refuses a malformed wake: label (ValidWakeLabels) when a spec is created and
// when its labels are patched; SpecInput.Validate does not. A stored one that
// is not none or a valid agent (older data) counts as none.
func WakeAgentOf(labels []string, def string) string {
	for _, l := range labels {
		if agent, isWake, _ := parseWakeLabel(l); isWake {
			return agent
		}
	}
	return def
}

// WakeDecision is a decision answered in the round of the wake; Task is the task
// ref ("T-12") of a task-scoped decision.
type WakeDecision struct {
	ID       int64  `json:"id"`
	Task     string `json:"task,omitempty"`
	Question string `json:"question"`
	Answer   string `json:"answer"`
}

// WakeTask is an unfinished task of the spec (todo, in_progress or review).
type WakeTask struct {
	Ref     string     `json:"ref"`
	Title   string     `json:"title"`
	Status  TaskStatus `json:"status"`
	Blocked bool       `json:"blocked"`
}

// WakeContext is what a wake message tells besides the events: the spec's page
// (empty when no link is configured), the decisions answered in the round of
// the wake and the open tasks.
type WakeContext struct {
	Link     string         `json:"link,omitempty"`
	Answered []WakeDecision `json:"answered,omitempty"`
	Open     []WakeTask     `json:"open,omitempty"`
}
