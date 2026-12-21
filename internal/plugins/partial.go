package plugins

import (
	"context"
	"fmt"
	"sync"
)

type partialKey struct{}

// PartialCollector accumulates the reasons a plugin scan produced incomplete results.
// It is safe for concurrent use.
type PartialCollector struct {
	mu      sync.Mutex
	reasons []string
}

// WithPartialCollector returns a context carrying a new collector. The plugin runner uses
// it to learn about best-effort failures that did not abort the scan.
func WithPartialCollector(ctx context.Context) (context.Context, *PartialCollector) {
	c := &PartialCollector{}
	return context.WithValue(ctx, partialKey{}, c), c
}

// ReportPartial records that the running plugin's results are incomplete. It is a no-op
// when ctx carries no collector, so plugins can call it unconditionally.
func ReportPartial(ctx context.Context, format string, args ...any) {
	c, ok := ctx.Value(partialKey{}).(*PartialCollector)
	if !ok {
		return
	}
	c.mu.Lock()
	c.reasons = append(c.reasons, fmt.Sprintf(format, args...))
	c.mu.Unlock()
}

// Reasons returns a copy of the recorded reasons.
func (c *PartialCollector) Reasons() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string(nil), c.reasons...)
}
