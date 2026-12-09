package store_test

import (
	"database/sql"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/szymonrychu/any-sdd/internal/config"
	"github.com/szymonrychu/any-sdd/internal/store"
	"github.com/szymonrychu/any-sdd/internal/store/storetest"
)

func open(t *testing.T, d config.Database) *store.Store {
	t.Helper()
	s, err := store.Open(t.Context(), d)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func TestSQLite(t *testing.T) {
	storetest.Run(t, func(t *testing.T) *store.Store {
		return open(t, config.Database{Driver: "sqlite", URL: "file:" + filepath.Join(t.TempDir(), "sub", "a.db")})
	}, false)
}

// TestPostgres runs the suite on ANY_SDD_TEST_POSTGRES_URL (CI), each case on an emptied schema.
func TestPostgres(t *testing.T) {
	url := os.Getenv("ANY_SDD_TEST_POSTGRES_URL")
	if url == "" {
		t.Skip("ANY_SDD_TEST_POSTGRES_URL not set; the Postgres suite runs in CI")
	}
	storetest.Run(t, func(t *testing.T) *store.Store {
		db, err := sql.Open("pgx", url)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = db.Close() }()
		if _, err := db.Exec("DROP SCHEMA public CASCADE; CREATE SCHEMA public"); err != nil {
			t.Fatal(err)
		}
		return open(t, config.Database{Driver: "postgres", URL: url})
	}, true)
}

func TestOpenRefusesInMemory(t *testing.T) {
	if _, err := store.Open(t.Context(), config.Database{Driver: "sqlite", URL: "file::memory:"}); err == nil {
		t.Fatal("in-memory sqlite opened")
	}
}

func TestOpenSQLiteUnescapesPathOnce(t *testing.T) {
	dir := t.TempDir()
	open(t, config.Database{Driver: "sqlite", URL: "file:" + dir + "/a%20b.db"})
	if _, err := os.Stat(filepath.Join(dir, "a b.db")); err != nil {
		t.Fatal(err)
	}
}

func TestOpenSQLiteKeepsURLParams(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.db")
	open(t, config.Database{Driver: "sqlite", URL: "file:" + path + "?_pragma=application_id(4242)"})
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	var id int
	if err := db.QueryRowContext(t.Context(), "PRAGMA application_id").Scan(&id); err != nil || id != 4242 {
		t.Fatalf("application_id = %d (%v), want 4242", id, err)
	}
}

func TestOpenSQLiteFromDataDirWithURLCharacters(t *testing.T) {
	cfg := config.Default()
	name := "100% sure#x"
	if runtime.GOOS != "windows" {
		name = "100% sure?#x" // ? is an illegal filename character on Windows
	}
	cfg.DataDir = filepath.Join(t.TempDir(), name)
	open(t, cfg.DatabaseFor("acme"))
	if _, err := os.Stat(filepath.Join(cfg.DataDir, "tenants", "acme.db")); err != nil {
		t.Fatal(err)
	}
}
