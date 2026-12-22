package web

import (
	"html/template"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/szymonrychu/any-sdd/internal/sdd"
)

// registerDecisions adds answering a decision from a page.
func registerDecisions(page pageRegistrar) {
	page("POST /specs/{spec}/decisions/{id}", (*handler).decisionAnswer)
	page("GET /specs/{spec}/decisions/step", (*handler).decisionStep)
}

// optionView is one option of a decision block.
type optionView struct {
	Index               int
	Text                string
	Recommended, Chosen bool
}

// decisionView is a decision as a page shows it.
type decisionView struct {
	ID          int64
	Spec        string
	Task        *sdd.Ref
	Question    string
	Choices     []optionView
	Open        bool
	Locked      bool
	Parent      int64
	ParentOpt   string // text of the parent option this one hangs under
	FollowUp    string // "Follow-up of decision N (option)", "" for a root
	Unlocks     string // for a locked decision: what unlocks it
	CanChange   bool   // an answered decision may change: the spec is draft or review
	Level       int
	Kids        []*decisionView
	Withdrawn   bool
	ReplacedBy  int64
	Replaces    []int64
	ChosenText  string
	Answer      string
	InfoRequest string
	Note        string
	DecidedBy   string
	DecidedAt   *time.Time
}

// newDecisionView builds the view of d; byID (the decisions of its spec) gives
// its place in the tree.
func newDecisionView(d sdd.Decision, canChange bool, byID map[int64]sdd.Decision) *decisionView {
	v := &decisionView{ID: d.ID, Spec: d.Spec, Task: d.Task, Question: d.Question, Open: d.Open(), Locked: d.Locked, Parent: d.Parent, CanChange: canChange, Withdrawn: d.Withdrawn, ReplacedBy: d.ReplacedBy,
		Answer: d.Answer, InfoRequest: d.InfoRequest, ChosenText: d.Answer, Note: d.Note, DecidedBy: d.DecidedBy, DecidedAt: d.DecidedAt}
	for i, o := range d.Options {
		v.Choices = append(v.Choices, optionView{Index: i, Text: o, Recommended: i == d.Recommended, Chosen: i == d.Chosen})
		if i == d.Chosen {
			v.ChosenText = o
		}
	}
	fillTreeHint(v, d, byID)
	return v
}

// bodyPart is a stretch of rendered markdown or one decision block.
type bodyPart struct {
	HTML     template.HTML
	Decision *decisionView
}

// bodyEnv is what resolves the markers of a body: the decisions of the spec and
// the any-rag URL ("" shows a rag marker as text).
type bodyEnv struct {
	decisions map[int64]sdd.Decision
	ragURL    string
	canChange bool // answers may still change: the spec is draft or review
}

// ragMarkdown turns each rag marker of text into a link to its document; with
// no URL the markers stay as text.
func (e bodyEnv) ragMarkdown(text string) string {
	if e.ragURL == "" {
		return text
	}
	return sdd.ReplaceRAG(text, func(r sdd.RAGRef) string {
		return "[" + markdownEscaper.Replace(r.String()) + "](" + r.URL(e.ragURL) + ")"
	})
}

var markdownEscaper = strings.NewReplacer(`\`, `\\`, "`", "\\`", "*", `\*`, "_", `\_`, "[", `\[`, "<", `\<`, "&", `\&`, "~", `\~`)

// bodyParts renders body, replacing each marker of a decision in env with its
// block and each rag marker with a link. A marker of any other decision stays
// as the text it is.
func bodyParts(body string, env bodyEnv) []bodyPart {
	var out []bodyPart
	text := ""
	flush := func() {
		if text != "" {
			out = append(out, bodyPart{HTML: renderMarkdown(env.ragMarkdown(text))})
			text = ""
		}
	}
	for _, part := range sdd.SplitDecisions(body) {
		d, replaces, ok := sdd.ResolveDecision(env.decisions, part.Decision)
		switch {
		case part.Decision == 0:
			text += part.Text
		case ok:
			flush()
			v := newDecisionView(d, env.canChange, env.decisions)
			v.Replaces = replaces
			out = append(out, bodyPart{Decision: v})
		default:
			text += sdd.DecisionMarker(part.Decision) + "\n"
		}
	}
	flush()
	return out
}

// decisionsByID lists the decisions of a spec (its tasks' too) by id.
func (h *handler) decisionsByID(r *http.Request, p sdd.Principal, spec string) (map[int64]sdd.Decision, error) {
	ds, err := h.o.Service.ListDecisions(r.Context(), p, sdd.DecisionFilter{Spec: spec})
	if err != nil {
		return nil, err
	}
	return sdd.DecisionsByID(ds), nil
}

// decisionAnswer records the chosen option, an own answer or a request for
// more information on one decision of the spec in the path and returns to the
// page the form was on.
func (h *handler) decisionAnswer(p sdd.Principal, w http.ResponseWriter, r *http.Request) error {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		return sdd.ErrNotFound
	}
	v, err := h.o.Service.GetSpec(r.Context(), p, r.PathValue("spec"))
	if err != nil {
		return err
	}
	byID, err := h.decisionsByID(r, p, v.Spec.Name)
	if err != nil {
		return err
	}
	if _, ok := byID[id]; !ok {
		return sdd.NotFound("decision %d in spec %s", id, v.Spec.Name)
	}
	in := sdd.DecideInput{Note: r.PostFormValue("note")}
	switch choice := r.PostFormValue("chosen"); {
	case r.PostFormValue("ask") != "":
		in.Ask = r.PostFormValue("ask")
		in.Note = ""
	case choice == "other" || (choice == "" && r.PostFormValue("answer") != ""):
		in.Answer = r.PostFormValue("answer")
	default:
		chosen, err := strconv.Atoi(choice)
		if err != nil {
			return badInput("choose one of the options")
		}
		in.Chosen = &chosen
	}
	if _, err := h.o.Service.Decide(r.Context(), p, id, in); err != nil {
		return err
	}
	http.Redirect(w, r, back(r, specURL(v.Spec.Name)+"/approvals")+"#decision-"+strconv.FormatInt(id, 10), http.StatusSeeOther)
	return nil
}

// bodyEnvFor is the env of the pages of a spec: its decisions and whether
// answers may still change. The spec is read only when it has decisions.
func (h *handler) bodyEnvFor(r *http.Request, p sdd.Principal, spec string) (bodyEnv, error) {
	byID, err := h.decisionsByID(r, p, spec)
	if err != nil || len(byID) == 0 {
		return bodyEnv{decisions: byID, ragURL: h.o.RAGURL}, err
	}
	v, err := h.o.Service.GetSpec(r.Context(), p, spec)
	if err != nil {
		return bodyEnv{}, err
	}
	return bodyEnv{byID, h.o.RAGURL, canChangeAnswers(v.Spec.Status)}, nil
}

// canChangeAnswers is true while a decided answer may still be changed (the
// engine refuses a changed answer after review).
func canChangeAnswers(s sdd.SpecStatus) bool { return s == sdd.SpecDraft || s == sdd.SpecReview }
