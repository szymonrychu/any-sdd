package migrations

import (
	"database/sql"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/pressly/goose/v3"
)

// TestDecisionStateKeepsExistingRows migrates to version 5, stores a decision,
// then applies the rest: the row stays open and unretired.
type target struct {
	name    string
	dialect goose.Dialect
	driver  Driver
	open    func(t *testing.T) *sql.DB
}

func targets() []target {
	return []target{
		{"sqlite", goose.DialectSQLite3, SQLite, func(t *testing.T) *sql.DB {
			db, err := sql.Open("sqlite", SQLiteDSN(filepath.Join(t.TempDir(), "a.db"), "_pragma=busy_timeout(5000)"))
			if err != nil {
				t.Fatal(err)
			}
			return db
		}},
		{"postgres", goose.DialectPostgres, Postgres, func(t *testing.T) *sql.DB {
			url := os.Getenv("ANY_SDD_TEST_POSTGRES_URL")
			if url == "" {
				t.Skip("ANY_SDD_TEST_POSTGRES_URL not set; Postgres migrations are proven in CI")
			}
			db, err := sql.Open("pgx", url)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec("DROP SCHEMA public CASCADE; CREATE SCHEMA public"); err != nil {
				t.Fatal(err)
			}
			return db
		}},
	}
}

// migrateAround migrates to version before, runs seed, then applies the rest.
func migrateAround(t *testing.T, tc target, before int64, seed func(db *sql.DB)) *sql.DB {
	t.Helper()
	db := tc.open(t)
	t.Cleanup(func() { _ = db.Close() })
	sub, err := fs.Sub(files, string(tc.driver))
	if err != nil {
		t.Fatal(err)
	}
	p, err := goose.NewProvider(tc.dialect, db, sub)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.UpTo(t.Context(), before); err != nil {
		t.Fatal(err)
	}
	seed(db)
	if _, err := p.Up(t.Context()); err != nil {
		t.Fatal(err)
	}
	return db
}

// TestDecisionStateKeepsExistingRows migrates to version 5, stores a decision,
// then applies the rest: the row stays open and unretired.
func TestDecisionStateKeepsExistingRows(t *testing.T) {
	for _, tc := range targets() {
		t.Run(tc.name, func(t *testing.T) {
			db := migrateAround(t, tc, 5, func(db *sql.DB) {
				for _, q := range []string{
					`INSERT INTO specs (tenant_id, name, title, created_by) VALUES ('t', 's', 'S', 'u')`,
					`INSERT INTO decisions (tenant_id, spec_id, question, created_by) VALUES ('t', 1, 'q', 'u')`,
				} {
					if _, err := db.Exec(q); err != nil {
						t.Fatal(err)
					}
				}
			})
			var replacedBy, withdrawn int64
			if err := db.QueryRow(`SELECT replaced_by, withdrawn FROM decisions`).Scan(&replacedBy, &withdrawn); err != nil {
				t.Fatal(err)
			}
			if replacedBy != 0 || withdrawn != 0 {
				t.Errorf("existing row got replaced_by %d withdrawn %d, want 0 0", replacedBy, withdrawn)
			}
		})
	}
}
