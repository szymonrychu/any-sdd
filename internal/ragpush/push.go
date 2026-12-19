package ragpush

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/clientcredentials"

	"github.com/szymonrychu/any-sdd/internal/config"
	"github.com/szymonrychu/any-sdd/internal/sdd"
)

const httpTimeout = 30 * time.Second

// HTTPClient is the client for any-rag requests: with a client secret it
// fetches a client credentials token, sends it as the bearer token, fetches a
// new one before expires_in runs out and once more when any-rag answers 401
// (contract rule 18); otherwise it is a plain client (the static token is set
// by Pusher).
func HTTPClient(ctx context.Context, c config.RAG) *http.Client {
	plain := &http.Client{Timeout: httpTimeout}
	if c.ClientSecret == "" {
		return plain
	}
	cc := &clientcredentials.Config{ClientID: c.ClientID, ClientSecret: c.ClientSecret, TokenURL: c.TokenURL}
	ctx = context.WithValue(ctx, oauth2.HTTPClient, plain)
	t := &tokenTransport{cfg: cc, ctx: ctx, base: plain.Transport}
	t.src = t.fresh()
	return &http.Client{Transport: t, Timeout: httpTimeout}
}

// tokenTransport sends a client credentials token. oauth2 reuses a token until
// shortly before its expires_in; on a 401 (a token the issuer no longer
// accepts, say a revoked one) it fetches a new token and repeats the request
// once, when the body can be replayed.
type tokenTransport struct {
	cfg  *clientcredentials.Config
	ctx  context.Context //nolint:containedctx // the token requests outlive any one request
	base http.RoundTripper
	mu   sync.Mutex
	src  oauth2.TokenSource
}

func (t *tokenTransport) fresh() oauth2.TokenSource {
	return oauth2.ReuseTokenSource(nil, t.cfg.TokenSource(t.ctx))
}

func (t *tokenTransport) current() oauth2.TokenSource {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.src
}

// renew drops src unless another request has already replaced it.
func (t *tokenTransport) renew(src oauth2.TokenSource) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.src == src {
		t.src = t.fresh()
	}
}

func (t *tokenTransport) send(req *http.Request, src oauth2.TokenSource) (*http.Response, error) {
	tok, err := src.Token()
	if err != nil {
		if req.Body != nil {
			_ = req.Body.Close() // the RoundTripper contract: always close the body
		}
		return nil, err
	}
	return (&oauth2.Transport{Source: oauth2.StaticTokenSource(tok), Base: t.base}).RoundTrip(req)
}

func (t *tokenTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	src := t.current()
	resp, err := t.send(req, src)
	if err != nil || resp.StatusCode != http.StatusUnauthorized || (req.Body != nil && req.GetBody == nil) {
		return resp, err
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
	_ = resp.Body.Close()
	t.renew(src)
	again := req.Clone(req.Context())
	if req.Body != nil {
		if again.Body, err = req.GetBody(); err != nil {
			return nil, err
		}
	}
	return t.send(again, t.current())
}

const pageSize = 500

// Source is the trusted event feed and cursor store; *engine.Engine implements
// it, and PendingEvents applies the settle window.
type Source interface {
	RAGCursor(ctx context.Context, t sdd.TenantID) (int64, error)
	SetRAGCursor(ctx context.Context, t sdd.TenantID, seq int64) error
	PendingEvents(ctx context.Context, t sdd.TenantID, after int64, limit int) ([]sdd.Event, error)
	RAGComments(ctx context.Context, t sdd.TenantID, spec string) ([]sdd.Comment, error)
}

// Pusher uploads the specs touched since the tenant cursor to any-rag.
type Pusher struct {
	Svc                    sdd.Service
	Src                    Source
	HTTP                   *http.Client
	URL, Token, Collection string
	UIURL                  string // public URL of the any-sdd UI for links; empty writes site paths
	Log                    *slog.Logger
}

// Report summarises one pass.
type Report struct {
	Specs, Files int
	Cursor       int64
}

// Push runs one pass for principal.TenantID. The cursor moves to the last event
// of a page only after every spec touched in that page was uploaded.
func (p *Pusher) Push(ctx context.Context, principal sdd.Principal) (Report, error) {
	t := principal.TenantID
	cursor, err := p.Src.RAGCursor(ctx, t)
	rep := Report{Cursor: cursor}
	for err == nil {
		var evs []sdd.Event
		if evs, err = p.Src.PendingEvents(ctx, t, rep.Cursor, pageSize); err != nil || len(evs) == 0 {
			break
		}
		var names []string
		for _, e := range evs {
			if !slices.Contains(names, e.Spec) {
				names = append(names, e.Spec)
			}
		}
		slices.Sort(names)
		for _, name := range names {
			var n int
			if n, err = p.pushSpec(ctx, principal, name); err != nil {
				return rep, fmt.Errorf("push spec %s: %w", name, err)
			}
			rep.Specs++
			rep.Files += n
		}
		rep.Cursor = evs[len(evs)-1].Seq
		err = p.Src.SetRAGCursor(ctx, t, rep.Cursor)
	}
	return rep, err
}

func (p *Pusher) pushSpec(ctx context.Context, pr sdd.Principal, name string) (int, error) {
	v, err := p.Svc.GetSpec(ctx, pr, name)
	if err != nil {
		return 0, err
	}
	var docs []sdd.Document
	for _, m := range v.Docs {
		d, err := p.Svc.GetDoc(ctx, pr, name, m.Kind, m.Version)
		if err != nil {
			return 0, err
		}
		docs = append(docs, d)
	}
	trees := map[sdd.CardKey][]sdd.OutlineNode{}
	for _, k := range v.Trees {
		if trees[k], err = p.Svc.Outline(ctx, pr, name, k); err != nil {
			return 0, err
		}
	}
	tasks, err := p.Svc.ListTasks(ctx, pr, sdd.TaskFilter{Spec: name})
	if err != nil {
		return 0, err
	}
	g, err := p.Svc.Graph(ctx, pr, name)
	if err != nil {
		return 0, err
	}
	decisions, err := p.Svc.ListDecisions(ctx, pr, sdd.DecisionFilter{Spec: name})
	if err != nil {
		return 0, err
	}
	comments, err := p.Src.RAGComments(ctx, pr.TenantID, name)
	if err != nil {
		return 0, err
	}
	files := Render(Input{View: v, Docs: docs, Trees: trees, Tasks: tasks, Graph: g, Decisions: decisions, Comments: comments,
		Links: Links{Base: p.UIURL, Tenant: string(pr.TenantID)}})
	return len(files), p.upload(ctx, pr.TenantID, files)
}

// upload sends the files in one multipart request; each file part is followed
// by its meta fields, as any-rag expects.
func (p *Pusher) upload(ctx context.Context, t sdd.TenantID, files []File) error {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for _, f := range files {
		w, err := mw.CreateFormFile("file", f.Path)
		if err != nil {
			return err
		}
		if _, err := io.WriteString(w, f.Body); err != nil {
			return err
		}
		for _, k := range []string{"sdd_spec", "sdd_kind", "sdd_status"} {
			if err := mw.WriteField("meta", k+"="+f.Meta[k]); err != nil {
				return err
			}
		}
	}
	if err := mw.Close(); err != nil {
		return err
	}
	u := strings.TrimRight(p.URL, "/") + "/api/v1/collections/" + url.PathEscape(p.Collection) + "/documents"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, &buf)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	if p.Token != "" {
		req.Header.Set("Authorization", "Bearer "+p.Token)
	}
	req.Header.Set("X-Any-Rag-Tenant", string(t))
	client := p.HTTP
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("any-rag upload: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode/100 != 2 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("any-rag upload: status %d: %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}
	return nil
}

// Run pushes for every principal, then again after every, until ctx ends. A
// failed pass is logged and retried at the next tick.
func (p *Pusher) Run(ctx context.Context, principals []sdd.Principal, every time.Duration) error {
	log := p.Log
	if log == nil {
		log = slog.Default()
	}
	tick := time.NewTicker(every)
	defer tick.Stop()
	for {
		for _, pr := range principals {
			if rep, err := p.Push(ctx, pr); err != nil && ctx.Err() == nil {
				log.Warn("rag push failed", "tenant", pr.TenantID, "err", err)
			} else if rep.Files > 0 {
				log.Info("rag push", "tenant", pr.TenantID, "specs", rep.Specs, "files", rep.Files, "cursor", rep.Cursor)
			}
		}
		select {
		case <-ctx.Done():
			return nil
		case <-tick.C:
		}
	}
}
