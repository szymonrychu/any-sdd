package engine

import "time"

// SetNow replaces the engine clock used by the settle window.
func SetNow(e *Engine, now func() time.Time) { e.now = now }
