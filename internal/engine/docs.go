package engine

import (
	"context"
	"fmt"
	"strconv"

	"github.com/szymonrychu/any-sdd/internal/sdd"
	"github.com/szymonrychu/any-sdd/internal/store"
)

// PutDoc stores the next version of a document; an archived spec is sdd.ErrConflict.
// The plan is authored through cards, so kind plan is sdd.ErrInvalid.
func (e *Engine) PutDoc(ctx context.Context, p sdd.Principal, ref string, in sdd.DocInput) (d sdd.Document, err error) {
	if err = e.allow(p, sdd.RoleWrite); err != nil {
		return d, err
	}
	if err = in.Validate(); err != nil {
		return d, err
	}
	if in.Kind == sdd.DocPlan {
		return d, fmt.Errorf("%w: plan is authored through cards; use outline_publish", sdd.ErrInvalid)
	}
	err = e.write(ctx, p, sdd.RoleWrite, func(tx *store.Tx) error {
		s, err := spec(ctx, tx, p.TenantID, ref)
		if err != nil {
			return err
		}
		if err := writable(s); err != nil {
			return err
		}
		d, err = putDoc(ctx, tx, p, s, in)
		return err
	})
	return d, err
}

// putDoc stores the next version of a validated document and records doc_put.
func putDoc(ctx context.Context, tx *store.Tx, p sdd.Principal, s sdd.Spec, in sdd.DocInput) (sdd.Document, error) {
	d, err := tx.InsertDoc(ctx, p.TenantID, s.ID, in, p.Subject)
	if err != nil {
		return d, err
	}
	return d, event(ctx, tx, p, s, sdd.EvDocPut, map[string]string{"kind": string(in.Kind), "version": strconv.Itoa(d.Version)})
}

// GetDoc returns one version of a document, the latest for version 0.
func (e *Engine) GetDoc(ctx context.Context, p sdd.Principal, ref string, kind sdd.DocKind, version int) (d sdd.Document, err error) {
	err = e.read(ctx, p, sdd.RoleRead, func(tx *store.Tx) error {
		s, err := spec(ctx, tx, p.TenantID, ref)
		if err != nil {
			return err
		}
		d, err = tx.GetDoc(ctx, p.TenantID, s.ID, kind, version)
		return err
	})
	return d, err
}

// ListDocs lists every version of a document kind, newest first.
func (e *Engine) ListDocs(ctx context.Context, p sdd.Principal, ref string, kind sdd.DocKind) (out []sdd.DocMeta, err error) {
	err = e.read(ctx, p, sdd.RoleRead, func(tx *store.Tx) error {
		s, err := spec(ctx, tx, p.TenantID, ref)
		if err != nil {
			return err
		}
		out, err = tx.ListDocs(ctx, p.TenantID, s.ID, kind)
		return err
	})
	return out, err
}
