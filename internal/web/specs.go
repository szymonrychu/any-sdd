package web

import (
	"cmp"
	"context"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/szymonrychu/any-sdd/internal/sdd"
)

// registerSpecs adds the spec pages.
func registerSpecs(page pageRegistrar) {
	page("GET /specs", (*handler).specList)
	page("GET /specs/{spec}", (*handler).specPage)
}

func specURL(name string) string { return "/specs/" + url.PathEscape(name) }

// docURL is the Document view of one published version of a tree.
func docURL(spec string, m sdd.DocMeta) string {
	return specURL(spec) + "/outline/" + url.PathEscape(string(m.Kind)) + "/doc" + versionQuery(m.Topic, m.Version)
}

// versionQuery is the query that selects a published version of a tree.
func versionQuery(topic string, version int) string {
	q := "?version=" + strconv.Itoa(version)
	if topic != "" {
		q += "&topic=" + url.QueryEscape(topic)
	}
	return q
}

var specStatuses = []sdd.SpecStatus{sdd.SpecDraft, sdd.SpecReview, sdd.SpecApproved, sdd.SpecInProgress, sdd.SpecDone, sdd.SpecArchived}

// defaultSpecStatuses is the spec list filter with no status chosen: work
// that is new or running, plus anything blocked; done and archived are hidden.
var defaultSpecStatuses = []string{string(sdd.SpecDraft), string(sdd.SpecReview), string(sdd.SpecApproved), string(sdd.SpecInProgress), blockedStatus}

// statusOpt is one checkbox of the spec list status filter.
type statusOpt struct {
	Value string
	On    bool
}

// specStatusFilter reads the multi-select status filter from the query: the
// chosen statuses (and "blocked"), or the default when none is given. A
// submitted form (filtered=1) with nothing checked means any status, which
// the returned empty set stands for.
func specStatusFilter(q url.Values) (sel map[string]bool, isDefault bool) {
	sel = map[string]bool{}
	for _, v := range q["status"] {
		if _, ok := statusShapes[v]; ok {
			sel[v] = true
		}
	}
	if len(sel) > 0 || q.Get("filtered") != "" {
		return sel, false
	}
	for _, v := range defaultSpecStatuses {
		sel[v] = true
	}
	return sel, true
}

// matchStatus reports whether s passes the status filter sel; blocked matches
// an unfinished spec waiting on a dependency, whatever its status.
func matchStatus(sel map[string]bool, s sdd.Spec) bool {
	return len(sel) == 0 || sel[string(s.Status)] || (sel[blockedStatus] && specBlocked(s))
}

var sortKeys = []string{"id", "name", "title", "status", "created", "updated", "progress", "priority"}

// specSort validates a sort key and direction (empty direction means desc
// when the key is also empty, else asc; an empty key means id).
func specSort(key, dir string) (string, bool, error) {
	if key == "" {
		key = "id"
		if dir == "" {
			dir = "desc"
		}
	}
	if dir == "" {
		dir = "asc"
	}
	if !slices.Contains(sortKeys, key) || (dir != "asc" && dir != "desc") {
		return "", false, badInput("unknown sort %q %q", key, dir)
	}
	return key, dir == "desc", nil
}

const sortCookie = "sdd_sort"

// requestSort is the list order of a request: the sort parameter (remembered
// in a cookie), else a valid remembered choice, else ID descending.
func requestSort(w http.ResponseWriter, r *http.Request) (string, bool, error) {
	q := r.URL.Query()
	if q.Has("sort") || q.Has("dir") {
		key, desc, err := specSort(q.Get("sort"), q.Get("dir"))
		if err != nil {
			return "", false, err
		}
		dir := "asc"
		if desc {
			dir = "desc"
		}
		http.SetCookie(w, &http.Cookie{Name: sortCookie, Value: key + ":" + dir, Path: "/specs", HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: r.TLS != nil})
		return key, desc, nil
	}
	if c, err := r.Cookie(sortCookie); err == nil {
		if key, dir, ok := strings.Cut(c.Value, ":"); ok && dir != "" {
			if key, desc, err := specSort(key, dir); err == nil {
				return key, desc, nil
			}
		}
	}
	return specSort("", "")
}

// sortSpecs orders specs by key; ties fall back to ID, and a spec without
// progress sorts last in either direction.
func sortSpecs(specs []sdd.Spec, key string, desc bool) {
	cmpKey := func(a, b sdd.Spec) int {
		switch key {
		case "name":
			return strings.Compare(a.Name, b.Name)
		case "title":
			return strings.Compare(a.Title, b.Title)
		case "status":
			return cmp.Compare(slices.Index(specStatuses, a.Status), slices.Index(specStatuses, b.Status))
		case "created":
			return a.CreatedAt.Compare(b.CreatedAt)
		case "updated":
			return a.UpdatedAt.Compare(b.UpdatedAt)
		case "priority":
			return cmp.Compare(a.Priority, b.Priority)
		case "progress":
			if a.Progress == nil || b.Progress == nil {
				return 0
			}
			return cmp.Compare(a.Progress.Percent, b.Progress.Percent)
		}
		return cmp.Compare(a.ID, b.ID)
	}
	slices.SortStableFunc(specs, func(a, b sdd.Spec) int {
		if key == "progress" && (a.Progress == nil) != (b.Progress == nil) {
			if a.Progress == nil {
				return 1
			}
			return -1
		}
		c := cmpKey(a, b)
		if desc {
			c = -c
		}
		if c == 0 {
			c = cmp.Compare(a.ID, b.ID)
		}
		return c
	})
}

func (h *handler) specList(p sdd.Principal, w http.ResponseWriter, r *http.Request) error {
	q := r.URL.Query()
	sel, isDefault := specStatusFilter(q)
	key, desc, err := requestSort(w, r)
	if err != nil {
		return err
	}
	f := sdd.SpecFilter{Label: q.Get("label")}
	specs, err := h.o.Service.ListSpecs(r.Context(), p, f)
	if err != nil {
		return err
	}
	sortSpecs(specs, key, desc)
	type row struct {
		Spec     sdd.Spec
		Blocked  bool
		Progress sdd.Progress
	}
	rows := make([]row, 0, len(specs))
	for _, s := range specs {
		if !matchStatus(sel, s) {
			continue
		}
		var pr sdd.Progress
		if s.Progress != nil {
			pr = *s.Progress
		}
		rows = append(rows, row{s, specBlocked(s), pr})
	}
	opts := make([]statusOpt, 0, len(specStatuses)+1)
	for _, s := range specStatuses {
		opts = append(opts, statusOpt{string(s), sel[string(s)]})
	}
	opts = append(opts, statusOpt{blockedStatus, sel[blockedStatus]})
	name := "specs.html"
	if isHTMX(r) {
		name = "specrows"
	}
	h.render(w, r, http.StatusOK, name, map[string]any{
		"Title": "Specs", "Subject": p.Subject, "Specs": rows, "Hidden": len(specs) - len(rows),
		"StatusOpts": opts, "Default": isDefault, "Label": f.Label,
		"SortKeys": sortKeys, "Sort": key, "Desc": desc,
	})
	return nil
}

func (h *handler) specPage(p sdd.Principal, w http.ResponseWriter, r *http.Request) error {
	d, err := h.specPageData(p, r)
	if err != nil {
		return err
	}
	h.render(w, r, http.StatusOK, "spec.html", d)
	return nil
}

type specPage struct {
	View          sdd.SpecView `json:"view"`
	Docs          []docRow     `json:"docs"`
	Steps         []step       `json:"steps"`
	Actions       []action     `json:"actions"`
	OpenDecisions int          `json:"open_decisions"`
}

func (h *handler) buildSpecPage(ctx context.Context, p sdd.Principal, name string) (specPage, error) {
	v, err := h.o.Service.GetSpec(ctx, p, name)
	if err != nil {
		return specPage{}, err
	}
	v.Spec.Blocked = len(v.BlockedBy) > 0
	yes := true
	open, err := h.o.Service.ListDecisions(ctx, p, sdd.DecisionFilter{Spec: v.Spec.Name, Open: &yes})
	if err != nil {
		return specPage{}, err
	}
	return specPage{View: v, Docs: docRows(v), Steps: lifecycle(v.Spec.Status), Actions: lifecycleActions(v.Spec.Status), OpenDecisions: len(open)}, nil
}

func (h *handler) specPageData(p sdd.Principal, r *http.Request) (map[string]any, error) {
	d, err := h.buildSpecPage(r.Context(), p, r.PathValue("spec"))
	if err != nil {
		return nil, err
	}
	subs, err := h.o.Service.ListSubscriptions(r.Context(), p, d.View.Spec.Name)
	if err != nil {
		return nil, err
	}
	return map[string]any{"Title": d.View.Spec.Name, "Subject": p.Subject, "View": d.View, "Docs": d.Docs, "Steps": d.Steps, "Actions": d.Actions, "OpenDecisions": d.OpenDecisions, "Subscriptions": subs}, nil
}

// step is one status of the spec lifecycle stepper: Class is "past", "now" or empty.
type step struct {
	Status sdd.SpecStatus `json:"status"`
	Class  string         `json:"class"`
}

// lifecycle lists the main path of a spec with the current status marked; an
// archived spec is shown as its own last step.
func lifecycle(cur sdd.SpecStatus) []step {
	path := specStatuses
	if cur != sdd.SpecArchived {
		path = path[:len(path)-1]
	}
	now := slices.Index(path, cur)
	out := make([]step, len(path))
	for i, s := range path {
		out[i].Status = s
		switch {
		case i < now:
			out[i].Class = "past"
		case i == now:
			out[i].Class = "now"
		}
	}
	return out
}

// action is one button of the next-step bar on the spec page.
type action struct {
	Status sdd.SpecStatus `json:"status"`
	Label  string         `json:"label"`
	Class  string         `json:"class"`
}

var actionLabels = map[sdd.SpecStatus]string{
	sdd.SpecDraft: "Back to draft", sdd.SpecReview: "Move to review",
	sdd.SpecInProgress: "Start (in_progress)", sdd.SpecDone: "Mark done", sdd.SpecArchived: "Archive",
}

// lifecycleActions lists the manual transitions allowed from cur; archiving
// is secondary and going back to draft is plain.
func lifecycleActions(cur sdd.SpecStatus) []action {
	out := []action{}
	for _, t := range specStatuses {
		if sdd.SpecTransition(cur, t) != nil {
			continue
		}
		a := action{Status: t, Label: actionLabels[t], Class: "primary"}
		if t == sdd.SpecInProgress && cur == sdd.SpecDone {
			a.Label = "Reopen"
		}
		switch t {
		case sdd.SpecArchived:
			a.Class = "secondary"
		case sdd.SpecDraft:
			a.Class = ""
		}
		out = append(out, a)
	}
	return out
}
