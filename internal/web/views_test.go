package web_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/szymonrychu/any-sdd/internal/api"
	"github.com/szymonrychu/any-sdd/internal/auth"
	"github.com/szymonrychu/any-sdd/internal/auth/authtest"
	"github.com/szymonrychu/any-sdd/internal/config"
	"github.com/szymonrychu/any-sdd/internal/sdd"
	"github.com/szymonrychu/any-sdd/internal/web"
)

func startViews(t *testing.T, svc sdd.Service, authn api.Authenticator) string {
	t.Helper()
	srv := api.New(api.Options{Service: svc, Auth: authn})
	ts := httptest.NewServer(web.Views(svc, srv.JSON))
	t.Cleanup(ts.Close)
	return ts.URL
}

func TestViewsRequireToken(t *testing.T) {
	iss := authtest.New(t)
	v, err := auth.New(context.Background(),
		config.Auth{OIDC: config.OIDC{Issuer: iss.URL, Audience: authtest.Audience}, Claims: config.Claims{Groups: "groups"}},
		config.Tenancy{Tenants: []config.TenantConfig{
			{Name: "default", Groups: []string{"sdd-users"}},
			{Name: "live-test", Groups: []string{"sdd-live"}},
		}}, func(p sdd.Principal) sdd.Principal { return p })
	if err != nil {
		t.Fatal(err)
	}
	base := startViews(t, &fakeService{}, v.Authenticate)
	resp, body := get(t, base+"/views/graph-style")
	if resp.StatusCode != http.StatusUnauthorized || !strings.HasPrefix(resp.Header.Get("Content-Type"), "application/json") || !strings.Contains(body, `"error"`) {
		t.Fatalf("no token: %d %q %s", resp.StatusCode, resp.Header.Get("Content-Type"), body)
	}
	tok := iss.Token(t, map[string]any{"groups": []string{"sdd-users", "sdd-live"}})
	if resp, body := get(t, base+"/views/graph-style", "Authorization", "Bearer "+tok); resp.StatusCode != http.StatusForbidden || strings.TrimSpace(body) != `{"error":"forbidden"}` {
		t.Fatalf("two tenants, none selected: %d %s", resp.StatusCode, body)
	}
}
