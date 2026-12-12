package engine

import (
	"context"
	"fmt"
	"strconv"

	"github.com/szymonrychu/any-sdd/internal/sdd"
	"github.com/szymonrychu/any-sdd/internal/store"
)

// AddCard adds a card to the tree of in.Kind and in.Topic. The first card
// without a parent becomes the root; a second one is sdd.ErrInvalid. A
// position past the end appends.
func (e *Engine) AddCard(ctx context.Context, p sdd.Principal, ref string, in sdd.CardInput) (c sdd.Card, err error) {
	if err = e.allow(p, sdd.RoleWrite); err != nil {
		return c, err
	}
	if err = in.Validate(); err != nil {
		return c, err
	}
	key := sdd.CardKey{Kind: in.Kind, Topic: in.Topic}
	err = e.write(ctx, p, sdd.RoleWrite, func(tx *store.Tx) error {
		s, err := writableSpec(ctx, tx, p.TenantID, ref)
		if err != nil {
			return err
		}
		cards, err := tx.ListCards(ctx, p.TenantID, s.ID, key)
		if err != nil {
			return err
		}
		if in.Parent == 0 && len(cards) > 0 {
			return fmt.Errorf("%w: the tree already has a root; add under a parent", sdd.ErrInvalid)
		}
		if in.Parent != 0 && !hasCard(cards, in.Parent) {
			return fmt.Errorf("%w: parent %d is not in this tree", sdd.ErrInvalid, in.Parent)
		}
		in.Position = min(in.Position, len(children(cards, in.Parent, 0)))
		if err := tx.ShiftCards(ctx, p.TenantID, s.ID, key, in.Parent, in.Position, 1); err != nil {
			return err
		}
		if c, err = tx.InsertCard(ctx, p.TenantID, s.ID, in, p.Subject); err != nil {
			return err
		}
		return cardEvent(ctx, tx, p, s, "add", c)
	})
	return c, err
}

// UpdateCard changes the title or body of a card.
func (e *Engine) UpdateCard(ctx context.Context, p sdd.Principal, ref string, id int, patch sdd.CardPatch) (c sdd.Card, err error) {
	if err = e.allow(p, sdd.RoleWrite); err != nil {
		return c, err
	}
	if err = patch.Validate(); err != nil {
		return c, err
	}
	err = e.write(ctx, p, sdd.RoleWrite, func(tx *store.Tx) error {
		s, _, err := cardOf(ctx, tx, p.TenantID, ref, id)
		if err != nil {
			return err
		}
		if err := tx.UpdateCardFields(ctx, p.TenantID, id, patch); err != nil {
			return err
		}
		if c, err = tx.GetCard(ctx, p.TenantID, id); err != nil {
			return err
		}
		return cardEvent(ctx, tx, p, s, "update", c)
	})
	return c, err
}

// MoveCard moves a card and its branch under parent at position (past the
// end appends). The root cannot move and gets no sibling; parent must be in
// the same tree (sdd.ErrInvalid) and outside the moved branch (sdd.ErrConflict).
func (e *Engine) MoveCard(ctx context.Context, p sdd.Principal, ref string, id, parent, position int) (c sdd.Card, err error) {
	if err = e.allow(p, sdd.RoleWrite); err != nil {
		return c, err
	}
	if position < 0 {
		return c, fmt.Errorf("%w: position must not be negative", sdd.ErrInvalid)
	}
	err = e.write(ctx, p, sdd.RoleWrite, func(tx *store.Tx) error {
		s, old, err := cardOf(ctx, tx, p.TenantID, ref, id)
		if err != nil {
			return err
		}
		if old.Parent == 0 || parent == 0 {
			return fmt.Errorf("%w: the root cannot move or get a sibling", sdd.ErrInvalid)
		}
		key := sdd.CardKey{Kind: old.Kind, Topic: old.Topic}
		cards, err := tx.ListCards(ctx, p.TenantID, s.ID, key)
		if err != nil {
			return err
		}
		if !hasCard(cards, parent) {
			return fmt.Errorf("%w: parent %d is not in this tree", sdd.ErrInvalid, parent)
		}
		for _, b := range branch(cards, id) {
			if b == parent {
				return fmt.Errorf("%w: card %d cannot move under its own branch", sdd.ErrConflict, id)
			}
		}
		if err := tx.ShiftCards(ctx, p.TenantID, s.ID, key, old.Parent, old.Position+1, -1); err != nil {
			return err
		}
		position = min(position, len(children(cards, parent, id)))
		if err := tx.ShiftCards(ctx, p.TenantID, s.ID, key, parent, position, 1); err != nil {
			return err
		}
		if err := tx.SetCardPlace(ctx, p.TenantID, id, parent, position); err != nil {
			return err
		}
		if c, err = tx.GetCard(ctx, p.TenantID, id); err != nil {
			return err
		}
		return cardEvent(ctx, tx, p, s, "move", c)
	})
	return c, err
}

// DeleteCard removes a card and its whole branch.
func (e *Engine) DeleteCard(ctx context.Context, p sdd.Principal, ref string, id int) error {
	return e.write(ctx, p, sdd.RoleWrite, func(tx *store.Tx) error {
		s, c, err := cardOf(ctx, tx, p.TenantID, ref, id)
		if err != nil {
			return err
		}
		key := sdd.CardKey{Kind: c.Kind, Topic: c.Topic}
		cards, err := tx.ListCards(ctx, p.TenantID, s.ID, key)
		if err != nil {
			return err
		}
		if _, err := tx.DeleteCards(ctx, p.TenantID, branch(cards, id)); err != nil {
			return err
		}
		if err := tx.ShiftCards(ctx, p.TenantID, s.ID, key, c.Parent, c.Position+1, -1); err != nil {
			return err
		}
		return cardEvent(ctx, tx, p, s, "delete", c)
	})
}

// Outline returns the tree of key nested from its root; an empty tree has no nodes.
func (e *Engine) Outline(ctx context.Context, p sdd.Principal, ref string, key sdd.CardKey) (out []sdd.OutlineNode, err error) {
	if err = e.allow(p, sdd.RoleRead); err != nil {
		return nil, err
	}
	if err = key.Validate(); err != nil {
		return nil, err
	}
	err = e.read(ctx, p, sdd.RoleRead, func(tx *store.Tx) error {
		s, err := spec(ctx, tx, p.TenantID, ref)
		if err != nil {
			return err
		}
		cards, err := tx.ListCards(ctx, p.TenantID, s.ID, key)
		if err != nil {
			return err
		}
		out = nest(cards, 0)
		return nil
	})
	return out, err
}

func writableSpec(ctx context.Context, tx *store.Tx, t sdd.TenantID, ref string) (sdd.Spec, error) {
	s, err := spec(ctx, tx, t, ref)
	if err != nil {
		return s, err
	}
	return s, writable(s)
}

// cardOf resolves a writable spec and one of its cards; a card of another
// spec is sdd.ErrNotFound.
func cardOf(ctx context.Context, tx *store.Tx, t sdd.TenantID, ref string, id int) (sdd.Spec, sdd.Card, error) {
	s, err := writableSpec(ctx, tx, t, ref)
	if err != nil {
		return s, sdd.Card{}, err
	}
	c, err := tx.GetCard(ctx, t, id)
	if err == nil && c.Spec != s.Name {
		err = fmt.Errorf("%w: card %d is not in spec %s", sdd.ErrNotFound, id, s.Name)
	}
	return s, c, err
}

func cardEvent(ctx context.Context, tx *store.Tx, p sdd.Principal, s sdd.Spec, op string, c sdd.Card) error {
	return event(ctx, tx, p, s, sdd.EvCardChanged, map[string]string{
		"op": op, "card": strconv.Itoa(c.ID), "kind": string(c.Kind), "topic": c.Topic,
	})
}

func hasCard(cards []sdd.Card, id int) bool {
	for _, c := range cards {
		if c.ID == id {
			return true
		}
	}
	return false
}

// children returns the ids of the children of parent, leaving out skip.
func children(cards []sdd.Card, parent, skip int) []int {
	var out []int
	for _, c := range cards {
		if c.Parent == parent && c.ID != skip {
			out = append(out, c.ID)
		}
	}
	return out
}

// branch returns id and the ids of all its descendants.
func branch(cards []sdd.Card, id int) []int {
	out := []int{id}
	for i := 0; i < len(out); i++ {
		out = append(out, children(cards, out[i], 0)...)
	}
	return out
}

// nest builds the children of parent in position order (cards come ordered).
func nest(cards []sdd.Card, parent int) []sdd.OutlineNode {
	var out []sdd.OutlineNode
	for _, c := range cards {
		if c.Parent == parent {
			out = append(out, sdd.OutlineNode{Card: c, Children: nest(cards, c.ID)})
		}
	}
	return out
}
