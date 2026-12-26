package engine

import (
	"strings"

	"github.com/szymonrychu/any-sdd/internal/config"
	"github.com/szymonrychu/any-sdd/internal/sdd"
)

// LinkTenant is the tenant links name: t when the server is configured for
// several tenants, else "".
func (e *Engine) LinkTenant(t sdd.TenantID) sdd.TenantID {
	if len(e.tenantConfigs()) > 1 || e.cfg.Tenancy.Feed.URL != "" {
		return t
	}
	return ""
}

func (e *Engine) publicURL() string { return strings.TrimRight(e.cfg.Server.PublicURL, "/") }

// pageURL is the page of r in the web UI; "" without public_url or the ui role.
func (e *Engine) pageURL(t sdd.TenantID, r sdd.Ref) string {
	u := e.publicURL()
	if u == "" || !e.cfg.Server.Has(config.RoleUI) {
		return ""
	}
	kind := "/tasks/"
	if r.Type == sdd.NodeSpec {
		kind = "/specs/"
	}
	return sdd.WithTenant(u+kind+r.String(), e.LinkTenant(t))
}
