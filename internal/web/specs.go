package web

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"

	"github.com/szymonrychu/any-sdd/internal/sdd"
)

// registerSpecs adds the spec pages.
func registerSpecs(page pageRegistrar) {
	page("GET /specs", (*handler).specList)
	page("GET /specs/{spec}", (*handler).specPage)
}

func specURL(name string) string { return "/specs/" + url.PathEscape(name) }

func docURL(spec string, kind sdd.DocKind, version int) string {
	return specURL(spec) + "/docs/" + url.PathEscape(string(kind)) + "?version=" + strconv.Itoa(version)
}

var specStatuses = []sdd.SpecStatus{sdd.SpecDraft, sdd.SpecReview, sdd.SpecApproved, sdd.SpecInProgress, sdd.SpecDone, sdd.SpecArchived}

func (h *handler) specList(p sdd.Principal, w http.ResponseWriter, r *http.Request) error {
	q := r.URL.Query()
	f := sdd.SpecFilter{Status: sdd.SpecStatus(q.Get("status")), Label: q.Get("label")}
	specs, err := h.o.Service.ListSpecs(r.Context(), p, f)
	if err != nil {
		return err
	}
	type row struct {
		Spec     sdd.Spec
		Progress sdd.Progress
	}
	rows := make([]row, 0, len(specs))
	for _, s := range specs {
		v, err := h.o.Service.GetSpec(r.Context(), p, s.Name)
		if errors.Is(err, sdd.ErrNotFound) {
			continue // deleted since the list was read
		}
		if err != nil {
			return err
		}
		rows = append(rows, row{s, v.Progress})
	}
	name := "specs.html"
	if isHTMX(r) {
		name = "specrows"
	}
	h.render(w, r, http.StatusOK, name, map[string]any{
		"Title": "Specs", "Subject": p.Subject, "Specs": rows,
		"Status": string(f.Status), "Label": f.Label, "Statuses": specStatuses,
	})
	return nil
}

func (h *handler) specPage(p sdd.Principal, w http.ResponseWriter, r *http.Request) error {
	v, err := h.o.Service.GetSpec(r.Context(), p, r.PathValue("spec"))
	if err != nil {
		return err
	}
	h.render(w, r, http.StatusOK, "spec.html", map[string]any{"Title": v.Spec.Name, "Subject": p.Subject, "View": v})
	return nil
}
