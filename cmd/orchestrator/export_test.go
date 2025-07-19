package main

import (
	"context"
	"time"
)

// StartModelSync exposes startModelSync for tests.
func StartModelSync(specs []modelSpec, registry string, interval time.Duration) context.CancelFunc {
	return startModelSync(specs, registry, interval)
}
