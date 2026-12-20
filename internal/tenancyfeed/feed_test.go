package tenancyfeed_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/szymonrychu/any-sdd/internal/config"
	"github.com/szymonrychu/any-sdd/internal/tenancyfeed"
)

type fake struct {
	mu     sync.Mutex
	body   string
	status int
	auth   string
}

func (f *fake) set(status int, body string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.status, f.body = status, body
}

func (f *fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.auth = r.Header.Get("Authorization")
	if r.URL.Path != "/projects" {
		http.NotFound(w, r)
		return
	}
	w.WriteHeader(f.status)
	_, _ = w.Write([]byte(f.body))
}

type harness struct {
	f     *fake
	fol   *tenancyfeed.Follower
	tok   string
	now   time.Time
	names func() []string
}

func newHarness(t *testing.T, declared, reserved []string) *harness {
	t.Helper()
	f := &fake{}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	tok := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(tok, []byte("tok-1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	h := &harness{f: f, tok: tok, now: time.Unix(1000, 0)}
	var mu sync.Mutex
	var got []config.TenantConfig
	h.names = func() []string {
		mu.Lock()
		defer mu.Unlock()
		var out []string
		for _, c := range got {
			out = append(out, c.Name)
		}
		return out
	}
	h.fol = tenancyfeed.New(tenancyfeed.Options{
		URL: srv.URL + "/projects", TokenFile: tok, Every: time.Second, Stale: 5 * time.Minute,
		Groups: []string{"sdd-users"}, Reserved: reserved, Declared: declared,
		Now: func() time.Time { return h.now },
		Apply: func(c []config.TenantConfig) {
			mu.Lock()
			got = c
			mu.Unlock()
		},
	})
	return h
}

const body = `{"projects":{"alpha":{"title":"A"},"beta":{"title":"B"}},"global":{"agents":{"kagent/x":{"grants":{"*":"read"}}}}}`

func TestNewIdBecomesTenantWithConfiguredGroups(t *testing.T) {
	h := newHarness(t, nil, nil)
	h.f.set(200, body)
	if err := h.fol.Poll(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := h.names(); !slices.Equal(got, []string{"alpha", "beta"}) {
		t.Fatalf("tenants = %v", got)
	}
	if h.f.auth != "Bearer tok-1" {
		t.Fatalf("auth header %q", h.f.auth)
	}
}

func TestDeclaredReservedAndInvalidIdsAreNotAdded(t *testing.T) {
	h := newHarness(t, []string{"alpha"}, []string{"beta"})
	h.f.set(200, `{"projects":{"alpha":{},"beta":{},"Bad Id":{},"gamma":{}}}`)
	if err := h.fol.Poll(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := h.names(); !slices.Equal(got, []string{"gamma"}) {
		t.Fatalf("tenants = %v", got)
	}
}

func TestRemovedIdIsRefusedAfterNextPoll(t *testing.T) {
	h := newHarness(t, nil, nil)
	h.f.set(200, body)
	_ = h.fol.Poll(context.Background())
	h.f.set(200, `{"projects":{"alpha":{}}}`)
	if err := h.fol.Poll(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := h.names(); !slices.Equal(got, []string{"alpha"}) {
		t.Fatalf("tenants = %v", got)
	}
}

func TestFailedPollKeepsTenantsUntilStale(t *testing.T) {
	h := newHarness(t, nil, nil)
	h.f.set(200, body)
	_ = h.fol.Poll(context.Background())
	for _, c := range []struct {
		status int
		body   string
	}{{503, ""}, {200, "not json"}, {200, `{"global":{}}`}} {
		status := c.status
		h.f.set(status, c.body)
		h.now = h.now.Add(time.Minute)
		if err := h.fol.Poll(context.Background()); err == nil {
			t.Fatalf("status %d: poll succeeded", status)
		}
		if got := h.names(); len(got) != 2 {
			t.Fatalf("status %d: tenants dropped early: %v", status, got)
		}
	}
	h.now = h.now.Add(5 * time.Minute)
	if err := h.fol.Poll(context.Background()); err == nil {
		t.Fatal("poll succeeded")
	}
	if got := h.names(); len(got) != 0 {
		t.Fatalf("feed tenants kept past stale: %v", got)
	}
}

func TestUnreadableTokenFailsClosed(t *testing.T) {
	h := newHarness(t, nil, nil)
	h.f.set(200, body)
	_ = h.fol.Poll(context.Background())
	if err := os.Remove(h.tok); err != nil {
		t.Fatal(err)
	}
	h.now = h.now.Add(time.Minute)
	if err := h.fol.Poll(context.Background()); err == nil {
		t.Fatal("poll without a token succeeded")
	}
	if got := h.names(); len(got) != 2 {
		t.Fatalf("tenants dropped early: %v", got)
	}
	h.now = h.now.Add(5 * time.Minute)
	_ = h.fol.Poll(context.Background())
	if got := h.names(); len(got) != 0 {
		t.Fatalf("feed tenants kept past stale: %v", got)
	}
}
