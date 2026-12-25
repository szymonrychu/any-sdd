package cli_test

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/szymonrychu/any-sdd/internal/sdd"
)

const originLine = `{"external_ref":"lab:S-1","name":"old","title":"Old","status":"archived","origin":{"author":"alice","created_at":"2024-01-02T03:04:05Z","updated_at":"2024-02-03T04:05:06Z"},
"documents":[{"external_ref":"lab:S-1/plan@1","kind":"plan","body":"# Old\n\nfirst\n","origin":{"author":"alice","created_at":"2024-01-03T00:00:00Z"}},
 {"external_ref":"lab:S-1/request@1","kind":"request","body":"ask","origin":{"author":"alice","created_at":"2024-01-03T00:00:00Z"}}],
"tasks":[{"external_ref":"lab:T-1","title":"one","status":"done","origin":{"author":"bot","created_at":"2024-01-04T00:00:00Z"}},
 {"external_ref":"lab:T-2","title":"two","part_of":"lab:T-1","depends_on":["lab:T-1"],"origin":{"author":"bot","created_at":"2024-01-04T00:00:00Z"}}],
"comments":[{"external_ref":"lab:C-1","task":"lab:T-2","body":"note","origin":{"author":"bot","created_at":"2024-01-05T00:00:00Z"}}],
"decisions":[{"external_ref":"lab:D-1","question":"which?","options":["a","b"],"chosen":1,"origin":{"author":"bot","created_at":"2024-01-06T00:00:00Z"},"decided":{"author":"alice","created_at":"2024-01-07T00:00:00Z"}},
 {"external_ref":"lab:D-2","question":"how?","options":["a","b"],"answer":"neither","origin":{"author":"bot","created_at":"2024-01-06T00:00:00Z"},"decided":{"author":"alice","created_at":"2024-01-08T00:00:00Z"}}]}
`

func originFile(t *testing.T) string {
	t.Helper()
	f := filepath.Join(t.TempDir(), "old.ndjson")
	if err := os.WriteFile(f, []byte(originLine), 0o600); err != nil {
		t.Fatal(err)
	}
	return f
}

func TestAdminImportOriginKeepsDatesAndAuthorsAndRerunsCleanly(t *testing.T) {
	s := newSession(t, "")
	f := originFile(t)
	s.mustRun("admin", "import-origin", f)
	read := func() string {
		var out strings.Builder
		for _, args := range [][]string{{"spec", "get", "old"}, {"task", "list"}, {"history"}} {
			out.WriteString(s.mustRun(append(args, "-o", "json")...))
		}
		return out.String()
	}
	first := read()
	for _, want := range []string{`"created_by": "imported:alice"`, `"created_at": "2024-01-02T03:04:05Z"`, `"updated_at": "2024-02-03T04:05:06Z"`, `"status": "archived"`, `"created_by": "imported:bot"`} {
		if !strings.Contains(first, want) {
			t.Errorf("missing %s in\n%s", want, first)
		}
	}

	var rep struct{ Created, Skipped map[string]int }
	if err := json.Unmarshal([]byte(s.mustRun("admin", "import-origin", f, "-o", "json")), &rep); err != nil {
		t.Fatal(err)
	}
	for kind, n := range map[string]int{"specs": 1, "documents": 2, "tasks": 2, "comments": 1, "decisions": 2} {
		if rep.Created[kind] != 0 || rep.Skipped[kind] != n {
			t.Errorf("rerun %s: %d created, %d skipped, want 0 and %d", kind, rep.Created[kind], rep.Skipped[kind], n)
		}
	}
	if again := read(); again != first {
		t.Errorf("rerun changed data:\n%s\nwas\n%s", again, first)
	}
}

// Dates and authors can only be set through the admin command.
func TestAdminImportOriginRefusesNonAdmin(t *testing.T) {
	db := filepath.Join(t.TempDir(), "x.db")
	s := newSession(t, "database: {url: 'file:"+db+"'}\nlocal: {principal: {subject: dev, groups: [dev]}}\naccess: {writers: [dev], admins: [ops]}\n")
	if _, err := s.run("admin", "import-origin", originFile(t)); !errors.Is(err, sdd.ErrForbidden) {
		t.Fatalf("err %v", err)
	}
	if _, err := os.Stat(db); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("database exists after a refused run: %v", err)
	}
}
