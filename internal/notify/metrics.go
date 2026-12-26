package notify

import (
	"fmt"
	"io"
	"maps"
	"net/http"
	"slices"
	"sync"

	"github.com/szymonrychu/any-sdd/internal/sdd"
)

const (
	kindPing  = "ping"
	kindStart = "start"
)

// Metrics counts the successful deliveries of this process and serves them in
// the Prometheus text format. The zero value is ready; a nil one counts nothing.
type Metrics struct {
	mu     sync.Mutex
	counts map[string]int
}

func (m *Metrics) delivered(t sdd.TenantID, u sdd.Subscription, kind string) {
	if m == nil {
		return
	}
	// tenant, agent and kind are validated names, so %q needs no other escaping
	labels := fmt.Sprintf(`tenant=%q,spec="S-%d",agent=%q,kind=%q`, t, u.SpecID, u.Agent, kind)
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.counts == nil {
		m.counts = map[string]int{}
	}
	m.counts[labels]++
}

// ServeHTTP writes the counters.
func (m *Metrics) ServeHTTP(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	_, _ = io.WriteString(w, "# HELP any_sdd_deliveries_total Wake messages the receiver accepted.\n# TYPE any_sdd_deliveries_total counter\n")
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, labels := range slices.Sorted(maps.Keys(m.counts)) {
		_, _ = fmt.Fprintf(w, "any_sdd_deliveries_total{%s} %d\n", labels, m.counts[labels])
	}
}
