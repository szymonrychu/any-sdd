package ragpush_test

import (
	"context"
	"fmt"
	"io"
	"maps"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/szymonrychu/any-sdd/internal/config"
	"github.com/szymonrychu/any-sdd/internal/engine"
	"github.com/szymonrychu/any-sdd/internal/ragpush"
	"github.com/szymonrychu/any-sdd/internal/sdd"
)

const (
	tenant = sdd.TenantID("acme")
	token  = "test-rag-token"
)

// upload is one request the fake any-rag received.
type upload struct {
	path, auth, tenant string
	files              map[string]string // path -> body
	meta               map[string][]string
}

// fakeRAG records uploads and answers 500 while fail > 0.
type fakeRAG struct {
	*httptest.Server
	mu        sync.Mutex
	got       []upload
	fail      int
	attempt   int
	revoked   string // answers 401 to this bearer token
	refuseAll bool   // answers 401 to every request
	tried     int    // requests that reached the handler
}

func newFakeRAG(t *testing.T) *fakeRAG {
	f := &fakeRAG{}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.attempt++
		f.tried++
		if f.refuseAll || (f.revoked != "" && r.Header.Get("Authorization") == "Bearer "+f.revoked) {
			http.Error(w, "revoked", http.StatusUnauthorized)
			return
		}
		if f.fail > 0 {
			f.fail--
			http.Error(w, "boom", http.StatusInternalServerError)
			return
		}
		_, params, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
		u := upload{path: r.URL.EscapedPath(), auth: r.Header.Get("Authorization"), tenant: r.Header.Get("X-Any-Rag-Tenant"),
			files: map[string]string{}, meta: map[string][]string{}}
		mr := multipart.NewReader(r.Body, params["boundary"])
		last := ""
		for {
			part, err := mr.NextPart()
			if err != nil {
				break
			}
			b, _ := io.ReadAll(part)
			if part.FormName() == "file" {
				_, disp, _ := mime.ParseMediaType(part.Header.Get("Content-Disposition"))
				last = disp["filename"]
				u.files[last] = string(b)
			} else {
				u.meta[last] = append(u.meta[last], part.FormName()+"="+string(b))
			}
		}
		f.got = append(f.got, u)
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte(`{"job_ids":[]}`))
	}))
	t.Cleanup(f.Close)
	return f
}

func (f *fakeRAG) attempts() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.tried
}

func (f *fakeRAG) uploads() []upload {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.got)
}

// memSource feeds the engine history without the settle window and keeps the
// cursor in memory.
type memSource struct {
	e      *engine.Engine
	svc    sdd.Service
	p      sdd.Principal
	cursor int64
}

func (m *memSource) RAGCursor(context.Context, sdd.TenantID) (int64, error) { return m.cursor, nil }

func (m *memSource) SetRAGCursor(_ context.Context, _ sdd.TenantID, seq int64) error {
	m.cursor = seq
	return nil
}

func (m *memSource) RAGComments(ctx context.Context, t sdd.TenantID, spec string) ([]sdd.Comment, error) {
	return m.e.RAGComments(ctx, t, spec)
}

func (m *memSource) PendingEvents(ctx context.Context, _ sdd.TenantID, after int64, limit int) ([]sdd.Event, error) {
	return m.svc.History(ctx, m.p, sdd.HistoryFilter{After: after, Limit: limit})
}

type fixture struct {
	t    *testing.T
	rag  *fakeRAG
	svc  sdd.Service
	src  *memSource
	p    sdd.Principal
	push *ragpush.Pusher
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	cfg := config.Default()
	cfg.Database = config.Database{Driver: "sqlite", URL: "file:" + filepath.Join(t.TempDir(), "sdd.db")}
	e, err := engine.New(t.Context(), &cfg, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.Close() })
	p := sdd.Principal{Subject: "any-sdd-worker", TenantID: tenant, AllGroups: true}
	f := &fixture{t: t, rag: newFakeRAG(t), svc: e, p: p, src: &memSource{e: e, svc: e, p: p}}
	f.push = &ragpush.Pusher{Svc: e, Src: f.src, URL: f.rag.URL, Token: token, Collection: "sdd"}
	return f
}

func (f *fixture) spec(name string) {
	f.t.Helper()
	if _, err := f.svc.CreateSpec(f.t.Context(), f.p, sdd.SpecInput{Name: name, Title: "Title of " + name}); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) plan(name string) {
	f.t.Helper()
	ctx := f.t.Context()
	if _, err := f.svc.AddCard(ctx, f.p, name, sdd.CardInput{Kind: sdd.DocPlan, Title: "the plan of " + name}); err != nil {
		f.t.Fatal(err)
	}
	if _, err := f.svc.PublishOutline(ctx, f.p, name, sdd.CardKey{Kind: sdd.DocPlan}, nil, ""); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) task(spec, title string) {
	f.t.Helper()
	if _, err := f.svc.CreateTask(f.t.Context(), f.p, sdd.TaskInput{Spec: spec, Title: title}); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) pushOnce() (ragpush.Report, error) {
	f.t.Helper()
	return f.push.Push(f.t.Context(), f.p)
}

func TestPushSendsPathsHeadersAndMeta(t *testing.T) {
	f := newFixture(t)
	f.spec("alpha")
	f.plan("alpha")
	f.task("alpha", "first")
	if _, err := f.pushOnce(); err != nil {
		t.Fatal(err)
	}
	ups := f.rag.uploads()
	if len(ups) != 1 {
		t.Fatalf("%d uploads, want 1", len(ups))
	}
	u := ups[0]
	if u.path != "/api/v1/collections/sdd/documents" || u.auth != "Bearer "+token || u.tenant != string(tenant) {
		t.Errorf("path %q auth %q tenant %q", u.path, u.auth, u.tenant)
	}
	for _, p := range []string{"specs/alpha/index.md", "specs/alpha/plan.md", "specs/alpha/tasks.md"} {
		if u.files[p] == "" {
			t.Errorf("file %s missing from %v", p, slices.Collect(maps.Keys(u.files)))
		}
	}
	if !strings.Contains(u.files["specs/alpha/plan.md"], "the plan of alpha") {
		t.Errorf("plan body not uploaded: %q", u.files["specs/alpha/plan.md"])
	}
	want := []string{"meta=sdd_spec=alpha", "meta=sdd_kind=plan", "meta=sdd_status=draft"}
	if got := u.meta["specs/alpha/plan.md"]; !slices.Equal(got, want) {
		t.Errorf("plan meta %v, want %v", got, want)
	}
}

func TestPushIncludesSpecAndTaskComments(t *testing.T) {
	f := newFixture(t)
	f.spec("alpha")
	ctx := t.Context()
	task, err := f.svc.CreateTask(ctx, f.p, sdd.TaskInput{Spec: "alpha", Title: "first"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.AddComment(ctx, f.p, "alpha", "spec remark"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.AddComment(ctx, f.p, task.Ref().String(), "task remark"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pushOnce(); err != nil {
		t.Fatal(err)
	}
	files := f.rag.uploads()[0].files
	taskDoc := "specs/alpha/tasks/" + task.Ref().String() + ".md"
	if !strings.Contains(files["specs/alpha/index.md"], "spec remark") || strings.Contains(files["specs/alpha/index.md"], "task remark") {
		t.Errorf("index.md = %q, want the spec comment only", files["specs/alpha/index.md"])
	}
	if !strings.Contains(files[taskDoc], "task remark") || strings.Contains(files[taskDoc], "spec remark") {
		t.Errorf("%s = %q, want the task comment only", taskDoc, files[taskDoc])
	}
}

func newTokenEndpoint(t *testing.T, status int) *httptest.Server {
	t.Helper()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if status != http.StatusOK {
			http.Error(w, "denied", status)
			return
		}
		_ = r.ParseForm()
		id, secret, basic := r.BasicAuth()
		if !basic {
			id, secret = r.PostForm.Get("client_id"), r.PostForm.Get("client_secret")
		}
		if r.PostForm.Get("grant_type") != "client_credentials" || id != "sdd-client" || secret != "sdd-secret" {
			http.Error(w, "bad grant", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"cc-token","token_type":"Bearer","expires_in":300}`))
	}))
	t.Cleanup(ts.Close)
	return ts
}

func TestPushUsesClientCredentialsToken(t *testing.T) {
	f := newFixture(t)
	idp := newTokenEndpoint(t, http.StatusOK)
	f.push.Token = ""
	f.push.HTTP = ragpush.HTTPClient(t.Context(), config.RAG{ClientID: "sdd-client", ClientSecret: "sdd-secret", TokenURL: idp.URL})
	f.spec("alpha")
	if _, err := f.pushOnce(); err != nil {
		t.Fatal(err)
	}
	if ups := f.rag.uploads(); len(ups) != 1 || ups[0].auth != "Bearer cc-token" {
		t.Fatalf("uploads %+v, want one with Bearer cc-token", ups)
	}
}

func TestPushFailsAndKeepsCursorWhenTokenEndpointDenies(t *testing.T) {
	f := newFixture(t)
	idp := newTokenEndpoint(t, http.StatusUnauthorized)
	f.push.Token = ""
	f.push.HTTP = ragpush.HTTPClient(t.Context(), config.RAG{ClientID: "sdd-client", ClientSecret: "sdd-secret", TokenURL: idp.URL})
	f.spec("alpha")
	if _, err := f.pushOnce(); err == nil {
		t.Fatal("pass succeeded without a token")
	}
	if f.src.cursor != 0 || len(f.rag.uploads()) != 0 {
		t.Fatalf("cursor %d uploads %d after a denied token", f.src.cursor, len(f.rag.uploads()))
	}
}

func TestPushEscapesCollection(t *testing.T) {
	f := newFixture(t)
	f.push.Collection = "a/b c"
	f.spec("alpha")
	if _, err := f.pushOnce(); err != nil {
		t.Fatal(err)
	}
	if ups := f.rag.uploads(); len(ups) != 1 || ups[0].path != "/api/v1/collections/a%2Fb%20c/documents" {
		t.Fatalf("uploads %+v", ups)
	}
}

func TestCursorMovesOnlyAfterSuccess(t *testing.T) {
	f := newFixture(t)
	f.spec("alpha")
	f.rag.fail = 1
	if _, err := f.pushOnce(); err == nil {
		t.Fatal("pass succeeded against a failing any-rag")
	}
	if f.src.cursor != 0 {
		t.Fatalf("cursor %d moved after a failed upload", f.src.cursor)
	}
	rep, err := f.pushOnce()
	if err != nil {
		t.Fatal(err)
	}
	if f.src.cursor == 0 || rep.Cursor != f.src.cursor || len(f.rag.uploads()) != 1 {
		t.Fatalf("after retry: cursor %d report %+v uploads %d", f.src.cursor, rep, len(f.rag.uploads()))
	}
}

func TestOnlyTouchedSpecsPushed(t *testing.T) {
	f := newFixture(t)
	f.spec("alpha")
	f.spec("beta")
	if rep, err := f.pushOnce(); err != nil || rep.Specs != 2 {
		t.Fatalf("first pass %+v %v", rep, err)
	}
	f.task("beta", "more")
	rep, err := f.pushOnce()
	if err != nil || rep.Specs != 1 {
		t.Fatalf("second pass %+v %v", rep, err)
	}
	ups := f.rag.uploads()
	if len(ups) != 3 {
		t.Fatalf("%d uploads, want 3 (alpha, beta, beta)", len(ups))
	}
	for p := range ups[2].files {
		if !strings.HasPrefix(p, "specs/beta/") {
			t.Errorf("second pass uploaded %s", p)
		}
	}
	if rep, err := f.pushOnce(); err != nil || rep.Specs != 0 || len(f.rag.uploads()) != 3 {
		t.Fatalf("idle pass %+v %v uploads %d", rep, err, len(f.rag.uploads()))
	}
}

// numberedTokenEndpoint issues tok-1, tok-2, ... each valid for expiresIn
// seconds, and counts the requests.
type numberedTokenEndpoint struct {
	*httptest.Server
	mu sync.Mutex
	n  int
}

func newNumberedTokenEndpoint(t *testing.T, expiresIn int) *numberedTokenEndpoint {
	t.Helper()
	e := &numberedTokenEndpoint{}
	e.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		e.mu.Lock()
		e.n++
		n := e.n
		e.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"access_token":"tok-%d","token_type":"Bearer","expires_in":%d}`, n, expiresIn)
	}))
	t.Cleanup(e.Close)
	return e
}

func (e *numberedTokenEndpoint) fetched() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.n
}

func clientCredentialsFixture(t *testing.T, idp *numberedTokenEndpoint) *fixture {
	t.Helper()
	f := newFixture(t)
	f.push.Token = ""
	f.push.HTTP = ragpush.HTTPClient(t.Context(), config.RAG{ClientID: "sdd-client", ClientSecret: "sdd-secret", TokenURL: idp.URL})
	return f
}

func TestPushFetchesANewTokenOnA401AndRepeatsTheUpload(t *testing.T) {
	idp := newNumberedTokenEndpoint(t, 300)
	f := clientCredentialsFixture(t, idp)
	f.rag.revoked = "tok-1" // revoked at the issuer well before its expires_in
	f.spec("alpha")
	if _, err := f.pushOnce(); err != nil {
		t.Fatal(err)
	}
	if ups := f.rag.uploads(); len(ups) != 1 || ups[0].auth != "Bearer tok-2" || idp.fetched() != 2 {
		t.Fatalf("uploads %+v, %d token requests; want one upload with tok-2 after two token requests", ups, idp.fetched())
	}
	f.spec("beta") // the new token stays in use: no further token request
	if _, err := f.pushOnce(); err != nil || idp.fetched() != 2 {
		t.Fatalf("second pass: %v, %d token requests, want 2", err, idp.fetched())
	}
}

func TestPushRepeatsAfterA401OnlyOnce(t *testing.T) {
	idp := newNumberedTokenEndpoint(t, 300)
	f := clientCredentialsFixture(t, idp)
	f.rag.revoked = "tok-1"
	f.push.HTTP = ragpush.HTTPClient(t.Context(), config.RAG{ClientID: "sdd-client", ClientSecret: "sdd-secret", TokenURL: idp.URL})
	f.rag.refuseAll = true
	f.spec("alpha")
	if _, err := f.pushOnce(); err == nil || !strings.Contains(err.Error(), "401") {
		t.Fatalf("err %v, want a 401 after one repeat", err)
	}
	if idp.fetched() != 2 || f.rag.attempts() != 2 {
		t.Fatalf("%d token requests and %d uploads, want 2 and 2", idp.fetched(), f.rag.attempts())
	}
}

func TestPushFetchesANewTokenBeforeExpiresInRunsOut(t *testing.T) {
	idp := newNumberedTokenEndpoint(t, 5) // inside the margin of the token source: due at once
	f := clientCredentialsFixture(t, idp)
	f.spec("alpha")
	if _, err := f.pushOnce(); err != nil {
		t.Fatal(err)
	}
	f.spec("beta")
	if _, err := f.pushOnce(); err != nil {
		t.Fatal(err)
	}
	if ups := f.rag.uploads(); len(ups) != 2 || ups[0].auth != "Bearer tok-1" || ups[1].auth != "Bearer tok-2" {
		t.Fatalf("uploads %+v, want tok-1 then tok-2", ups)
	}
}

type closeSpy struct {
	io.Reader
	closed bool
}

func (c *closeSpy) Close() error { c.closed = true; return nil }

func TestRoundTripClosesTheBodyWhenNoTokenCanBeHad(t *testing.T) {
	idp := newTokenEndpoint(t, http.StatusUnauthorized)
	rt := ragpush.HTTPClient(t.Context(), config.RAG{ClientID: "sdd-client", ClientSecret: "sdd-secret", TokenURL: idp.URL}).Transport
	body := &closeSpy{Reader: strings.NewReader("x")}
	req, _ := http.NewRequestWithContext(t.Context(), http.MethodPost, "http://127.0.0.1:1/", body)
	if resp, err := rt.RoundTrip(req); err == nil {
		_ = resp.Body.Close()
		t.Fatal("request went out without a token")
	}
	if !body.closed {
		t.Error("the first try left the body open")
	}
}

func TestRoundTripClosesTheRepeatBodyWhenNoNewTokenCanBeHad(t *testing.T) {
	var mu sync.Mutex
	tokens := 0
	idp := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		mu.Lock()
		tokens++
		n := tokens
		mu.Unlock()
		if n > 1 {
			http.Error(w, "denied", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"tok-1","token_type":"Bearer","expires_in":300}`))
	}))
	t.Cleanup(idp.Close)
	rag := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusUnauthorized) }))
	t.Cleanup(rag.Close)
	rt := ragpush.HTTPClient(t.Context(), config.RAG{ClientID: "sdd-client", ClientSecret: "sdd-secret", TokenURL: idp.URL}).Transport
	first := &closeSpy{Reader: strings.NewReader("x")}
	repeat := &closeSpy{Reader: strings.NewReader("x")}
	req, _ := http.NewRequestWithContext(t.Context(), http.MethodPost, rag.URL, first)
	req.GetBody = func() (io.ReadCloser, error) { return repeat, nil }
	if resp, err := rt.RoundTrip(req); err == nil {
		_ = resp.Body.Close()
		t.Fatal("the repeat went out without a token")
	}
	if !repeat.closed {
		t.Error("the repeat left its body open")
	}
}
