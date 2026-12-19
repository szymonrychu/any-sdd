package migrations

import (
	"database/sql"
	"testing"
)

// TestSpecPriorityBackfillsFromIDDesc migrates to version 7, stores specs in
// two tenants, then applies the rest: ranks follow id descending per tenant.
func TestSpecPriorityBackfillsFromIDDesc(t *testing.T) {
	for _, tc := range targets() {
		t.Run(tc.name, func(t *testing.T) {
			db := migrateAround(t, tc, 7, func(db *sql.DB) {
				for _, q := range []string{
					`INSERT INTO specs (tenant_id, name, title, created_by) VALUES ('t', 'one', 'S', 'u')`,
					`INSERT INTO specs (tenant_id, name, title, created_by) VALUES ('o', 'other', 'S', 'u')`,
					`INSERT INTO specs (tenant_id, name, title, created_by) VALUES ('t', 'two', 'S', 'u')`,
					`INSERT INTO specs (tenant_id, name, title, created_by) VALUES ('t', 'three', 'S', 'u')`,
				} {
					if _, err := db.Exec(q); err != nil {
						t.Fatal(err)
					}
				}
			})
			rows, err := db.Query(`SELECT name, priority FROM specs ORDER BY id`)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = rows.Close() }()
			got := map[string]int{}
			for rows.Next() {
				var n string
				var p int
				if err := rows.Scan(&n, &p); err != nil {
					t.Fatal(err)
				}
				got[n] = p
			}
			want := map[string]int{"one": 3, "two": 2, "three": 1, "other": 1}
			for n, p := range want {
				if got[n] != p {
					t.Errorf("priority of %s = %d, want %d", n, got[n], p)
				}
			}
		})
	}
}
