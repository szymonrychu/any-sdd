// Package notify delivers subscription wakes to a receiver: for each active
// subscription it reads the spec's new events, decides whether they wake the
// agent and sends one escaped message per batch. A subscription whose session
// is gone, or that has none, starts a new one when its agent has a start path.
package notify

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/szymonrychu/any-sdd/internal/sdd"
)

const (
	batchLimit = 200
	minBackoff = 30 * time.Second
	maxBackoff = 15 * time.Minute
)

// Source is the trusted subscription feed; *engine.Engine implements it.
type Source interface {
	DueSubscriptions(ctx context.Context, t sdd.TenantID) ([]sdd.Subscription, error)
	PendingSpecEvents(ctx context.Context, t sdd.TenantID, spec string, after int64, limit int) ([]sdd.Event, sdd.SpecStatus, error)
	AdvanceCursor(ctx context.Context, t sdd.TenantID, id, old, to int64) (bool, error)
	StartBatch(ctx context.Context, t sdd.TenantID, id, old, to int64) (bool, error)
	FinishBatch(ctx context.Context, t sdd.TenantID, id, to int64, readSession, newSession string, spawned bool) (bool, error)
	BackOff(ctx context.Context, t sdd.TenantID, id int64, msg string, until time.Time) error
	Startable(ctx context.Context, t sdd.TenantID, id int64, session string, approval bool) (bound, allowed bool, err error)
	FailUnnamedStart(ctx context.Context, t sdd.TenantID, id int64, msg string) error
	EndGoneSession(ctx context.Context, t sdd.TenantID, id int64, session string) (bool, error)
	FailSubscription(ctx context.Context, t sdd.TenantID, id int64, msg string) error
	StopSubscription(ctx context.Context, t sdd.TenantID, id int64) error
	AnsweredDecisions(ctx context.Context, t sdd.TenantID, spec string, upTo int64, agent string) (map[int64]int64, error)
	WakeContext(ctx context.Context, t sdd.TenantID, spec string, wokeTo, to int64) (sdd.WakeContext, error)
}

// Notifier sends the wakes of every tenant's subscriptions to the receiver at
// URL, with the bearer token read from TokenFile per call.
type Notifier struct {
	Src       Source
	Tenants   func() []sdd.TenantID
	HTTP      *http.Client
	URL       string
	TokenFile string
	// Start maps an agent to the path under URL that starts a session of it.
	Start   map[string]string
	Metrics *Metrics
	Log     *slog.Logger
	Now     func() time.Time
}

type wakeRequest struct {
	Tenant         string `json:"tenant"`
	Agent          string `json:"agent"`
	Session        string `json:"session,omitempty"`
	Group          string `json:"group"`
	Text           string `json:"text"`
	IdempotencyKey string `json:"idempotency_key"`
}

type wakeResponse struct {
	Disposition string `json:"disposition"`
	SessionID   string `json:"session_id"`
	Session     string `json:"session"` // of a start answer
}

func (n *Notifier) log() *slog.Logger {
	if n.Log == nil {
		return slog.Default()
	}
	return n.Log
}

func (n *Notifier) now() time.Time {
	if n.Now == nil {
		return time.Now()
	}
	return n.Now()
}

// Run passes over every tenant, then again every interval, until ctx ends.
func (n *Notifier) Run(ctx context.Context, every time.Duration) error {
	tick := time.NewTicker(every)
	defer tick.Stop()
	for {
		for _, t := range n.Tenants() {
			if err := n.Pass(ctx, t); err != nil && ctx.Err() == nil {
				n.log().Warn("notify pass failed", "tenant", t, "err", err)
			}
		}
		select {
		case <-ctx.Done():
			return nil
		case <-tick.C:
		}
	}
}

// Pass handles every due subscription of tenant t once. A failing one is
// logged and the others go on.
func (n *Notifier) Pass(ctx context.Context, t sdd.TenantID) error {
	due, err := n.Src.DueSubscriptions(ctx, t)
	if err != nil {
		return err
	}
	for _, u := range due {
		if err := n.handle(ctx, t, u); err != nil && ctx.Err() == nil {
			n.log().Warn("subscription failed", "subscription", u.ID, "err", err)
		}
	}
	return nil
}

func (n *Notifier) handle(ctx context.Context, t sdd.TenantID, u sdd.Subscription) error {
	if u.PendingFrom != 0 {
		events, status, err := n.Src.PendingSpecEvents(ctx, t, u.Spec, u.PendingFrom-1, batchLimit)
		if err != nil {
			return err
		}
		for len(events) > 0 && events[len(events)-1].Seq > u.PendingTo {
			events = events[:len(events)-1]
		}
		acted, err := n.acted(ctx, t, u, events)
		if err != nil {
			return err
		}
		return n.deliver(ctx, t, u, status, u.PendingFrom, u.PendingTo, matching(u.Level, u.Agent, events), acted, archives(events))
	}
	events, status, err := n.Src.PendingSpecEvents(ctx, t, u.Spec, u.Cursor, batchLimit)
	if err != nil || len(events) == 0 {
		return err
	}
	to := events[len(events)-1].Seq
	archived := archives(events)
	acted, err := n.acted(ctx, t, u, events)
	if err != nil {
		return err
	}
	m, wake := wakes(u.Level, u.Agent, u.Origin, status, events, acted)
	if archived && u.Level != sdd.LevelWatch {
		wake = false
	}
	if !wake {
		if _, err := n.Src.AdvanceCursor(ctx, t, u.ID, u.Cursor, to); err != nil {
			return err
		}
		return n.stopIf(ctx, t, u, archived)
	}
	started, err := n.Src.StartBatch(ctx, t, u.ID, u.Cursor, to)
	if err != nil || !started {
		return err
	}
	return n.deliver(ctx, t, u, status, u.Cursor+1, to, m, acted, archived)
}

// acted reads the decisions the agent already acted on when the batch holds a
// changed answer; a retry computes it the same way, so it renders the same reason.
func (n *Notifier) acted(ctx context.Context, t sdd.TenantID, u sdd.Subscription, events []sdd.Event) (map[int64]int64, error) {
	if u.Level != sdd.LevelWork || !slices.ContainsFunc(events, sdd.Event.IsChangedAnswer) {
		return nil, nil
	}
	return n.Src.AnsweredDecisions(ctx, t, u.Spec, u.WokeTo, u.Agent)
}

func (n *Notifier) stopIf(ctx context.Context, t sdd.TenantID, u sdd.Subscription, archived bool) error {
	if !archived {
		return nil
	}
	return n.Src.StopSubscription(ctx, t, u.ID)
}

func (n *Notifier) deliver(ctx context.Context, t sdd.TenantID, u sdd.Subscription, spec sdd.SpecStatus, from, to int64, events []sdd.Event, acted map[int64]int64, archived bool) error {
	wc, err := n.Src.WakeContext(ctx, t, u.Spec, u.WokeTo, to)
	if err != nil {
		return err
	}
	req := wakeRequest{
		Tenant: string(t), Agent: u.Agent, Session: u.Session,
		Group:          fmt.Sprintf("sdd:%s/S-%d/%s", t, u.SpecID, u.Agent),
		Text:           render(t, u, spec, events, wc, acted),
		IdempotencyKey: fmt.Sprintf("sdd:%s:%d:%d-%d", t, u.ID, from, to),
	}
	var (
		status     int
		retryAfter time.Duration
		answer     wakeResponse
	)
	kind, startPath := kindPing, n.Start[u.Agent]
	// a subscription without a session that can be started is never pinged
	if startPath == "" || u.Session != "" {
		status, retryAfter, answer, err = n.post(ctx, "/wake", req)
	}
	if startPath != "" && (u.Session == "" || err == nil && status == http.StatusGone) {
		if spec == sdd.SpecArchived {
			return n.Src.StopSubscription(ctx, t, u.ID)
		}
		approval := slices.ContainsFunc(events, sdd.Event.IsApproval)
		bound, allowed, startErr := n.Src.Startable(ctx, t, u.ID, u.Session, approval)
		// a subscribe or unsubscribe since the read wins: the batch stays for it
		if startErr != nil || !bound {
			return startErr
		}
		if !allowed {
			// drop the batch, or a wake:none spec's approval would stay pending
			_, err := n.Src.FinishBatch(ctx, t, u.ID, to, u.Session, u.Session, false)
			return err
		}
		kind = kindStart
		status, retryAfter, answer, err = n.post(ctx, startPath, req)
		// an accepted start is never repeated, whatever its body says
		if status/100 == 2 && err != nil {
			n.log().Warn("start answer unusable", "subscription", u.ID, "err", err)
			answer, err = wakeResponse{}, nil
		}
	}
	switch {
	case err == nil && status/100 == 2:
		session, spawned := cmp.Or(answer.SessionID, u.Session), answer.Disposition == "spawned" && answer.SessionID == ""
		if kind == kindStart {
			session, spawned = answer.Session, false
		}
		if _, err := n.Src.FinishBatch(ctx, t, u.ID, to, u.Session, session, spawned); err != nil {
			return err
		}
		n.Metrics.delivered(t, u, kind)
		if kind == kindStart && session == "" {
			// without the name every later change would start one more
			return n.Src.FailUnnamedStart(ctx, t, u.ID, "the start answered no session")
		}
		return n.stopIf(ctx, t, u, archived)
	case err == nil && status == http.StatusGone:
		_, err := n.Src.EndGoneSession(ctx, t, u.ID, u.Session)
		return err
	case err == nil && (status == http.StatusBadRequest || status == http.StatusUnprocessableEntity):
		n.log().Warn("wake refused", "subscription", u.ID, "status", status)
		return n.Src.FailSubscription(ctx, t, u.ID, fmt.Sprintf("the receiver answered %d", status))
	}
	msg := fmt.Sprintf("the receiver answered %d", status)
	if err != nil {
		msg = err.Error()
	}
	n.log().Warn("wake failed", "subscription", u.ID, "kind", kind, "status", status, "err", err)
	wait := min(minBackoff<<min(u.Attempts, 10), maxBackoff)
	if retryAfter > 0 {
		wait = min(retryAfter, maxBackoff)
	}
	return n.Src.BackOff(ctx, t, u.ID, msg, n.now().Add(wait))
}

func (n *Notifier) post(ctx context.Context, path string, w wakeRequest) (status int, retryAfter time.Duration, out wakeResponse, err error) {
	token, err := os.ReadFile(n.TokenFile)
	if err != nil {
		return 0, 0, out, fmt.Errorf("read token: %w", err)
	}
	body, err := json.Marshal(w)
	if err != nil {
		return 0, 0, out, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(n.URL, "/")+"/"+strings.TrimLeft(path, "/"), bytes.NewReader(body))
	if err != nil {
		return 0, 0, out, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(string(token)))
	client := n.HTTP
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, 0, out, err
	}
	defer func() { _ = resp.Body.Close() }()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return resp.StatusCode, 0, out, err
	}
	if secs, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && secs > 0 {
		retryAfter = time.Duration(secs) * time.Second
	}
	if resp.StatusCode/100 == 2 {
		if err := json.Unmarshal(b, &out); err != nil {
			return resp.StatusCode, 0, out, fmt.Errorf("the receiver answered: %w", err)
		}
	}
	return resp.StatusCode, retryAfter, out, nil
}
