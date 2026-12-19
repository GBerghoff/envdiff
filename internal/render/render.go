// Package render formats snapshots and diffs for human consumption.
// Implementations handle terminal output and markdown export.
package render

import (
	"github.com/GBerghoff/envdiff/internal/diff"
	"github.com/GBerghoff/envdiff/internal/snapshot"
)

// Renderer formats snapshots and diffs for display.
type Renderer interface {
	RenderSnapshot(s *snapshot.Snapshot) string
	RenderDiff(d *diff.Diff) string
}
