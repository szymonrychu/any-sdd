package engine

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/szymonrychu/any-sdd/internal/sdd"
	"github.com/szymonrychu/any-sdd/internal/store"
)

// specLink is the page of spec name for wake messages and approval errors:
// notify.spec_url with {spec} replaced, else server.public_url + /specs/<name>,
// else "" (no link).
func (e *Engine) specLink(name string) string {
	n := url.PathEscape(name)
	if t := e.cfg.Notify.SpecURL; t != "" {
		return strings.ReplaceAll(t, "{spec}", n)
	}
	if u := strings.TrimRight(e.cfg.Server.PublicURL, "/"); u != "" {
		return u + "/specs/" + n
	}
	return ""
}

// decisionLink is the place of decision id of spec name: the notify.spec_url
// page with #decision-<id>, else the approvals page of the web UI, which renders
// the decision anchors, relative when no public URL is configured either.
func (e *Engine) decisionLink(name string, id int64) string {
	l := e.specLink(name)
	if e.cfg.Notify.SpecURL == "" {
		if l == "" {
			l = "/specs/" + url.PathEscape(name)
		}
		l += "/approvals"
	}
	return l + "#decision-" + strconv.FormatInt(id, 10)
}

// openDecisions counts the decisions that still need an answer (locked and
// retired ones do not).
func openDecisions(ds []sdd.Decision) int {
	n := 0
	for _, d := range ds {
		if d.Open() {
			n++
		}
	}
	return n
}

// openError refuses approval of spec s while decisions are open, naming each
// with its question (cut to 80 runes) and a link when one is configured.
func (e *Engine) openError(s sdd.Spec, ds []sdd.Decision) error {
	var parts []string
	for _, d := range ds {
		if !d.Open() {
			continue
		}
		q := []rune(d.Question)
		if len(q) > 80 {
			q = append(q[:80], '.', '.', '.')
		}
		part := fmt.Sprintf("decision %d %q", d.ID, string(q))
		if l := e.decisionLink(s.Name, d.ID); l != "" {
			part += " (" + l + ")"
		}
		parts = append(parts, part)
	}
	if len(parts) == 0 {
		return nil
	}
	noun := "decisions"
	if len(parts) == 1 {
		noun = "decision"
	}
	return fmt.Errorf("%w: spec %s has %d open %s; answer them before approving: %s", sdd.ErrConflict, s.Name, len(parts), noun, strings.Join(parts, "; "))
}

// recordReady appends the ready event when a change of decision id took the
// open count of an approved or in_progress spec from before to zero. It runs in
// the deciding transaction under the spec lock, so a burst of answers yields
// one ready and the wake worker keeps no state of its own.
func recordReady(ctx context.Context, tx *store.Tx, p sdd.Principal, s sdd.Spec, id int64, before int, after []sdd.Decision) error {
	if (s.Status != sdd.SpecApproved && s.Status != sdd.SpecInProgress) || before == 0 || openDecisions(after) != 0 {
		return nil
	}
	return record(ctx, tx, p, s.ID, s.Ref(), sdd.EvDecision, map[string]string{"decision": strconv.FormatInt(id, 10), "op": "ready"})
}

// withPrevious marks a decision event detail changed when decision d, which
// had an answer before, now has a different choice or answer.
func withPrevious(m map[string]string, old, d sdd.Decision) map[string]string {
	if old.Chosen < 0 && old.Answer == "" || old.Chosen == d.Chosen && old.Answer == d.Answer {
		return m
	}
	m["changed"] = "true"
	if old.Chosen >= 0 {
		m["previous"] = old.Options[old.Chosen]
	} else {
		m["previous"] = old.Answer
	}
	return m
}

// lockedSpec reads s again after the spec lock: under READ COMMITTED the status
// read before the lock may be stale, and recordReady must see the current one.
func lockedSpec(ctx context.Context, tx *store.Tx, t sdd.TenantID, s sdd.Spec) (sdd.Spec, error) {
	s, err := tx.SpecByID(ctx, t, s.ID)
	if err != nil {
		return s, err
	}
	return s, writable(s)
}
