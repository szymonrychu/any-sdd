package web

import (
	"net/http"
	"strconv"

	"github.com/szymonrychu/any-sdd/internal/sdd"
)

func registerSubscriptions(page pageRegistrar) {
	page("POST /specs/{spec}/subscriptions/{id}/end", (*handler).subscriptionEnd)
}

func (h *handler) subscriptionEnd(p sdd.Principal, w http.ResponseWriter, r *http.Request) error {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		return sdd.ErrNotFound
	}
	v, err := h.o.Service.GetSpec(r.Context(), p, r.PathValue("spec"))
	if err != nil {
		return err
	}
	subs, err := h.o.Service.ListSubscriptions(r.Context(), p, v.Spec.Name)
	if err != nil {
		return err
	}
	found := false
	for _, u := range subs {
		found = found || u.ID == id
	}
	if !found {
		return sdd.NotFound("subscription %d in spec %s", id, v.Spec.Name)
	}
	if _, err := h.o.Service.EndSubscription(r.Context(), p, id); err != nil {
		return err
	}
	http.Redirect(w, r, back(r, specURL(v.Spec.Name)), http.StatusSeeOther)
	return nil
}
