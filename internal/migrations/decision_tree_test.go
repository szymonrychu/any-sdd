package migrations

import (
	"database/sql"
	"testing"
)

// TestDecisionTreeNumbersExistingOptions migrates to version 10, stores a
// decision with three options, then applies the rest: the options get the ids
// 1, 2, 3 in order and the decision has no parent.
func TestDecisionTreeNumbersExistingOptions(t *testing.T) {
	for _, tc := range targets() {
		t.Run(tc.name, func(t *testing.T) {
			db := migrateAround(t, tc, 10, func(db *sql.DB) {
				for _, q := range []string{
					`INSERT INTO specs (tenant_id, name, title, created_by) VALUES ('t', 's', 'S', 'u')`,
					`INSERT INTO decisions (tenant_id, spec_id, question, options, created_by) VALUES ('t', 1, 'q', '["a","b","c"]', 'u')`,
					`INSERT INTO decisions (tenant_id, spec_id, question, created_by) VALUES ('t', 1, 'no options', 'u')`,
				} {
					if _, err := db.Exec(q); err != nil {
						t.Fatal(err)
					}
				}
			})
			var ids string
			var parent, parentOption int64
			if err := db.QueryRow(`SELECT option_ids, parent_id, parent_option FROM decisions WHERE id = 1`).Scan(&ids, &parent, &parentOption); err != nil {
				t.Fatal(err)
			}
			if ids != "[1,2,3]" && ids != "[1, 2, 3]" {
				t.Errorf("option_ids = %s, want [1,2,3]", ids)
			}
			if parent != 0 || parentOption != 0 {
				t.Errorf("parent = %d/%d, want 0/0", parent, parentOption)
			}
			if err := db.QueryRow(`SELECT option_ids FROM decisions WHERE id = 2`).Scan(&ids); err != nil {
				t.Fatal(err)
			}
			if ids != "[]" {
				t.Errorf("option_ids of a decision without options = %s, want []", ids)
			}
		})
	}
}
