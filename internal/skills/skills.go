// Package skills holds the agent skill of any-sdd: the text used as MCP server
// instructions and the SKILL.md file written by `skills install`.
package skills

import (
	_ "embed"
	"os"
	"path/filepath"
	"strings"
)

//go:embed any-sdd.md
var body string

const (
	// Name is the skill name and the directory it installs into.
	Name        = "any-sdd"
	description = "Run spec-driven development with any-sdd: specs, plans, approvals, tasks, blockers and the deliverable graph. Use it to plan, track and review work."
)

// Instructions is Text plus, when reviewURL (the public base URL of the web UI)
// is set, the address of the review page where the owner answers a spec's
// decisions; the owner can approve there or on the spec page.
func Instructions(reviewURL string) string {
	if reviewURL == "" {
		return Text()
	}
	return Text() + "\nThe owner answers a spec's decisions on its review page: " + strings.TrimRight(reviewURL, "/") +
		"/specs/<spec>/approvals (the spec name or S-<n> for <spec>); approving works there and on the spec page " +
		strings.TrimRight(reviewURL, "/") + "/specs/<spec>. Give the review link whenever you ask the owner to answer or approve.\n"
}

// Text is the skill body, used as the MCP server instructions.
func Text() string { return strings.TrimSpace(body) + "\n" }

// Install writes <dir>/any-sdd/SKILL.md and returns its path.
func Install(dir string) (string, error) {
	path := filepath.Join(dir, Name, "SKILL.md")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	return path, os.WriteFile(path, []byte("---\nname: "+Name+"\ndescription: "+description+"\n---\n\n"+Text()), 0o644)
}
