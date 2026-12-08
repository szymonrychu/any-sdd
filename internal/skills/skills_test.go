package skills_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/szymonrychu/any-sdd/internal/skills"
)

func TestInstallWritesSkillFile(t *testing.T) {
	dir := t.TempDir()
	path, err := skills.Install(dir)
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(dir, "any-sdd", "SKILL.md"); path != want {
		t.Fatalf("path = %q, want %q", path, want)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := string(b); !strings.HasPrefix(got, "---\nname: any-sdd\ndescription: ") || !strings.Contains(got, skills.Text()) {
		t.Fatalf("SKILL.md lacks frontmatter or body:\n%s", got)
	}
}
