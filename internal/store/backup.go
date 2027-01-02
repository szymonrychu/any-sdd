package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/damnedmaker/any-sdd/internal/sdd"
)

// Kind is the portable type of a backed-up column. JSON columns are TEXT in
// both dialects, so they are Text here.
type Kind int

// Column kinds. In a row, Text is a string, Int a number and Time a UTC
// string in BackupTimeLayout; NullTime is a Time or nil, NullInt an Int or nil.
const (
	Text Kind = iota
	Int
	Time
	NullTime
	NullInt
)

// BackupTimeLayout is the portable timestamp: microseconds (Postgres
// precision); SQLite keeps milliseconds of it.
const BackupTimeLayout = "2006-01-02T15:04:05.000000Z"

// sqliteTime is the {now} format SQLite columns hold; Events compares it as text.
const sqliteTime = "2006-01-02T15:04:05.000Z"

// Column is one backed-up column.
type Column struct {
	Name string
	Kind Kind
}

// BackupTable is one table: its columns, the order rows are read in and the
// identity column Postgres must override on insert and restart after.
type BackupTable struct {
	Name     string
	OrderBy  string
	Identity string
	Columns  []Column
}

func cols(kind Kind, names ...string) []Column {
	out := make([]Column, len(names))
	for i, n := range names {
		out[i] = Column{n, kind}
	}
	return out
}

func join(parts ...[]Column) []Column {
	var out []Column
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

func backupDocTable(name string, extra ...Column) BackupTable {
	return BackupTable{Name: name, OrderBy: "tenant_id, spec_id, version", Columns: join(cols(Text, "tenant_id"),
		cols(Int, "spec_id", "version"), cols(Text, "body", "note", "created_by", "external_ref"), cols(Time, "created_at"), extra)}
}

// BackupTables are every table, in restore (foreign key) order.
var BackupTables = []BackupTable{
	{Name: "specs", OrderBy: "id", Identity: "id", Columns: join(cols(Int, "id"),
		cols(Text, "tenant_id", "name", "title", "status", "labels", "created_by"), cols(Time, "created_at", "updated_at"), cols(Text, "external_ref"), cols(Int, "priority"), cols(NullInt, "base_loc"), cols(Text, "wait_note", "wait_date", "wait_armed"))},
	backupDocTable("plan_docs"),
	backupDocTable("retro_docs"),
	backupDocTable("research_docs", cols(Text, "topic")...),
	backupDocTable("impl_plan_docs", cols(Text, "goal", "architecture", "tech_stack", "constraints", "review_focus")...),
	{Name: "custom_docs", OrderBy: "tenant_id, spec_id, kind, version", Columns: join(cols(Text, "tenant_id"),
		cols(Int, "spec_id"), cols(Text, "kind"), cols(Int, "version"), cols(Text, "body", "note", "created_by", "external_ref"), cols(Time, "created_at"))},
	{Name: "approvals", OrderBy: "id", Identity: "id", Columns: join(cols(Int, "id"), cols(Text, "tenant_id"), cols(Int, "spec_id"),
		cols(Text, "verdict", "note", "by_subject", "by_name"), cols(Time, "at"), cols(Text, "versions"))},
	{Name: "tasks", OrderBy: "id", Identity: "id", Columns: join(cols(Int, "id"), cols(Text, "tenant_id"), cols(Int, "spec_id"),
		cols(Text, "title", "body", "kind", "status", "assignee", "created_by"), cols(Time, "created_at", "updated_at"), cols(Text, "external_ref", "labels", "evidence"))},
	{Name: "cards", OrderBy: "id", Identity: "id", Columns: join(cols(Int, "id"), cols(Text, "tenant_id"), cols(Int, "spec_id"),
		cols(Text, "kind", "topic"), cols(Int, "parent_id", "position"), cols(Text, "title", "body", "created_by"), cols(Time, "created_at", "updated_at"))},
	{Name: "comments", OrderBy: "id", Identity: "id", Columns: join(cols(Int, "id"), cols(Text, "tenant_id"), cols(Int, "spec_id", "task_id"),
		cols(Text, "body", "created_by", "external_ref"), cols(Time, "created_at"))},
	{Name: "todos", OrderBy: "id", Columns: join(cols(Int, "id"), cols(Text, "tenant_id"), cols(Int, "spec_id"),
		cols(Text, "title", "body", "state", "note", "tasks", "created_by"), cols(Time, "created_at"), cols(Text, "done_by"), cols(NullTime, "done_at"))},
	{Name: "links", OrderBy: "id", Identity: "id", Columns: join(cols(Int, "id"), cols(Text, "tenant_id"), cols(Int, "spec_id", "task_id"),
		cols(Text, "kind", "url", "created_by"), cols(Time, "created_at"))},
	{Name: "decisions", OrderBy: "id", Identity: "id", Columns: join(cols(Int, "id"), cols(Text, "tenant_id"), cols(Int, "spec_id", "task_id"),
		cols(Text, "question", "options", "option_ids", "option_loc"), cols(Int, "recommended", "chosen", "parent_id", "parent_option"), cols(Text, "note", "answer", "info_request", "decided_by", "decided_name"), cols(Int, "replaced_by", "withdrawn"), cols(NullTime, "decided_at", "decided_name_at"),
		cols(Text, "created_by", "external_ref"), cols(Time, "created_at"))},
	{Name: "edges", OrderBy: "tenant_id, from_type, from_id, relation, to_type, to_id", Columns: join(cols(Text, "tenant_id", "from_type"),
		cols(Int, "from_id"), cols(Text, "relation", "to_type"), cols(Int, "to_id"), cols(Text, "created_by"), cols(Time, "created_at"))},
	{Name: "events", OrderBy: "seq", Identity: "seq", Columns: join(cols(Int, "seq"), cols(Text, "tenant_id"), cols(Int, "spec_id"),
		cols(Text, "entity_type"), cols(Int, "entity_id"), cols(Text, "kind", "actor"), cols(Time, "at"), cols(Text, "detail"))},
	{Name: "subscriptions", OrderBy: "id", Identity: "id", Columns: join(cols(Int, "id"), cols(Text, "tenant_id"), cols(Int, "spec_id"),
		cols(Text, "agent", "session", "origin"), cols(Int, "level"), cols(Text, "state"), cols(Int, "cursor", "woke_to", "pending_from", "pending_to", "attempts", "next_attempt_at"),
		cols(NullTime, "last_delivered_at"), cols(Text, "last_error", "created_by"), cols(Time, "created_at", "updated_at"))},
	{Name: "issue_updates", OrderBy: "tenant_id, issue", Columns: join(cols(Text, "tenant_id", "issue", "labels"),
		cols(Int, "attempts", "next_attempt_at"), cols(Text, "last_error"), cols(Time, "updated_at"))},
	{Name: "rag_cursor", OrderBy: "tenant_id", Columns: join(cols(Text, "tenant_id"), cols(Int, "seq"), cols(Time, "updated_at"))},
}

// BackupTableNames lists BackupTables in restore order.
func BackupTableNames() []string {
	out := make([]string, len(BackupTables))
	for i, t := range BackupTables {
		out[i] = t.Name
	}
	return out
}

// Dialect names the store's database: sqlite or postgres.
func (s *Store) Dialect() string {
	if s.pg {
		return "postgres"
	}
	return "sqlite"
}

// ExportBackup calls emit with every row of BackupTables, table by table in
// restore order, from one snapshot (a SQLite read transaction, a Postgres
// repeatable-read one).
func (s *Store) ExportBackup(ctx context.Context, emit func(table string, row map[string]any) error) error {
	opts := &sql.TxOptions{ReadOnly: true}
	if s.pg {
		opts.Isolation = sql.LevelRepeatableRead
	}
	tx, err := s.ro.BeginTx(ctx, opts)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, t := range BackupTables {
		names := make([]string, len(t.Columns))
		for i, c := range t.Columns {
			names[i] = c.Name
		}
		// Names come from BackupTables, never from input.
		rows, err := tx.QueryContext(ctx, "SELECT "+strings.Join(names, ", ")+" FROM "+t.Name+" ORDER BY "+t.OrderBy)
		if err != nil {
			return fmt.Errorf("export %s: %w", t.Name, err)
		}
		if err := exportRows(ctx, rows, t, emit); err != nil {
			return fmt.Errorf("export %s: %w", t.Name, err)
		}
	}
	return nil
}

func exportRows(ctx context.Context, rows *sql.Rows, t BackupTable, emit func(string, map[string]any) error) (err error) {
	defer func() { err = errors.Join(err, rows.Close()) }()
	vals := make([]any, len(t.Columns))
	ptrs := make([]any, len(t.Columns))
	for i := range vals {
		ptrs[i] = &vals[i]
	}
	for rows.Next() {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := rows.Scan(ptrs...); err != nil {
			return err
		}
		row := make(map[string]any, len(t.Columns))
		for i, c := range t.Columns {
			if row[c.Name], err = portable(c.Kind, vals[i]); err != nil {
				return fmt.Errorf("column %s: %w", c.Name, err)
			}
		}
		if err := emit(t.Name, row); err != nil {
			return err
		}
	}
	return rows.Err()
}

// portable turns a scanned value into its row form.
func portable(k Kind, v any) (any, error) {
	if b, ok := v.([]byte); ok {
		v = string(b)
	}
	if k == NullTime {
		if v == nil {
			return nil, nil
		}
		k = Time
	}
	if k == NullInt {
		if v == nil {
			return nil, nil
		}
		k = Int
	}
	switch x := v.(type) {
	case int64:
		if k == Int {
			return x, nil
		}
	case time.Time:
		if k == Time {
			return x.UTC().Format(BackupTimeLayout), nil
		}
	case string:
		switch k {
		case Text:
			return x, nil
		case Time:
			at, err := time.Parse(time.RFC3339Nano, x)
			return at.UTC().Format(BackupTimeLayout), err
		}
	}
	return nil, fmt.Errorf("unexpected %T", v)
}

// ImportBackup wipes every tenant's data and inserts the rows next yields
// (io.EOF ends them, tables in restore order) in one transaction, then
// restarts the identity counters. Unless replace, it first checks inside that
// transaction that no tenant holds a spec and returns sdd.ErrExists
// otherwise, so check and wipe are atomic.
func (s *Store) ImportBackup(ctx context.Context, replace bool, next func() (string, map[string]any, error)) error {
	return s.Tx(ctx, func(tx *Tx) error {
		if err := tx.LockTables(ctx); err != nil {
			return err
		}
		if !replace {
			var n int
			if err := tx.row(ctx, "SELECT COUNT(*) FROM (SELECT 1 FROM specs LIMIT 1) s").Scan(&n); err != nil {
				return err
			}
			if n > 0 {
				return fmt.Errorf("the database holds specs; replace wipes every tenant first: %w", sdd.ErrExists)
			}
		}
		if err := tx.wipe(ctx); err != nil {
			return err
		}
		if err := tx.importRows(ctx, next); err != nil {
			return err
		}
		if !tx.pg {
			// AUTOINCREMENT counters follow the inserted ids; that of the
			// tasks has to pass the to-dos too
			_, err := tx.sqliteTaskCounter(ctx, 0)
			return err
		}
		for _, t := range BackupTables {
			if t.Identity == "" {
				continue
			}
			if _, err := tx.exec(ctx, fmt.Sprintf("SELECT setval(pg_get_serial_sequence('%[1]s', '%[2]s'), COALESCE(MAX(%[2]s), 0) + 1, false) FROM %[1]s",
				t.Name, t.Identity)); err != nil {
				return err
			}
		}
		_, err := tx.exec(ctx, `SELECT setval('tasks_id_seq', COALESCE(MAX(id), 0) + 1, false)
			FROM (SELECT id FROM tasks UNION ALL SELECT id FROM todos) n`)
		return err
	})
}

// LockTables keeps every other transaction out of BackupTables until this one
// ends. On Postgres one statement locks them in one order, so a pending commit
// is seen by the reads that follow; SQLite already has a single writer.
func (tx *Tx) LockTables(ctx context.Context) error {
	if !tx.pg {
		return nil
	}
	_, err := tx.exec(ctx, "LOCK TABLE "+strings.Join(BackupTableNames(), ", ")+" IN ACCESS EXCLUSIVE MODE")
	return err
}

func (tx *Tx) wipe(ctx context.Context) error {
	if tx.pg {
		_, err := tx.exec(ctx, "TRUNCATE "+strings.Join(BackupTableNames(), ", ")+" RESTART IDENTITY")
		return err
	}
	for _, t := range slices.Backward(BackupTables) {
		if _, err := tx.exec(ctx, "DELETE FROM "+t.Name); err != nil {
			return err
		}
	}
	_, err := tx.exec(ctx, "DELETE FROM sqlite_sequence")
	return err
}

// importRows inserts the rows next yields. Every row must carry exactly the
// table's columns and the tables must come in restore order.
func (tx *Tx) importRows(ctx context.Context, next func() (string, map[string]any, error)) error {
	pos := 0
	var cur *BackupTable
	var stmt *sql.Stmt
	defer func() {
		if stmt != nil {
			_ = stmt.Close()
		}
	}()
	for {
		name, row, err := next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if cur == nil || cur.Name != name {
			for pos < len(BackupTables) && BackupTables[pos].Name != name {
				pos++
			}
			if pos == len(BackupTables) {
				return fmt.Errorf("import: table %q is unknown or out of order: %w", name, sdd.ErrInvalid)
			}
			cur = &BackupTables[pos]
			if stmt != nil {
				_ = stmt.Close()
			}
			if stmt, err = tx.tx.PrepareContext(ctx, tx.rewrite(tx.insertSQL(*cur))); err != nil {
				return fmt.Errorf("import %s: %w", name, err)
			}
		}
		args, err := tx.insertArgs(*cur, row)
		if err != nil {
			return fmt.Errorf("import %s: %w: %w", name, sdd.ErrInvalid, err)
		}
		if _, err := stmt.ExecContext(ctx, args...); err != nil {
			return fmt.Errorf("import %s: %w", name, err)
		}
	}
}

func (tx *Tx) insertSQL(t BackupTable) string {
	names := make([]string, len(t.Columns))
	for i, c := range t.Columns {
		names[i] = c.Name
	}
	over := ""
	if tx.pg && t.Identity != "" {
		over = "OVERRIDING SYSTEM VALUE "
	}
	params := strings.TrimSuffix(strings.Repeat("?, ", len(names)), ", ")
	return "INSERT INTO " + t.Name + " (" + strings.Join(names, ", ") + ") " + over + "VALUES (" + params + ")"
}

func (tx *Tx) insertArgs(t BackupTable, row map[string]any) ([]any, error) {
	if len(row) != len(t.Columns) {
		return nil, fmt.Errorf("row has %d columns, want %d", len(row), len(t.Columns))
	}
	args := make([]any, len(t.Columns))
	for i, c := range t.Columns {
		v, ok := row[c.Name]
		if !ok {
			return nil, fmt.Errorf("row lacks column %s", c.Name)
		}
		var err error
		if args[i], err = tx.native(c.Kind, v); err != nil {
			return nil, fmt.Errorf("column %s: %w", c.Name, err)
		}
	}
	return args, nil
}

// native turns a row value into an insert argument. Only NullTime and NullInt take nil.
func (tx *Tx) native(k Kind, v any) (any, error) {
	if k == NullTime {
		if v == nil {
			return nil, nil
		}
		k = Time
	}
	if k == NullInt {
		if v == nil {
			return nil, nil
		}
		k = Int
	}
	switch x := v.(type) {
	case json.Number:
		if k == Int {
			return x.Int64()
		}
	case int64:
		if k == Int {
			return x, nil
		}
	case string:
		switch k {
		case Text:
			return x, nil
		case Time:
			at, err := time.Parse(time.RFC3339Nano, x)
			if err != nil || tx.pg {
				return at.UTC(), err
			}
			return at.UTC().Format(sqliteTime), nil
		}
	}
	return nil, fmt.Errorf("unexpected %T", v)
}
