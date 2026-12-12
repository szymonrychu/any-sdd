package engine_test

import (
	"database/sql"
	"errors"
	"path/filepath"
	"testing"

	"github.com/szymonrychu/any-sdd/internal/config"
	"github.com/szymonrychu/any-sdd/internal/engine"
	"github.com/szymonrychu/any-sdd/internal/sdd"
)

const tenantA sdd.TenantID = "a"

// newEngine opens an engine on a temp SQLite file and returns it with the file path.
func newEngine(t *testing.T) (*engine.Engine, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "sdd.db")
	cfg := config.Default()
	cfg.Database = config.Database{Driver: "sqlite", URL: "file:" + path}
	cfg.Access = config.Access{Readers: []string{"r"}, Writers: []string{"w"}, Approvers: []string{"ap"}, Admins: []string{"adm"}}
	e, err := engine.New(t.Context(), &cfg, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.Close() })
	return e, path
}

func who(tenant sdd.TenantID, groups ...string) sdd.Principal {
	return sdd.Principal{Subject: "u-" + string(tenant), TenantID: tenant, Groups: groups}
}

var (
	writer   = who(tenantA, "w")
	approver = who(tenantA, "ap")
)

// must panics on err, which fails the running test with a stack trace.
func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func wantErr(t *testing.T, err, want error) {
	t.Helper()
	if !errors.Is(err, want) {
		t.Fatalf("err = %v, want %v", err, want)
	}
}

func status(s sdd.SpecStatus) sdd.SpecPatch { return sdd.SpecPatch{Status: &s} }

// inReview creates a spec with a plan document and moves it to review.
func inReview(t *testing.T, e *engine.Engine, name string) {
	t.Helper()
	ctx := t.Context()
	must(e.CreateSpec(ctx, writer, sdd.SpecInput{Name: name, Title: "T"}))
	must(e.AddCard(ctx, writer, name, sdd.CardInput{Kind: sdd.DocPlan, Title: "Plan"}))
	must(e.PublishOutline(ctx, writer, name, sdd.CardKey{Kind: sdd.DocPlan}, nil, ""))
	must(e.UpdateSpec(ctx, writer, name, status(sdd.SpecReview)))
}

func TestAccessDeniedPerRole(t *testing.T) {
	e, _ := newEngine(t)
	ctx := t.Context()
	must(e.CreateSpec(ctx, writer, sdd.SpecInput{Name: "s", Title: "T"}))
	ta, tb := newTask(t, e, "s", "a", 0), newTask(t, e, "s", "b", 0)
	all := sdd.Principal{Subject: "local", TenantID: tenantA, AllGroups: true}
	cases := []struct {
		name                  string
		p                     sdd.Principal
		read, write, approved bool
	}{
		{"stranger", who(tenantA, "x"), false, false, false},
		{"reader", who(tenantA, "r"), true, false, false},
		{"writer", writer, true, true, false},
		{"approver", approver, true, false, true},
		{"all groups", all, true, true, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			check := func(allowed bool, err error) {
				t.Helper()
				if allowed == errors.Is(err, sdd.ErrForbidden) {
					t.Fatalf("allowed %v, err %v", allowed, err)
				}
			}
			_, err := e.GetSpec(ctx, c.p, "s")
			check(c.read, err)
			_, err = e.PutDoc(ctx, c.p, "s", sdd.DocInput{Kind: sdd.DocResearch, Body: "b"})
			check(c.write, err)
			_, err = e.Approve(ctx, c.p, "s", sdd.ApprovalInput{Verdict: sdd.VerdictApprove})
			check(c.approved, err)
			_, err = e.CreateTask(ctx, c.p, sdd.TaskInput{Spec: "s", Title: "x"})
			check(c.write, err)
			_, err = e.AddCard(ctx, c.p, "s", sdd.CardInput{Kind: sdd.DocRetro, Title: "x"})
			check(c.write, err)
			_, err = e.Outline(ctx, c.p, "s", sdd.CardKey{Kind: sdd.DocRetro})
			check(c.read, err)
			_, err = e.AddEdge(ctx, c.p, dependsOn(ta.Ref(), tb.Ref()))
			check(c.write, err)
			_, err = e.Graph(ctx, c.p, "s")
			check(c.read, err)
		})
	}
}

func TestAccessCheckBeforeValidation(t *testing.T) {
	e, _ := newEngine(t)
	ctx := t.Context()
	stranger := who(tenantA, "x")
	_, err := e.CreateSpec(ctx, stranger, sdd.SpecInput{})
	wantErr(t, err, sdd.ErrForbidden)
	_, err = e.PutDoc(ctx, stranger, "s", sdd.DocInput{})
	wantErr(t, err, sdd.ErrForbidden)
	_, err = e.Approve(ctx, stranger, "s", sdd.ApprovalInput{})
	wantErr(t, err, sdd.ErrForbidden)
}

func TestSpecLifecycleDraftReviewApprove(t *testing.T) {
	e, _ := newEngine(t)
	ctx := t.Context()
	inReview(t, e, "s")
	must(e.PublishOutline(ctx, writer, "s", sdd.CardKey{Kind: sdd.DocPlan}, nil, "v2"))
	must(e.PutDoc(ctx, writer, "s", sdd.DocInput{Kind: sdd.DocResearch, Body: "r"}))
	a := must(e.Approve(ctx, approver, "s", sdd.ApprovalInput{Verdict: sdd.VerdictApprove, Note: "ok"}))
	if a.Versions[sdd.DocPlan] != 2 || a.Versions[sdd.DocResearch] != 1 || len(a.Versions) != 2 || a.By != approver.Subject {
		t.Fatalf("approval = %+v", a)
	}
	v := must(e.GetSpec(ctx, approver, "S-1"))
	if v.Spec.Status != sdd.SpecApproved || v.Approval == nil || v.Approval.ID != a.ID || len(v.Docs) != 2 {
		t.Fatalf("view = %+v", v)
	}
}

func TestRejectReturnsToDraft(t *testing.T) {
	e, _ := newEngine(t)
	ctx := t.Context()
	inReview(t, e, "s")
	must(e.Approve(ctx, approver, "s", sdd.ApprovalInput{Verdict: sdd.VerdictReject}))
	if v := must(e.GetSpec(ctx, approver, "s")); v.Spec.Status != sdd.SpecDraft {
		t.Fatalf("status = %s", v.Spec.Status)
	}
	_, err := e.Approve(ctx, approver, "s", sdd.ApprovalInput{Verdict: sdd.VerdictApprove})
	wantErr(t, err, sdd.ErrConflict)
}

func TestManualApproveIsConflict(t *testing.T) {
	e, _ := newEngine(t)
	inReview(t, e, "s")
	_, err := e.UpdateSpec(t.Context(), writer, "s", status(sdd.SpecApproved))
	wantErr(t, err, sdd.ErrConflict)
}

func TestDocVersionsIncrementPerKind(t *testing.T) {
	e, _ := newEngine(t)
	ctx := t.Context()
	must(e.CreateSpec(ctx, writer, sdd.SpecInput{Name: "s", Title: "T"}))
	for _, k := range []sdd.DocKind{sdd.DocResearch, sdd.DocResearch, sdd.DocRetro} {
		must(e.PutDoc(ctx, writer, "s", sdd.DocInput{Kind: k, Body: string(k)}))
	}
	if d := must(e.GetDoc(ctx, writer, "s", sdd.DocResearch, 0)); d.Version != 2 {
		t.Fatalf("latest research version = %d", d.Version)
	}
	if ms := must(e.ListDocs(ctx, writer, "s", sdd.DocRetro)); len(ms) != 1 || ms[0].Version != 1 {
		t.Fatalf("retro versions = %+v", ms)
	}
}

func TestPutDocOnArchivedConflicts(t *testing.T) {
	e, _ := newEngine(t)
	ctx := t.Context()
	must(e.CreateSpec(ctx, writer, sdd.SpecInput{Name: "s", Title: "T"}))
	must(e.UpdateSpec(ctx, writer, "s", status(sdd.SpecArchived)))
	_, err := e.PutDoc(ctx, writer, "s", sdd.DocInput{Kind: sdd.DocResearch, Body: "b"})
	wantErr(t, err, sdd.ErrConflict)
}

func TestPutDocRefusesPlan(t *testing.T) {
	e, _ := newEngine(t)
	ctx := t.Context()
	must(e.CreateSpec(ctx, writer, sdd.SpecInput{Name: "s", Title: "T"}))
	_, err := e.PutDoc(ctx, writer, "s", sdd.DocInput{Kind: sdd.DocPlan, Body: "b"})
	wantErr(t, err, sdd.ErrInvalid)
	if ms := must(e.ListDocs(ctx, writer, "s", sdd.DocPlan)); len(ms) != 0 {
		t.Fatalf("plan versions after refusal = %+v", ms)
	}
	must(e.PutDoc(ctx, writer, "s", sdd.DocInput{Kind: sdd.DocResearch, Body: "r"}))
}

func TestEventsRecordedForEachWrite(t *testing.T) {
	e, path := newEngine(t)
	inReview(t, e, "s")
	title := "New"
	must(e.UpdateSpec(t.Context(), writer, "s", sdd.SpecPatch{Title: &title}))
	must(e.Approve(t.Context(), approver, "s", sdd.ApprovalInput{Verdict: sdd.VerdictApprove}))

	db := must(sql.Open("sqlite", "file:"+path+"?mode=ro"))
	defer func() { _ = db.Close() }()
	rows := must(db.QueryContext(t.Context(), `SELECT kind || ' ' || actor || ' ' || detail FROM events ORDER BY seq`))
	defer func() { _ = rows.Close() }()
	var got []string
	for rows.Next() {
		var s string
		must(s, rows.Scan(&s))
		got = append(got, s)
	}
	want := []string{
		`spec_created u-a null`,
		`card_changed u-a {"card":"1","kind":"plan","op":"add","topic":""}`,
		`doc_put u-a {"kind":"plan","version":"1"}`,
		`spec_status u-a {"from":"draft","to":"review"}`,
		`spec_updated u-a null`,
		`spec_status u-a {"from":"review","to":"approved"}`,
		`approval u-a {"verdict":"approve","versions":"{\"plan\":1}"}`,
	}
	if len(got) != len(want) {
		t.Fatalf("events = %q", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("event %d = %s, want %s", i, got[i], want[i])
		}
	}
}

func TestTenantsAreIsolated(t *testing.T) {
	e, _ := newEngine(t)
	ctx := t.Context()
	b := who("b", "w")
	must(e.CreateSpec(ctx, writer, sdd.SpecInput{Name: "s", Title: "in a"}))
	must(e.CreateSpec(ctx, b, sdd.SpecInput{Name: "s", Title: "in b"}))
	if v := must(e.GetSpec(ctx, b, "s")); v.Spec.Title != "in b" {
		t.Fatalf("tenant b sees %q", v.Spec.Title)
	}
	_, err := e.GetSpec(ctx, b, "S-1")
	wantErr(t, err, sdd.ErrNotFound)
	if ss := must(e.ListSpecs(ctx, writer, sdd.SpecFilter{})); len(ss) != 1 || ss[0].Title != "in a" {
		t.Fatalf("tenant a lists %+v", ss)
	}
}
