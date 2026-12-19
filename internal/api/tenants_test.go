package api_test

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/szymonrychu/any-sdd/internal/api"
	"github.com/szymonrychu/any-sdd/internal/auth"
	"github.com/szymonrychu/any-sdd/internal/auth/authtest"
	"github.com/szymonrychu/any-sdd/internal/config"
	"github.com/szymonrychu/any-sdd/internal/sdd"
)

func TestTenantsListsGrantedWithoutSelection(t *testing.T) {
	iss := authtest.New(t)
	v, err := auth.New(context.Background(),
		config.Auth{OIDC: config.OIDC{Issuer: iss.URL, Audience: authtest.Audience}, Claims: config.Claims{Groups: "groups"}},
		config.Tenancy{Tenants: []config.TenantConfig{
			{Name: "default", Groups: []string{"sdd-users"}},
			{Name: "live-test", Groups: []string{"sdd-live"}},
			{Name: "other", Groups: []string{"sdd-other"}},
		}}, func(p sdd.Principal) sdd.Principal { return p })
	if err != nil {
		t.Fatal(err)
	}
	ts := newServer(t, &fake{}, func(o *api.Options) { o.Auth, o.Tenants = v.Authenticate, v.ListTenants })
	get := func(path string) (int, string) {
		t.Helper()
		req, _ := http.NewRequest("GET", ts.URL+path, nil)
		req.Header.Set("Authorization", "Bearer "+iss.Token(t, map[string]any{"groups": []string{"sdd-users", "sdd-live"}}))
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, strings.TrimSpace(string(b))
	}
	if code, body := get("/api/v1/tenants"); code != http.StatusOK || body != `{"tenants":["default","live-test"],"default":""}` {
		t.Fatalf("tenants = %d %s", code, body)
	}
	if code, _ := get("/api/v1/whoami"); code != http.StatusForbidden {
		t.Fatalf("whoami without selection = %d, want 403", code)
	}
}

func TestTenantsEmptyWithoutAnyTenant(t *testing.T) {
	iss := authtest.New(t)
	v, err := auth.New(context.Background(), config.Auth{OIDC: config.OIDC{Issuer: iss.URL, Audience: authtest.Audience}}, config.Tenancy{}, func(p sdd.Principal) sdd.Principal { return p })
	if err != nil {
		t.Fatal(err)
	}
	req, _ := http.NewRequest("GET", "http://example.com/", nil)
	req.Header.Set("Authorization", "Bearer "+iss.Token(t, nil))
	got, def, err := v.ListTenants(req)
	if err != nil || len(got) != 0 || got == nil || def != "" {
		t.Fatalf("ListTenants = %v %q %v, want [] and no default", got, def, err)
	}
}
