package engine

import (
	"context"
	"fmt"
	"strconv"

	"github.com/szymonrychu/any-sdd/internal/sdd"
	"github.com/szymonrychu/any-sdd/internal/store"
)

// PutDoc stores the next version of a document; an archived spec is sdd.ErrConflict.
func (e *Engine) PutDoc(ctx context.Context, p sdd.Principal, ref string, in sdd.DocInput) (d sdd.Document, err error) {
	if err = e.allow(p, sdd.RoleWrite); err != nil {
		return d, err
	}
	if err = in.Validate(); err != nil {
		return d, err
	}
	err = e.write(ctx, p, sdd.RoleWrite, func(tx *store.Tx) error {
		s, err := spec(ctx, tx, p.TenantID, ref)
		if err != nil {
			return err
		}
		if s.Status == sdd.SpecArchived {
			return fmt.Errorf("%w: spec %s is archived", sdd.ErrConflict, s.Name)
		}
		if d, err = tx.InsertDoc(ctx, p.TenantID, s.ID, in, p.Subject); err != nil {
			return err
		}
		return event(ctx, tx, p, s, sdd.EvDocPut, map[string]string{"kind": string(in.Kind), "version": strconv.Itoa(d.Version)})
	})
	return d, err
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
