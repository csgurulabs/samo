package health

import "context"

// Checker starts background probes against a pool and flips backend liveness.
type Checker interface {
	Start(ctx context.Context)
	Wait()
}
