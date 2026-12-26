package config

import (
	"errors"
	"fmt"
	"maps"
	"net"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/szymonrychu/any-sdd/internal/sdd"
)

// roles are the valid server roles.
var roles = []string{string(RoleAPI), string(RoleMCP), string(RoleUI), string(RoleWorker)}

// wildcardGroup matches every role group; it is valid only in local.principal.groups.
const wildcardGroup = "*"

var tenantRe = regexp.MustCompile(`^[a-z0-9_-]{1,64}$`)

var headerRe = regexp.MustCompile(`^[A-Za-z0-9-]+$`)

var credentialHeaders = []string{"Authorization", "Cookie", "Proxy-Authorization"}

// CheckTenant reports whether name is a valid tenant name; it wraps ErrInvalid.
func CheckTenant(name string) error {
	if !tenantRe.MatchString(name) {
		return fmt.Errorf("tenant %q must match %s: %w", name, tenantRe, ErrInvalid)
	}
	return nil
}

// problems collects validation messages.
type problems []error

func (p *problems) add(format string, a ...any) { *p = append(*p, fmt.Errorf(format, a...)) }

func (p problems) err() error {
	if len(p) == 0 {
		return nil
	}
	return fmt.Errorf("%w: %w", ErrInvalid, errors.Join(p...))
}

func (p *problems) oneOf(path, val string, allowed ...string) {
	if !slices.Contains(allowed, val) {
		p.add("%s: %q is not one of %v", path, val, allowed)
	}
}

// httpURL reports whether raw is an http or https URL with a host.
func httpURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Host != "" && (u.Scheme == "http" || u.Scheme == "https")
}

// Validate checks the configuration and reports every problem at once.
func (c Config) Validate() error {
	var p problems
	p.oneOf("database.driver", c.Database.Driver, "sqlite", "postgres")
	if c.Database.Driver == "postgres" && c.Database.URL == "" {
		p.add("database.url: required for the postgres driver")
	}
	if c.Database.URL == "" && c.Database.Driver == "sqlite" {
		p.add("database.url: required")
	}
	p.oneOf("log.level", c.Log.Level, "debug", "info", "warn", "error")
	p.oneOf("log.format", c.Log.Format, "text", "json")
	if iss := c.Auth.OIDC.Issuer; iss != "" {
		if u, err := url.Parse(iss); err != nil || u.Host == "" || u.Scheme != "https" && (u.Scheme != "http" || !Loopback(u.Hostname())) {
			p.add("auth.oidc.issuer: %q must be an https URL (http only on a loopback host)", iss)
		}
	}
	for _, from := range slices.Sorted(maps.Keys(c.Auth.Claims.GroupsMap)) {
		if to := c.Auth.Claims.GroupsMap[from]; to == "" || to == wildcardGroup {
			p.add("auth.claims.groups_map.%s: %q is not a group a token may grant (empty, or the wildcard reserved for local.principal.groups)", from, to)
		}
	}
	for _, azp := range slices.Sorted(maps.Keys(c.Auth.AgentClients)) {
		if azp == "" || c.Auth.AgentClients[azp] == "" {
			p.add("auth.agent_clients.%s: the client and its display name may not be empty", azp)
		}
	}
	if h := c.Auth.AgentSessionHeader; h != "" && !headerRe.MatchString(h) {
		p.add("auth.agent_session_header: %q must match %s", h, headerRe)
	}
	if h := c.Auth.AgentSessionHeader; slices.ContainsFunc(credentialHeaders, func(c string) bool { return strings.EqualFold(c, h) }) {
		p.add("auth.agent_session_header: %q carries a credential and would be shown as the session name", h)
	}
	if !tenantRe.MatchString(c.Tenancy.DefaultTenant) {
		p.add("tenancy.default_tenant: %q must match %s", c.Tenancy.DefaultTenant, tenantRe)
	}
	seen := map[string]bool{}
	for i, t := range c.Tenancy.Tenants {
		path := fmt.Sprintf("tenancy.tenants[%d]", i)
		switch {
		case !tenantRe.MatchString(t.Name):
			p.add("%s.name: %q must match %s", path, t.Name, tenantRe)
		case seen[t.Name]:
			p.add("%s.name: %q is duplicated", path, t.Name)
		}
		seen[t.Name] = true
		if len(t.Groups) == 0 {
			p.add("%s.groups: at least one group required", path)
		}
		if slices.Contains(t.Groups, wildcardGroup) {
			p.add("%s.groups: group %q is reserved for local.principal.groups", path, wildcardGroup)
		}
		t.Access.validate(&p, path+".access")
	}
	c.validateFeed(&p)
	c.Access.validate(&p, "access")
	if c.Remote.URL != "" && !httpURL(c.Remote.URL) {
		p.add("remote.url: must be an http or https URL")
	}
	if c.RAG.URL != "" && !httpURL(c.RAG.URL) {
		p.add("rag.url: must be an http or https URL")
	} else if u, err := url.Parse(c.RAG.URL); c.RAG.Token != "" && err == nil && u.Scheme == "http" && !Loopback(u.Hostname()) {
		p.add("rag.token: refusing to send a token over cleartext http to %s, use https", u.Hostname())
	}
	if c.RAG.ClientSecret == "" && (c.RAG.TokenURL != "" || c.RAG.ClientID != "") {
		p.add("rag.client_secret: required when rag.token_url or rag.client_id is set")
	}
	if c.RAG.ClientSecret != "" {
		if c.RAG.Token != "" {
			p.add("rag.client_secret: set either rag.token or rag.client_secret, not both")
		}
		if c.RAG.TokenURL == "" {
			p.add("rag.token_url: required with rag.client_secret")
		} else if u, err := url.Parse(c.RAG.TokenURL); err != nil || !httpURL(c.RAG.TokenURL) {
			p.add("rag.token_url: must be an http or https URL")
		} else if u.Scheme == "http" && !Loopback(u.Hostname()) {
			p.add("rag.token_url: refusing to send the client secret over cleartext http to %s, use https", u.Hostname())
		}
		if c.RAG.ClientID == "" {
			p.add("rag.client_id: required with rag.client_secret")
		}
		if u, err := url.Parse(c.RAG.URL); err == nil && u.Scheme == "http" && !Loopback(u.Hostname()) {
			p.add("rag.client_secret: refusing to send a token over cleartext http to %s, use https", u.Hostname())
		}
	}
	if c.RAG.Collection == "" {
		p.add("rag.collection: required")
	}
	if c.RAG.Interval < time.Second {
		p.add("rag.interval: must be at least 1s")
	}
	if c.Notify.URL != "" && !httpURL(c.Notify.URL) {
		p.add("notify.url: must be an http or https URL")
	} else if u, err := url.Parse(c.Notify.URL); c.Notify.TokenFile != "" && err == nil && u.Scheme == "http" && !Loopback(u.Hostname()) && !inCluster(u.Hostname()) {
		p.add("notify.token_file: refusing to send a token over cleartext http to %s, use https", u.Hostname())
	}
	for _, t := range slices.Sorted(maps.Keys(c.Notify.WakeAgents)) {
		if err := CheckTenant(t); err != nil {
			p.add("notify.wake_agents: %v", err)
		}
		if !sdd.ValidAgent(c.Notify.WakeAgents[t]) {
			p.add("notify.wake_agents.%s: must be <namespace>/<name>", t)
		}
	}
	if len(c.Notify.Start) > 0 && len(c.Auth.AgentClients) == 0 {
		p.add("notify.start: requires auth.agent_clients, without it a started session's own writes wake it again")
	}
	for _, agent := range slices.Sorted(maps.Keys(c.Notify.Start)) {
		if !sdd.ValidAgent(agent) {
			p.add("notify.start: agent %q must be <namespace>/<name>", agent)
		}
		if u, err := url.Parse(c.Notify.Start[agent]); err != nil || strings.Trim(u.Path, "/") == "" || u.Scheme != "" || u.Host != "" || u.RawQuery != "" || u.Fragment != "" || strings.Contains(u.Path, "..") {
			p.add("notify.start.%s: must be a path under notify.url", agent)
		}
	}
	if c.Notify.Interval < time.Second {
		p.add("notify.interval: must be at least 1s")
	}
	return p.err()
}

func (c Config) validateFeed(p *problems) {
	f := c.Tenancy.Feed
	if f.URL == "" {
		return
	}
	if !httpURL(f.URL) {
		p.add("tenancy.feed.url: must be an http or https URL")
	}
	if len(c.Tenancy.Tenants) == 0 {
		p.add("tenancy.tenants: declare at least one tenant when tenancy.feed.url is set")
	}
	for i, r := range f.Reserved {
		if err := CheckTenant(r); err != nil {
			p.add("tenancy.feed.reserved[%d]: %v", i, err)
		}
	}
	if f.TokenFile == "" {
		p.add("tenancy.feed.token_file: required with tenancy.feed.url")
	}
	if len(f.Groups) == 0 {
		p.add("tenancy.feed.groups: at least one group required with tenancy.feed.url")
	}
	if slices.Contains(f.Groups, wildcardGroup) {
		p.add("tenancy.feed.groups: group %q is reserved for local.principal.groups", wildcardGroup)
	}
	if f.Every < time.Second {
		p.add("tenancy.feed.every: must be at least 1s")
	}
	if f.Stale < f.Every {
		p.add("tenancy.feed.stale: must be at least tenancy.feed.every")
	}
}

func (a Access) validate(p *problems, path string) {
	for _, r := range []struct {
		name   string
		groups []string
	}{{"readers", a.Readers}, {"writers", a.Writers}, {"approvers", a.Approvers}, {"admins", a.Admins}} {
		if slices.Contains(r.groups, wildcardGroup) {
			p.add("%s.%s: group %q is reserved for local.principal.groups", path, r.name, wildcardGroup)
		}
	}
}

func (c Config) validateRoles(p *problems) {
	for i, r := range c.Server.Roles {
		p.oneOf(fmt.Sprintf("server.roles[%d]", i), r, roles...)
	}
}

// inCluster reports whether host is a Kubernetes service name (.svc or .svc.cluster.local).
func inCluster(host string) bool {
	return strings.HasSuffix(host, ".svc") || strings.HasSuffix(host, ".svc.cluster.local")
}

// Loopback reports whether host is localhost or a loopback IP.
func Loopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// ValidateServe checks what only a serving process needs, on top of Validate:
// known roles, rag.url or notify.url for the worker, and with an issuer the audience and the
// public URL (it names the protected resource), plus for the ui role the client
// id and a session key of at least 32 characters. Client commands never call it.
func (c Config) ValidateServe() error {
	var p problems
	c.validateRoles(&p)
	if _, _, err := net.SplitHostPort(c.Views.Listen); err != nil {
		p.add("views.listen: %q must be host:port", c.Views.Listen)
	}
	if c.Server.Has(RoleWorker) && c.RAG.URL == "" && c.Notify.URL == "" {
		p.add("rag.url: required to serve when server.roles has worker, unless notify.url is set")
	}
	if c.Auth.OIDC.Issuer != "" {
		if c.Auth.OIDC.Audience == "" {
			p.add("auth.oidc.audience: required to serve when auth.oidc.issuer is set")
		}
		if c.Server.PublicURL == "" {
			p.add("server.public_url: required to serve when auth.oidc.issuer is set (it names the protected resource)")
		}
		if c.Server.Has(RoleUI) {
			if c.Auth.OIDC.ClientID == "" {
				p.add("auth.oidc.client_id: required to serve when auth.oidc.issuer is set and server.roles has ui (browser login)")
			}
			if len(c.UI.SessionKey) < 32 {
				p.add("ui.session_key: at least 32 characters required to serve when auth.oidc.issuer is set and server.roles has ui")
			}
		}
	}
	return p.err()
}
