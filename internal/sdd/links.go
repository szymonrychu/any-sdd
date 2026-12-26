package sdd

import "net/url"

// WithTenant sets tenant=<t> in the query of link, a URL or a site path, before
// its fragment. It replaces a tenant that is there. With "" link is unchanged.
func WithTenant(link string, t TenantID) string {
	if t == "" {
		return link
	}
	u, err := url.Parse(link)
	if err != nil {
		return link
	}
	q := u.Query()
	q.Set("tenant", string(t))
	u.RawQuery = q.Encode()
	return u.String()
}
