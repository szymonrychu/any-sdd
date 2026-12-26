package web

import (
	"html"
	"html/template"
	"net/http"
	"regexp"
	"strings"

	"github.com/szymonrychu/any-sdd/internal/sdd"
)

const tenantParam = "tenant"

// selected is the tenant a request asks for: header, query, cookie. Not trusted: Select checks it.
func (o *OIDC) selected(r *http.Request, s session) string {
	if t := r.Header.Get(sdd.TenantHeader); t != "" {
		return t
	}
	if t := r.URL.Query().Get(tenantParam); t != "" {
		return t
	}
	return o.chosen(r, s)
}

// namesTenant reports whether a request itself says which tenant it is for.
func namesTenant(r *http.Request) bool {
	return r.URL.Query().Get(tenantParam) != "" || r.Header.Get(sdd.TenantHeader) != ""
}

// linkTenant is the tenant the links of an answer name: p's, for a session
// login with several tenants; else "".
func (h *handler) linkTenant(r *http.Request, p sdd.Principal) sdd.TenantID {
	o := h.o.OIDC
	if o == nil || r.Header.Get("Authorization") != "" || len(o.c.Tenants(p.Groups)) < 2 {
		return ""
	}
	return p.TenantID
}

// remember stores t as the choice of s in the cookie; choose and guard use it.
func (o *OIDC) remember(w http.ResponseWriter, s session, t string) error {
	v, err := o.m.Seal("tenant", tenantChoice{Subject: s.Subject, Tenant: t})
	if err != nil {
		return err
	}
	o.m.SetCookie(w, tenantCookie, v)
	return nil
}

var siteAttr = regexp.MustCompile(`\b(href|action|data-src|data-approvals)="(/[^"]*)"`)

// sitePath reports whether v is a path of this site that is shown per tenant.
func sitePath(v string) bool {
	return strings.HasPrefix(v, "/") && !strings.HasPrefix(v, "//") && !strings.HasPrefix(v, "/static/") && !strings.HasPrefix(v, "/auth/")
}

// tenantLinks adds the tenant to the site paths of a rendered page.
func tenantLinks(page []byte, t sdd.TenantID) []byte {
	return siteAttr.ReplaceAllFunc(page, func(m []byte) []byte {
		sub := siteAttr.FindSubmatch(m)
		v := html.UnescapeString(string(sub[2]))
		if !sitePath(v) {
			return m
		}
		return []byte(string(sub[1]) + `="` + template.HTMLEscapeString(sdd.WithTenant(v, t)) + `"`)
	})
}

// tenantWriter adds the tenant to a Location header that is a site path.
type tenantWriter struct {
	http.ResponseWriter
	tenant sdd.TenantID
}

func (w tenantWriter) WriteHeader(code int) {
	if loc := w.Header().Get("Location"); sitePath(loc) {
		w.Header().Set("Location", sdd.WithTenant(loc, w.tenant))
	}
	w.ResponseWriter.WriteHeader(code)
}
