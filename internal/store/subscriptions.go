package store

import (
	"context"

	"github.com/szymonrychu/any-sdd/internal/sdd"
)

const subscriptionSelect = `SELECT u.id, s.name, u.agent, u.session, u.level, u.state, u.cursor, u.pending_from, u.pending_to,
	u.last_delivered_at, u.last_error, u.created_by, u.created_at
	FROM subscriptions u JOIN specs s ON s.tenant_id = u.tenant_id AND s.id = u.spec_id WHERE u.tenant_id = ?`

func scanSubscription(r scanner) (sdd.Subscription, error) {
	var u sdd.Subscription
	err := r.Scan(&u.ID, &u.Spec, &u.Agent, &u.Session, &u.Level, &u.State, &u.Cursor, &u.PendingFrom, &u.PendingTo,
		nullTS{&u.LastDeliveredAt}, &u.LastError, &u.CreatedBy, ts{&u.CreatedAt})
	return u, err
}

// SpecLastSeq is the seq of the spec's newest event, 0 when it has none.
func (tx *Tx) SpecLastSeq(ctx context.Context, t sdd.TenantID, spec sdd.SpecID) (int64, error) {
	var seq int64
	err := tx.row(ctx, `SELECT COALESCE(MAX(seq), 0) FROM events WHERE tenant_id = ? AND spec_id = ?`, t, spec).Scan(&seq)
	return seq, err
}

// UpsertSubscription creates the subscription of (spec, agent) at cursor, or
// reuses it: the session and level are replaced, the state is active again, the
// error and the backoff are cleared, and the cursor and any pending batch stay
// unless the subscription had ended, which starts it afresh at cursor.
func (tx *Tx) UpsertSubscription(ctx context.Context, t sdd.TenantID, spec sdd.SpecID, agent, session string, level int, cursor int64, by string) (sdd.Subscription, error) {
	var id int64
	err := tx.row(ctx, `INSERT INTO subscriptions (tenant_id, spec_id, agent, session, level, cursor, created_by) VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (tenant_id, spec_id, agent) DO UPDATE SET session = excluded.session, level = excluded.level,
		cursor = CASE WHEN subscriptions.state = 'ended' THEN excluded.cursor ELSE subscriptions.cursor END,
		pending_from = CASE WHEN subscriptions.state = 'ended' THEN 0 ELSE subscriptions.pending_from END,
		pending_to = CASE WHEN subscriptions.state = 'ended' THEN 0 ELSE subscriptions.pending_to END,
		state = 'active', last_error = '', attempts = 0, next_attempt_at = 0, updated_at = {now} RETURNING id`,
		t, spec, agent, session, level, cursor, by).Scan(&id)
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

// FailSubscription marks the subscription with id failed with msg.
func (tx *Tx) FailSubscription(ctx context.Context, t sdd.TenantID, id int64, msg string) error {
	_, err := tx.exec(ctx, `UPDATE subscriptions SET state = 'failed', last_error = ?, updated_at = {now} WHERE tenant_id = ? AND id = ?`, msg, t, id)
	return err
}
