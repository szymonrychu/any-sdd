package web

import (
	"fmt"
	"net/http"

	"github.com/szymonrychu/any-sdd/internal/sdd"
)

// spot is where a card sits: its parent (nil for the root), the parent's own
// parent and its siblings with the card's index among them.
type spot struct {
	parent, grand *sdd.OutlineNode
	sibs          []sdd.OutlineNode
	idx           int
}

func locate(roots []sdd.OutlineNode, parent, grand *sdd.OutlineNode, id int) (spot, bool) {
	for i, n := range roots {
		if n.ID == id {
			return spot{parent, grand, roots, i}, true
		}
		if s, ok := locate(n.Children, &roots[i], parent, id); ok {
			return s, true
		}
	}
	return spot{}, false
}

// cardOpPage runs cardOp and shows a refused operation (a cycle, an invalid
// place) with the service's own message.
func (h *handler) cardOpPage(p sdd.Principal, w http.ResponseWriter, r *http.Request) error {
	err := h.cardOp(p, w, r)
	if code, msg, ok := formError(err); ok {
		h.render(w, r, code, "error.html", map[string]any{"Title": "Card operation refused", "Subject": p.Subject, "Message": msg})
		return nil
	}
	return err
}

// cardOp runs one button of the outline page (add-child, add-sibling, edit,
// up, down, indent, outdent, split, join, delete, add-root) or a drag and drop
// move (parent and position fields) and redirects back to the page with the
// resulting card active.
func (h *handler) cardOp(p sdd.Principal, w http.ResponseWriter, r *http.Request) error {
	key, err := treeKey(r)
	if err != nil {
		return err
	}
	ctx, svc, spec := r.Context(), h.o.Service, r.PathValue("spec")
	id, zoom, title := intParam(r, "id"), intParam(r, "zoom"), r.PostFormValue("title")
	tree, err := svc.Outline(ctx, p, spec, key)
	if err != nil {
		return err
	}
	at, ok := locate(tree, nil, nil, id)
	if !ok && r.PathValue("op") != "add-root" {
		return fmt.Errorf("%w: card %d is not in this tree", sdd.ErrNotFound, id)
	}
	add := func(parent, pos int) (sdd.Card, error) {
		return svc.AddCard(ctx, p, spec, sdd.CardInput{Kind: key.Kind, Topic: key.Topic, Parent: parent, Position: pos, Title: title, Body: r.PostFormValue("body")})
	}
	var c sdd.Card
	next := id
	switch op := r.PathValue("op"); op {
	case "add-root":
		c, err = add(0, 0)
	case "add-child":
		c, err = add(id, 1<<30)
	case "add-sibling":
		if at.parent == nil {
			return fmt.Errorf("%w: the root has no sibling", sdd.ErrInvalid)
		}
		c, err = add(at.parent.ID, at.idx+1)
	case "edit":
		body := r.PostFormValue("body")
		c, err = svc.UpdateCard(ctx, p, spec, id, sdd.CardPatch{Title: &title, Body: &body})
	case "up", "down", "indent", "outdent", "move":
		if at.parent == nil {
			return fmt.Errorf("%w: the root cannot move", sdd.ErrInvalid)
		}
		parent, pos := at.parent.ID, at.idx
		switch op {
		case "up":
			pos--
		case "down":
			pos++
		case "indent":
			if at.idx == 0 {
				return fmt.Errorf("%w: no previous sibling to indent under", sdd.ErrInvalid)
			}
			prev := at.sibs[at.idx-1]
			parent, pos = prev.ID, len(prev.Children)
		case "move":
			parent, pos = intParam(r, "parent"), intParam(r, "position")
		case "outdent":
			if at.grand == nil {
				return fmt.Errorf("%w: already at the first level", sdd.ErrInvalid)
			}
			parent, pos = at.grand.ID, indexOf(at.grand.Children, at.parent.ID)+1
		}
		if pos < 0 || pos >= len(at.sibs) && parent == at.parent.ID {
			return fmt.Errorf("%w: cannot move %s", sdd.ErrInvalid, op)
		}
		c, err = svc.MoveCard(ctx, p, spec, id, parent, pos)
	case "split":
		c, err = svc.SplitCard(ctx, p, spec, id, intParam(r, "at"), title)
	case "join":
		c, err = svc.JoinCard(ctx, p, spec, id)
	case "delete":
		err = svc.DeleteCard(ctx, p, spec, id)
		next = 0
		if at.parent != nil {
			next = at.parent.ID
		}
		if id == zoom {
			zoom = 0
		}
	default:
		return sdd.ErrNotFound
	}
	if err != nil {
		return err
	}
	switch op := r.PathValue("op"); op {
	case "add-root", "add-child", "add-sibling", "join":
		next = c.ID
	}
	http.Redirect(w, r, specURL(spec)+"/outline/"+string(key.Kind)+outlineQuery(key, next, zoom), http.StatusSeeOther)
	return nil
}

func indexOf(ns []sdd.OutlineNode, id int) int {
	for i, n := range ns {
		if n.ID == id {
			return i
		}
	}
	return -1
}
