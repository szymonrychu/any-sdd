package web

import (
	"net/http"
	"slices"
	"strconv"

	"github.com/szymonrychu/any-sdd/internal/sdd"
)

// fillTreeHint sets where a follow-up hangs (the parent option) and, when it
// is locked, what unlocks it: the nearest ancestor that can be answered now
// (a locked parent waits for one higher up) and its option on the way down.
func fillTreeHint(v *decisionView, d sdd.Decision, byID map[int64]sdd.Decision) {
	parent, ok := byID[d.Parent]
	if d.Parent == 0 || !ok {
		return
	}
	v.ParentOpt = parent.OptionText(d.ParentOption)
	v.FollowUp = sdd.FollowUpLine(d, byID)
	if !d.Locked {
		return
	}
	below, blocker := d, parent
	for hops := 0; blocker.Locked && !blocker.Retired() && hops < len(byID); hops++ {
		up, ok := byID[blocker.Parent]
		if blocker.Parent == 0 || !ok {
			break
		}
		below, blocker = blocker, up
	}
	id := strconv.FormatInt(blocker.ID, 10)
	if blocker.Retired() {
		v.Unlocks = "Stays locked: decision " + id + " was replaced or withdrawn"
		return
	}
	v.Unlocks = "Unlocks when decision " + id + " is answered"
	if o := blocker.OptionText(below.ParentOption); o != "" {
		v.Unlocks += ": " + o
	}
}

// decisionForest is the decisions of a spec as the tree pages show them.
type decisionForest struct {
	Roots   []*decisionView
	Retired []*decisionView
	Open    int
	order   []*decisionView // preorder
}

// newForest puts the decisions in tree order: roots by id, each followed by
// its follow-ups grouped by the parent option they hang under (options
// order, then id), to any depth. A follow-up whose parent is retired or
// unknown is shown as a root. Retired decisions are kept apart.
func newForest(ds []sdd.Decision, canChange bool) *decisionForest {
	byID := sdd.DecisionsByID(ds)
	slices.SortFunc(ds, func(a, b sdd.Decision) int { return int(a.ID - b.ID) })
	f := &decisionForest{}
	views := map[int64]*decisionView{}
	kids := map[int64][]sdd.Decision{}
	for _, d := range ds {
		v := newDecisionView(d, canChange, byID)
		if d.Retired() {
			f.Retired = append(f.Retired, v)
			continue
		}
		_, v.Replaces, _ = sdd.ResolveDecision(byID, d.ID)
		views[d.ID] = v
		if p, ok := byID[d.Parent]; ok && d.Parent != 0 && !p.Retired() {
			kids[d.Parent] = append(kids[d.Parent], d)
		} else {
			f.Roots = append(f.Roots, v)
		}
	}
	var place func(v *decisionView, level int)
	place = func(v *decisionView, level int) {
		v.Level = level
		f.order = append(f.order, v)
		if v.Open {
			f.Open++
		}
		parent := byID[v.ID]
		pos := func(d sdd.Decision) int {
			if i := slices.Index(parent.OptionIDs, d.ParentOption); i >= 0 {
				return i
			}
			return len(parent.Options)
		}
		ks := kids[v.ID]
		slices.SortStableFunc(ks, func(a, b sdd.Decision) int { return pos(a) - pos(b) })
		for _, k := range ks {
			v.Kids = append(v.Kids, views[k.ID])
			place(views[k.ID], level+1)
		}
	}
	for _, r := range f.Roots {
		place(r, 1)
	}
	return f
}

func (f *decisionForest) find(id int64) *decisionView {
	if id == 0 {
		return nil
	}
	for _, v := range f.order {
		if v.ID == id {
			return v
		}
	}
	return nil
}

// ancestors lists the decisions above v, root first.
func (f *decisionForest) ancestors(v *decisionView) []*decisionView {
	var out []*decisionView
	for p := f.find(v.Parent); p != nil && len(out) < len(f.order); p = f.find(p.Parent) {
		out = append([]*decisionView{p}, out...)
	}
	return out
}

// firstOpen is the first open decision in tree order after index from (-1 for
// the start), nil when there is none.
func (f *decisionForest) firstOpen(from int) *decisionView {
	for _, v := range f.order[from+1:] {
		if v.Open {
			return v
		}
	}
	return nil
}

// decisionStep is the step-through page: one decision at a time, in tree
// order. d shows that decision; after shows the first open one after it in
// tree order (a follow-up the answer unlocked comes first), wrapping to the
// start; neither shows the first open one.
func (h *handler) decisionStep(p sdd.Principal, w http.ResponseWriter, r *http.Request) error {
	v, err := h.o.Service.GetSpec(r.Context(), p, r.PathValue("spec"))
	if err != nil {
		return err
	}
	ds, err := h.o.Service.ListDecisions(r.Context(), p, sdd.DecisionFilter{Spec: v.Spec.Name})
	if err != nil {
		return err
	}
	f := newForest(ds, canChangeAnswers(v.Spec.Status))
	base := specURL(v.Spec.Name)
	data := map[string]any{"Title": "Decisions of " + v.Spec.Name, "Subject": p.Subject, "Spec": v.Spec, "Open": f.Open, "Tree": base + "/approvals"}
	var cur *decisionView
	q := r.URL.Query()
	switch {
	case q.Get("d") != "":
		id, perr := strconv.ParseInt(q.Get("d"), 10, 64)
		if cur = f.find(id); perr != nil || cur == nil {
			return sdd.NotFound("decision %q in spec %s", q.Get("d"), v.Spec.Name)
		}
	case q.Get("after") != "":
		id, _ := strconv.ParseInt(q.Get("after"), 10, 64)
		from := -1
		if a := f.find(id); a != nil {
			from = slices.Index(f.order, a)
		}
		if cur = f.firstOpen(from); cur == nil {
			cur = f.firstOpen(-1)
		}
	default:
		cur = f.firstOpen(-1)
	}
	var locked []*decisionView
	for _, d := range f.order {
		if d.Locked {
			locked = append(locked, d)
		}
	}
	data["Locked"] = locked
	if cur != nil {
		i := slices.Index(f.order, cur)
		step := func(d *decisionView) string { return base + "/decisions/step?d=" + strconv.FormatInt(d.ID, 10) }
		for j := i - 1; j >= 0; j-- {
			if !f.order[j].Locked {
				data["Prev"] = step(f.order[j])
				break
			}
		}
		for j := i + 1; j < len(f.order); j++ {
			if !f.order[j].Locked {
				data["Next"] = step(f.order[j])
				break
			}
		}
		if o := f.firstOpen(i); o != nil {
			data["Skip"] = step(o)
		}
		data["Current"] = cur
		data["Crumbs"] = f.ancestors(cur)
		data["Back"] = base + "/decisions/step?after=" + strconv.FormatInt(cur.ID, 10)
		data["Tree"] = base + "/approvals#decision-" + strconv.FormatInt(cur.ID, 10)
	}
	h.render(w, r, http.StatusOK, "decisionstep.html", data)
	return nil
}
