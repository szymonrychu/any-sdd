package config_test

import (
	"strings"
	"testing"

	"github.com/szymonrychu/any-sdd/internal/config"
)

func TestValidateRejects(t *testing.T) {
	tests := []struct {
		name string
		yaml string
		want string
	}{
		{"unknown driver", "database: {driver: mysql}", "database.driver"},
		{"postgres without url", "database: {driver: postgres, url: ''}", "database.url"},
		{"bad tenant name", "tenancy: {tenants: [{name: Acme, groups: [g]}]}", "tenancy.tenants[0].name"},
		{"duplicate tenant", "tenancy: {tenants: [{name: a, groups: [g]}, {name: a, groups: [h]}]}", "duplicated"},
		{"tenant without groups", "tenancy: {tenants: [{name: a}]}", "tenancy.tenants[0].groups"},
		{"tenant wildcard group", "tenancy: {tenants: [{name: a, groups: ['*']}]}", "tenancy.tenants[0].groups"},
		{"session header Authorization", "auth: {agent_session_header: authorization}", "auth.agent_session_header"},
		{"session header Cookie", "auth: {agent_session_header: Cookie}", "auth.agent_session_header"},
		{"session header Proxy-Authorization", "auth: {agent_session_header: PROXY-AUTHORIZATION}", "auth.agent_session_header"},
		{"bad default tenant", "tenancy: {default_tenant: 'A b'}", "tenancy.default_tenant"},
		{"wildcard in access", "access: {approvers: ['*']}", "access.approvers"},
		{"wildcard in tenant access", "tenancy: {tenants: [{name: a, groups: [g], access: {admins: ['*']}}]}", "tenancy.tenants[0].access.admins"},
		{"http issuer", "auth: {oidc: {issuer: 'http://idp.example.com'}}", "auth.oidc.issuer"},
		{"bad remote url", "remote: {url: 'ftp://x'}", "remote.url"},
		{"bad rag url", "rag: {url: 'rag.example.com'}", "rag.url"},
		{"rag token over cleartext", "rag: {url: 'http://rag.example.com', token: t}", "rag.token"},
		{"rag token and client secret", "rag: {url: 'https://rag.example.com', token: t, client_secret: s, token_url: 'https://idp.example.com/token', client_id: c}", "rag.client_secret"},
		{"token url without client secret", "rag: {url: 'https://rag.example.com', token_url: 'https://idp.example.com/token', client_id: c}", "rag.client_secret"},
		{"client id without client secret", "rag: {url: 'https://rag.example.com', client_id: c}", "rag.client_secret"},
		{"client secret without token url", "rag: {url: 'https://rag.example.com', client_secret: s, client_id: c}", "rag.token_url"},
		{"client secret without client id", "rag: {url: 'https://rag.example.com', client_secret: s, token_url: 'https://idp.example.com/token'}", "rag.client_id"},
		{"cleartext token url", "rag: {url: 'https://rag.example.com', client_secret: s, client_id: c, token_url: 'http://auth.example/token'}", "rag.token_url"},
		{"client secret over cleartext rag url", "rag: {url: 'http://rag.example.com', client_secret: s, client_id: c, token_url: 'https://idp.example.com/token'}", "rag.client_secret"},
		{"empty collection", "rag: {collection: ''}", "rag.collection"},
		{"short interval", "rag: {interval: 500ms}", "rag.interval"},
		{"feed without groups", "tenancy: {tenants: [{name: a, groups: [g]}], feed: {url: 'http://feed', token_file: /t}}", "tenancy.feed.groups"},
		{"feed wildcard group", "tenancy: {tenants: [{name: a, groups: [g]}], feed: {url: 'http://feed', token_file: /t, groups: ['*']}}", "tenancy.feed.groups"},
		{"feed without token file", "tenancy: {tenants: [{name: a, groups: [g]}], feed: {url: 'http://feed', groups: [g]}}", "tenancy.feed.token_file"},
		{"feed bad url", "tenancy: {tenants: [{name: a, groups: [g]}], feed: {url: 'feed', token_file: /t, groups: [g]}}", "tenancy.feed.url"},
		{"feed stale under every", "tenancy: {tenants: [{name: a, groups: [g]}], feed: {url: 'http://feed', token_file: /t, groups: [g], every: 1m, stale: 10s}}", "tenancy.feed.stale"},
		{"feed without declared tenants", "tenancy: {feed: {url: 'http://feed', token_file: /t, groups: [g]}}", "tenancy.tenants"},
		{"feed bad reserved id", "tenancy: {tenants: [{name: a, groups: [g]}], feed: {url: 'http://feed', token_file: /t, groups: [g], reserved: ['Bad Id']}}", "tenancy.feed.reserved"},
		{"bad wake agent", "notify: {wake_agents: {acme: Kagent}}", "notify.wake_agents.acme"},
		{"start without agent clients", "notify: {start: {kagent/x: start-x}}", "requires auth.agent_clients"},
		{"start path leaving notify.url", "notify: {start: {kagent/x: a/../../x}}", "notify.start.kagent/x"},
		{"start path with a host", "notify: {start: {kagent/x: 'http://example.com/x'}}", "notify.start.kagent/x"},
		{"bad log level", "log: {level: loud}", "log.level"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, err := config.Load(config.Options{Path: writeYAML(t, tt.yaml+"\n")})
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("want error containing %q, got %v", tt.want, err)
			}
			if !errorsIs(err, config.ErrInvalid) {
				t.Errorf("want ErrInvalid: %v", err)
			}
		})
	}
}

func TestValidateAccepts(t *testing.T) {
	path := writeYAML(t, `
auth: {oidc: {issuer: "http://localhost:9000"}}
local: {principal: {subject: me, groups: ["*"]}}
rag: {url: "http://127.0.0.1:7878", token: t}
tenancy:
  tenants:
    - {name: a, groups: [g], access: {approvers: [lead]}}
`)
	if _, _, err := config.Load(config.Options{Path: path}); err != nil {
		t.Fatalf("valid config rejected: %v", err)
	}
}

func TestValidateAcceptsClientCredentials(t *testing.T) {
	path := writeYAML(t, `
rag: {url: "https://rag.example.com", client_id: sdd, client_secret: s, token_url: "https://idp.example.com/token"}
`)
	if _, _, err := config.Load(config.Options{Path: path}); err != nil {
		t.Fatalf("valid client credentials rejected: %v", err)
	}
}

func TestValidateReportsEveryProblem(t *testing.T) {
	_, _, err := config.Load(config.Options{Path: writeYAML(t, "log: {level: loud}\nrag: {collection: ''}\n")})
	if err == nil || !strings.Contains(err.Error(), "log.level") || !strings.Contains(err.Error(), "rag.collection") {
		t.Errorf("want both problems, got %v", err)
	}
}

func TestValidateServe(t *testing.T) {
	okAuth := func() config.Config {
		c := config.Default()
		c.Auth.OIDC = config.OIDC{Issuer: "https://idp.example.com", Audience: "sdd", ClientID: "cid"}
		c.Server.PublicURL = "https://sdd.example.com"
		c.UI.SessionKey = strings.Repeat("k", 32)
		c.RAG.URL = "https://rag.example.com"
		return c
	}
	tests := []struct {
		name   string
		mutate func(*config.Config)
		want   string
	}{
		{"unknown role", func(c *config.Config) { c.Server.Roles = []string{"web"} }, "server.roles"},
		{"worker without rag url", func(c *config.Config) { c.RAG.URL = ""; c.Server.Roles = []string{"api", "worker"} }, "rag.url"},
		{"auth without public url", func(c *config.Config) { c.Server.PublicURL = "" }, "server.public_url"},
		{"ui without client id", func(c *config.Config) { c.Server.Roles = []string{"api", "ui"}; c.Auth.OIDC.ClientID = "" }, "auth.oidc.client_id"},
		{"ui with short session key", func(c *config.Config) { c.Server.Roles = []string{"api", "ui"}; c.UI.SessionKey = "short" }, "ui.session_key"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := okAuth()
			tt.mutate(&c)
			err := c.ValidateServe()
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("want %q, got %v", tt.want, err)
			}
		})
	}
	if err := okAuth().ValidateServe(); err != nil {
		t.Errorf("complete serve config rejected: %v", err)
	}
	if err := config.Default().ValidateServe(); err != nil {
		t.Errorf("no auth, no worker: nothing more is required: %v", err)
	}
	c := okAuth()
	c.Server.Roles = []string{"api"}
	c.UI.SessionKey, c.Auth.OIDC.ClientID = "", ""
	if err := c.ValidateServe(); err != nil {
		t.Errorf("session key and client id are ui-only: %v", err)
	}
}

func TestAWorkerNeedsRagOrNotify(t *testing.T) {
	c := config.Default()
	c.Server.Roles = []string{"api", "worker"}
	if err := c.ValidateServe(); err == nil || !strings.Contains(err.Error(), "notify.url") {
		t.Fatalf("a worker with neither target: %v", err)
	}
	c.Notify.URL = "https://agents.example.com"
	if err := c.ValidateServe(); err != nil {
		t.Fatalf("a worker with only notify.url is valid: %v", err)
	}
}

func TestNotifyTokenOverHTTPNeedsAnInClusterHost(t *testing.T) {
	for url, ok := range map[string]bool{
		"http://any-agents-server.any-agents.svc.cluster.local:8087": true,
		"http://any-agents-server.any-agents.svc:8087":               true,
		"http://127.0.0.1:8087":                                      true,
		"http://agents.example.com:8087":                             false,
	} {
		c := config.Default()
		c.Database.URL = "file:/tmp/x.db"
		c.Notify.URL, c.Notify.TokenFile = url, "/tok"
		if err := c.Validate(); (err == nil) != ok {
			t.Errorf("%s: err = %v, want ok=%v", url, err, ok)
		}
	}
}
