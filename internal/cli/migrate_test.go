package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/damnedmaker/any-sdd/internal/cli"
)

func TestMigrateCreatesDatabaseAndExits(t *testing.T) {
	dir := t.TempDir()
	out, _, err := run(t, "data_dir: "+dir+"\n", "--tenant", "acme", "migrate")
	if err != nil || out != "migrated sqlite to version 22\n" {
		t.Fatalf("out %q err %v", out, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "tenants", "acme.db")); err != nil {
		t.Fatalf("tenant database not created: %v", err)
	}
}

func TestMigrateTwiceIsNoop(t *testing.T) {
	yaml := "database: {url: 'file:" + filepath.Join(t.TempDir(), "x.db") + "'}\n"
	for range 2 {
		out, _, err := run(t, yaml, "-o", "json", "migrate")
		var got struct {
			Driver  string
			Version int64
		}
		if err != nil || json.Unmarshal([]byte(out), &got) != nil || got.Driver != "sqlite" || got.Version != 22 {
			t.Fatalf("out %q err %v", out, err)
		}
	}
}

func TestMigrateDown(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.db")
	yaml := "database: {url: 'file:" + path + "'}\n"
	_, _, err := run(t, yaml, "migrate", "down", "16")
	if _, statErr := os.Stat(path); cli.ExitCode(err) != cli.ExitRuntime || !os.IsNotExist(statErr) {
		t.Fatalf("missing database: err %v, stat %v", err, statErr)
	}
	if _, _, err := run(t, yaml, "migrate"); err != nil {
		t.Fatal(err)
	}
	out, _, err := run(t, yaml, "migrate", "down", "16")
	if err != nil || out != "sqlite is at version 16\n" {
		t.Fatalf("out %q err %v", out, err)
	}
	if _, _, err := run(t, yaml, "migrate", "down", "x"); cli.ExitCode(err) != cli.ExitUsage {
		t.Errorf("down x: err %v", err)
	}
}

func TestMigrateRefusesRemote(t *testing.T) {
	_, _, err := run(t, "remote: {url: 'https://sdd.example'}\n", "migrate")
	if cli.ExitCode(err) != cli.ExitConfig || !strings.Contains(err.Error(), "local database") {
		t.Fatalf("err %v", err)
	}
}
