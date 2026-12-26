package store

import (
	"context"

	"github.com/szymonrychu/any-sdd/internal/sdd"
)

const subscriptionSelect = `SELECT u.id, u.spec_id, s.name, u.agent, u.session, u.origin, u.level, u.state, u.cursor, u.woke_to, u.pending_from, u.pending_to,
	u.attempts, u.last_delivered_at, u.last_error, u.created_by, u.created_at
	FROM subscriptions u JOIN specs s ON s.tenant_id = u.tenant_id AND s.id = u.spec_id WHERE u.tenant_id = ?`

func scanSubscription(r scanner) (sdd.Subscription, error) {
	var u sdd.Subscription
	err := r.Scan(&u.ID, &u.SpecID, &u.Spec, &u.Agent, &u.Session, &u.Origin, &u.Level, &u.State, &u.Cursor, &u.WokeTo, &u.PendingFrom, &u.PendingTo,
		&u.Attempts, nullTS{&u.LastDeliveredAt}, &u.LastError, &u.CreatedBy, ts{&u.CreatedAt})
	return u, err
}

// SpecLastSeq is the seq of the spec's newest event, 0 when it has none.
func (tx *Tx) SpecLastSeq(ctx context.Context, t sdd.TenantID, spec sdd.SpecID) (int64, error) {
	var seq int64
	err := tx.row(ctx, `SELECT COALESCE(MAX(seq), 0) FROM events WHERE tenant_id = ? AND spec_id = ?`, t, spec).Scan(&seq)
	return seq, err
}

// UpsertSubscription creates the subscription of (spec, agent) at cursor, or
// reuses it: the session, level and origin are replaced (an empty session
// leaves that of an active subscription), the state is active again, the error and the backoff are cleared, and the cursor and any pending
// batch stay unless the subscription had ended, which starts it afresh at
// cursor with woke_to 0. An origin of sdd.OriginReview is create-if-absent: an active
// subscription of that agent is returned unchanged (session, level, origin,
// cursor and all); an ended or failed one is restarted with that origin.
func (tx *Tx) UpsertSubscription(ctx context.Context, t sdd.TenantID, spec sdd.SpecID, agent, session, origin string, level int, cursor int64, by string) (sdd.Subscription, error) {
	keep := `(excluded.origin = '` + sdd.OriginReview + `' AND subscriptions.state = 'active')`
	var id int64
	err := tx.row(ctx, `INSERT INTO subscriptions (tenant_id, spec_id, agent, session, origin, level, cursor, created_by) VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (tenant_id, spec_id, agent) DO UPDATE SET
		session = CASE WHEN `+keep+` OR (excluded.session = '' AND subscriptions.state = 'active') THEN subscriptions.session ELSE excluded.session END,
		origin = CASE WHEN `+keep+` THEN subscriptions.origin ELSE excluded.origin END,
		level = CASE WHEN `+keep+` THEN subscriptions.level ELSE excluded.level END,
		cursor = CASE WHEN subscriptions.state = 'ended' THEN excluded.cursor ELSE subscriptions.cursor END,
		woke_to = CASE WHEN subscriptions.state = 'ended' THEN 0 ELSE subscriptions.woke_to END,
		pending_from = CASE WHEN subscriptions.state = 'ended' THEN 0 ELSE subscriptions.pending_from END,
		pending_to = CASE WHEN subscriptions.state = 'ended' THEN 0 ELSE subscriptions.pending_to END,
		state = 'active',
		last_error = CASE WHEN `+keep+` THEN subscriptions.last_error ELSE '' END,
		attempts = CASE WHEN `+keep+` THEN subscriptions.attempts ELSE 0 END,
		next_attempt_at = CASE WHEN `+keep+` THEN subscriptions.next_attempt_at ELSE 0 END,
		updated_at = CASE WHEN `+keep+` THEN subscriptions.updated_at ELSE {now} END RETURNING id`,
		t, spec, agent, session, origin, level, cursor, by).Scan(&id)
	if err != nil {
		return sdd.Subscription{}, err
	}
	return tx.GetSubscription(ctx, t, id)
}

// GetSubscription returns the subscription with id, else sdd.ErrNotFound.
func (tx *Tx) GetSubscription(ctx context.Context, t sdd.TenantID, id int64) (sdd.Subscription, error) {
	u, err := scanSubscription(tx.row(ctx, subscriptionSelect+` AND u.id = ?`, t, id))
	return u, notFound(err, sdd.NotFound("subscription %d", id))
}

// SubscriptionOf returns the subscription of agent on spec, else sdd.ErrNotFound.
func (tx *Tx) SubscriptionOf(ctx context.Context, t sdd.TenantID, spec sdd.SpecID, agent string) (sdd.Subscription, error) {
	u, err := scanSubscription(tx.row(ctx, subscriptionSelect+` AND u.spec_id = ? AND u.agent = ?`, t, spec, agent))
	return u, notFound(err, sdd.NotFound("subscription of %s", agent))
}

// ListSubscriptions returns the tenant's subscriptions, those of spec when it
// is not 0, oldest first.
func (tx *Tx) ListSubscriptions(ctx context.Context, t sdd.TenantID, spec sdd.SpecID) ([]sdd.Subscription, error) {
	return collect(ctx, tx, scanSubscription, subscriptionSelect+` AND (? = 0 OR u.spec_id = ?) ORDER BY u.id`, t, spec, spec)
}

// EndSubscription ends the subscription with id.
func (tx *Tx) EndSubscription(ctx context.Context, t sdd.TenantID, id int64) error {
	_, err := tx.exec(ctx, `UPDATE subscriptions SET state = 'ended', updated_at = {now} WHERE tenant_id = ? AND id = ?`, t, id)
	return err
}

// EndSubscriptionClearingOrigin ends the subscription with id and clears its origin, so
// a subscription ended on purpose is no longer one any-sdd made; only an
// approval restarts it, for an agent in notify.start.
func (tx *Tx) EndSubscriptionClearingOrigin(ctx context.Context, t sdd.TenantID, id int64) error {
	_, err := tx.exec(ctx, `UPDATE subscriptions SET state = 'ended', origin = '', updated_at = {now} WHERE tenant_id = ? AND id = ?`, t, id)
	return err
}

// EndGoneSession ends the subscription with id when it still is active and
// holds session; false means a later subscribe changed it.
func (tx *Tx) EndGoneSession(ctx context.Context, t sdd.TenantID, id int64, session string) (bool, error) {
	n, err := tx.exec(ctx, `UPDATE subscriptions SET state = 'ended', last_error = 'the session has ended', updated_at = {now}
		WHERE tenant_id = ? AND id = ? AND state = 'active' AND session = ?`, t, id, session)
	return n == 1, err
}

// FailSubscription marks the subscription with id failed with msg unless it has ended.
func (tx *Tx) FailSubscription(ctx context.Context, t sdd.TenantID, id int64, msg string) error {
	_, err := tx.exec(ctx, `UPDATE subscriptions SET state = 'failed', last_error = ?, updated_at = {now}
		WHERE tenant_id = ? AND id = ? AND state <> 'ended'`, msg, t, id)
	return err
}

// FailSessionless marks the active subscription with id failed with msg when it
// holds no session.
func (tx *Tx) FailSessionless(ctx context.Context, t sdd.TenantID, id int64, msg string) error {
	_, err := tx.exec(ctx, `UPDATE subscriptions SET state = 'failed', last_error = ?, updated_at = {now}
		WHERE tenant_id = ? AND id = ? AND state = 'active' AND session = ''`, msg, t, id)
	return err
}

// DueSubscriptions returns the active subscriptions whose next attempt is at or
// before nowMS (unix milliseconds), oldest first.
func (tx *Tx) DueSubscriptions(ctx context.Context, t sdd.TenantID, nowMS int64) ([]sdd.Subscription, error) {
	return collect(ctx, tx, scanSubscription, subscriptionSelect+` AND u.state = 'active' AND u.next_attempt_at <= ? ORDER BY u.id`, t, nowMS)
}

// AdvanceCursor moves the cursor from old to to when it still is old and no
// batch is pending.
func (tx *Tx) AdvanceCursor(ctx context.Context, t sdd.TenantID, id, old, to int64) (bool, error) {
	n, err := tx.exec(ctx, `UPDATE subscriptions SET cursor = ?, updated_at = {now}
		WHERE tenant_id = ? AND id = ? AND state = 'active' AND cursor = ? AND pending_from = 0`, to, t, id, old)
	return n == 1, err
}

// StartBatch records the events after old up to to as the pending batch when
// the cursor still is old and no batch is pending; of two callers only one wins.
func (tx *Tx) StartBatch(ctx context.Context, t sdd.TenantID, id, old, to int64) (bool, error) {
	n, err := tx.exec(ctx, `UPDATE subscriptions SET pending_from = ?, pending_to = ?, updated_at = {now}
		WHERE tenant_id = ? AND id = ? AND state = 'active' AND cursor = ? AND pending_from = 0`, old+1, to, t, id, old)
	return n == 1, err
}

// FinishBatch moves the cursor and woke_to to to and clears the batch and the backoff when
// the pending batch still ends at to. The session becomes newSession only when
// the row still holds readSession, so a later subscribe keeps its session.
func (tx *Tx) FinishBatch(ctx context.Context, t sdd.TenantID, id, to int64, readSession, newSession string) (bool, error) {
	n, err := tx.exec(ctx, `UPDATE subscriptions SET cursor = ?, woke_to = ?, pending_from = 0, pending_to = 0, attempts = 0, next_attempt_at = 0,
		last_error = '', last_delivered_at = {now}, updated_at = {now}, session = CASE WHEN session = ? THEN ? ELSE session END
		WHERE tenant_id = ? AND id = ? AND pending_to = ?`, to, to, readSession, newSession, t, id, to)
	return n == 1, err
}

// BackOff counts a failed attempt: the error is kept and the next attempt is at until (unix milliseconds).
func (tx *Tx) BackOff(ctx context.Context, t sdd.TenantID, id int64, msg string, untilMS int64) error {
	_, err := tx.exec(ctx, `UPDATE subscriptions SET attempts = attempts + 1, last_error = ?, next_attempt_at = ?, updated_at = {now}
		WHERE tenant_id = ? AND id = ? AND state = 'active'`, msg, untilMS, t, id)
	return err
}
