// Package skills holds the agent skill of any-sdd: the full text (the SKILL.md
// file of `skills install` and an MCP resource) and the short MCP server
// instructions. Clients cut long instructions after about 2,100 characters.
package skills

import (
	_ "embed"
	"os"
	"path/filepath"
	"strings"
)

//go:embed any-sdd.md
var body string

//go:embed instructions.md
var short string

const (
	// Name is the skill name and the directory it installs into.
	Name        = "any-sdd"
	description = "Run spec-driven development with any-sdd: specs, plans, approvals, tasks, blockers and the deliverable graph. Use it to plan, track and review work."
)

// Instructions is what every MCP session gets, plus, when reviewURL (the public
// base URL of the web UI) is set, the address of the review page; with tenants
// that address names the tenant.
func Instructions(reviewURL string, tenants bool) string {
	out := strings.TrimSpace(short) + "\n"
	if reviewURL == "" {
		return out
	}
	return out + "\nReview page: " + strings.TrimRight(reviewURL, "/") +
		"/specs/<spec>/approvals" + tenantQuery(tenants) + ". The owner answers decisions and approves there; give the link whenever you ask for either.\n"
}

// Text is the full skill body.
func Text() string { return strings.TrimSpace(body) + "\n" }

// Full is Text plus the review page addresses, when reviewURL is set.
func Full(reviewURL string, tenants bool) string {
	if reviewURL == "" {
		return Text()
	}
	base := strings.TrimRight(reviewURL, "/")
	return Text() + "\nThe owner answers a spec's decisions on its review page: " + base +
		"/specs/<spec>/approvals" + tenantQuery(tenants) + " (the spec name or S-<n> for <spec>); approving works there and on the spec page " +
		base + "/specs/<spec>" + tenantQuery(tenants) + ". Give the review link whenever you ask the owner to answer or approve.\n"
}

func tenantQuery(tenants bool) string {
	if tenants {
		return "?tenant=<tenant>"
	}
	return ""
}

// Install writes <dir>/any-sdd/SKILL.md and returns its path.
func Install(dir string) (string, error) {
	path := filepath.Join(dir, Name, "SKILL.md")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	return path, os.WriteFile(path, []byte("---\nname: "+Name+"\ndescription: "+description+"\n---\n\n"+Text()), 0o644)
}
