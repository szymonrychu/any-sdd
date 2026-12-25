package store

import (
	"context"
	"time"

	"github.com/szymonrychu/any-sdd/internal/sdd"
)

// Origin is who made an imported row, and when, in its source system.
type Origin struct {
	By               string
	Created, Updated time.Time
}

func (o Origin) created() string { return o.Created.UTC().Format(sqliteTime) }
func (o Origin) updated() string { return o.Updated.UTC().Format(sqliteTime) }

// HasDocRef reports whether a version of kind (of any custom kind for a custom
// one) holds external_ref.
func (tx *Tx) HasDocRef(ctx context.Context, t sdd.TenantID, kind sdd.DocKind, ref string) (bool, error) {
	dt, err := tableOf(kind)
	if err != nil {
		return false, err
	}
	return tx.hasRef(ctx, t, dt.name, ref)
}

// HasCommentRef reports whether a comment holds external_ref.
func (tx *Tx) HasCommentRef(ctx context.Context, t sdd.TenantID, ref string) (bool, error) {
	return tx.hasRef(ctx, t, "comments", ref)
}

// HasDecisionRef reports whether a decision holds external_ref.
func (tx *Tx) HasDecisionRef(ctx context.Context, t sdd.TenantID, ref string) (bool, error) {
	return tx.hasRef(ctx, t, "decisions", ref)
}

// hasRef takes table from the callers above, never from input.
func (tx *Tx) hasRef(ctx context.Context, t sdd.TenantID, table, ref string) (bool, error) {
	var n int
	err := tx.row(ctx, `SELECT COUNT(*) FROM `+table+` WHERE tenant_id = ? AND external_ref = ?`, t, ref).Scan(&n)
	return n > 0, err
}

// SetSpecOrigin stamps an imported spec.
func (tx *Tx) SetSpecOrigin(ctx context.Context, t sdd.TenantID, id sdd.SpecID, o Origin) error {
	_, err := tx.exec(ctx, `UPDATE specs SET created_by = ?, created_at = ?, updated_at = ? WHERE tenant_id = ? AND id = ?`,
		o.By, o.created(), o.updated(), t, id)
	return err
}

// SetTaskOrigin stamps an imported task.
func (tx *Tx) SetTaskOrigin(ctx context.Context, t sdd.TenantID, id sdd.TaskID, o Origin) error {
	_, err := tx.exec(ctx, `UPDATE tasks SET created_by = ?, created_at = ?, updated_at = ? WHERE tenant_id = ? AND id = ?`,
		o.By, o.created(), o.updated(), t, id)
	return err
}

// SetDocOrigin stamps an imported document version and the card tree built
// from it.
func (tx *Tx) SetDocOrigin(ctx context.Context, t sdd.TenantID, id sdd.SpecID, d sdd.Document, ref string, o Origin) error {
	dt, err := tableOf(d.Kind)
	if err != nil {
		return err
	}
	q, args := `UPDATE `+dt.name+` SET created_by = ?, created_at = ?, external_ref = ? WHERE tenant_id = ? AND spec_id = ? AND version = ?`,
		[]any{o.By, o.created(), ref, t, id, d.Version}
	if dt.kind != "" {
		q, args = q+` AND kind = ?`, append(args, dt.kind)
	}
	if _, err := tx.exec(ctx, q, args...); err != nil {
		return err
	}
	_, err = tx.exec(ctx, `UPDATE cards SET created_by = ?, created_at = ?, updated_at = ? WHERE tenant_id = ? AND spec_id = ? AND kind = ? AND topic = ?`,
		o.By, o.created(), o.updated(), t, id, d.Kind, d.Topic)
	return err
}

// SetCommentOrigin stamps an imported comment.
func (tx *Tx) SetCommentOrigin(ctx context.Context, t sdd.TenantID, id int64, ref string, o Origin) error {
	_, err := tx.exec(ctx, `UPDATE comments SET created_by = ?, created_at = ?, external_ref = ? WHERE tenant_id = ? AND id = ?`,
		o.By, o.created(), ref, t, id)
	return err
}

// SetDecisionOrigin stamps an imported decision; decided, when not nil, says
// who took its answer and when.
func (tx *Tx) SetDecisionOrigin(ctx context.Context, t sdd.TenantID, id int64, ref string, o Origin, decided *Origin) error {
	if _, err := tx.exec(ctx, `UPDATE decisions SET created_by = ?, created_at = ?, external_ref = ? WHERE tenant_id = ? AND id = ?`,
		o.By, o.created(), ref, t, id); err != nil {
		return err
	}
	if decided == nil {
		return nil
	}
	_, err := tx.exec(ctx, `UPDATE decisions SET decided_by = ?, decided_at = ? WHERE tenant_id = ? AND id = ?`,
		decided.By, decided.created(), t, id)
	return err
}
