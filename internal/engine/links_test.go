package engine_test

import (
	"path/filepath"
	"testing"

	"github.com/szymonrychu/any-sdd/internal/config"
	"github.com/szymonrychu/any-sdd/internal/engine"
	"github.com/szymonrychu/any-sdd/internal/sdd"
)

func TestAnswersCarryTheirPage(t *testing.T) {
	for _, tc := range []struct {
		name    string
		tenants []config.TenantConfig
		query   string
	}{
		{"two tenants", []config.TenantConfig{{Name: "a", Groups: []string{"w"}}, {Name: "b", Groups: []string{"w"}}}, "?tenant=a"},
		{"one tenant", nil, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := config.Default()
			cfg.Database = config.Database{Driver: "sqlite", URL: "file:" + filepath.Join(t.TempDir(), "sdd.db")}
			cfg.Access = config.Access{Writers: []string{"w"}, Readers: []string{"w"}}
			cfg.Server.PublicURL = "https://sdd.example.com/"
			cfg.Tenancy.Tenants = tc.tenants
			e, err := engine.New(t.Context(), &cfg, "")
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = e.Close() })
			task := newTask(t, e, "s", "t", 0)
			if got, want := must(e.GetSpec(t.Context(), writer, "s")).Spec.URL, "https://sdd.example.com/specs/S-1"+tc.query; got != want {
				t.Errorf("spec url = %q, want %q", got, want)
			}
			if got, want := must(e.GetTask(t.Context(), writer, task.ID)).URL, "https://sdd.example.com/tasks/T-1"+tc.query; got != want {
				t.Errorf("task url = %q, want %q", got, want)
			}
			if got := must(e.ListTasks(t.Context(), writer, sdd.TaskFilter{}))[0].URL; got != "" {
				t.Errorf("listed task url = %q, want none", got)
			}
		})
	}
}
