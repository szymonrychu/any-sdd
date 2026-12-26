package sdd_test

import (
	"testing"

	"github.com/szymonrychu/any-sdd/internal/sdd"
)

func TestWithTenant(t *testing.T) {
	for _, tc := range []struct {
		link   string
		tenant sdd.TenantID
		want   string
	}{
		{"/specs/S-1", "beta", "/specs/S-1?tenant=beta"},
		{"/specs/s/approvals#decision-4", "beta", "/specs/s/approvals?tenant=beta#decision-4"},
		{"/x?card=7", "beta", "/x?card=7&tenant=beta"},
		{"/x?tenant=acme", "beta", "/x?tenant=beta"},
		{"/specs/S-1", "", "/specs/S-1"},
	} {
		if got := sdd.WithTenant(tc.link, tc.tenant); got != tc.want {
			t.Errorf("WithTenant(%q, %q) = %q, want %q", tc.link, tc.tenant, got, tc.want)
		}
	}
}
