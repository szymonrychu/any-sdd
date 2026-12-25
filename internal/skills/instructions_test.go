package skills_test

import (
	"testing"

	"github.com/szymonrychu/any-sdd/internal/skills"
)

// Clients cut server instructions after about 2,100 characters.
func TestInstructionsFitTheClientLimit(t *testing.T) {
	got := skills.Instructions("https://spec-driven-development.internal.example.com")
	t.Logf("instructions %d characters, full skill %d", len(got), len(skills.Text()))
	if len(got) >= 1900 {
		t.Errorf("instructions are %d characters, want under 1900", len(got))
	}
}
