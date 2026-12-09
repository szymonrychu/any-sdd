package store_test

import (
	"database/sql"
	"os"
	"path/filepath"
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
