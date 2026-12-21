package render

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/GBerghoff/envdiff/internal/diff"
	"github.com/GBerghoff/envdiff/internal/snapshot"
)

func TestCLIRenderer_RenderSnapshot(t *testing.T) {
	snap := &snapshot.Snapshot{
		Hostname: "test-host",
		System: snapshot.SystemInfo{
			OS:        "linux",
			OSVersion: "Ubuntu 22.04",
			Arch:      "amd64",
			Kernel:    "5.15.0",
			CPUCores:  8,
			MemoryGB:  16,
		},
		Runtime: map[string]*snapshot.RuntimeInfo{
			"go":   {Version: "1.22.0", Path: "/usr/bin/go"},
			"node": {Version: "20.0.0", Path: "/usr/bin/node"},
		},
		Env: map[string]string{
			"NODE_ENV": "development",
			"API_KEY":  "[REDACTED]",
		},
		Packages: &snapshot.PackageInfo{
			Manager: "apt",
			Items: map[string]string{
				"git":  "2.43.0",
				"curl": "8.5.0",
			},
		},
	}

	renderer := NewCLI()
	output := ansi.Strip(renderer.RenderSnapshot(snap))

	for _, want := range []string{
		"test-host",
		"SYSTEM",
		"RUNTIME",
		"1.22.0",
		"ENVIRONMENT",
		"2 variables (1 redacted)",
		"PACKAGES (apt)",
		"curl",
		"2.43.0",
	} {
		if !strings.Contains(output, want) {
			t.Errorf("RenderSnapshot() missing %q in output:\n%s", want, output)
		}
	}
}

func TestCLIRenderer_RenderDiff(t *testing.T) {
	diffResult := &diff.Diff{
		Nodes: []string{"local", "ci"},
		Errors: map[string]string{
			"broken-node": "connection refused",
		},
		Summary: diff.Summary{
			TotalNodes: 2,
			Different:  3,
			Equal:      3,
			Redacted:   1,
		},
		Diffs: map[string]map[string]*diff.FieldDiff{
			"runtime": {
				"go": {
					Status: diff.StatusDifferent,
					NodeValues: map[string]any{
						"local": "1.22.0",
						"ci":    "1.21.0",
					},
				},
				"git": {
					Status: diff.StatusEqual,
					NodeValues: map[string]any{
						"local": "2.44.0",
						"ci":    "2.44.0",
					},
				},
			},
			"package": {
				"curl": {
					Status: diff.StatusDifferent,
					NodeValues: map[string]any{
						"local": "8.5.0",
						"ci":    nil,
					},
				},
			},
			"env": {
				"NODE_ENV": {
					Status: diff.StatusDifferent,
					NodeValues: map[string]any{
						"local": "development",
						"ci":    "production",
					},
				},
				"TZ": {
					Status: diff.StatusEqual,
					NodeValues: map[string]any{
						"local": "UTC",
						"ci":    "UTC",
					},
				},
				"API_KEY": {
					Status: diff.StatusRedacted,
					NodeValues: map[string]any{
						"local": "[REDACTED]",
						"ci":    "[REDACTED]",
					},
				},
			},
			"system": {
				"os": {
					Status: diff.StatusDifferent,
					NodeValues: map[string]any{
						"local": "darwin",
						"ci":    "linux",
					},
				},
				"arch": {
					Status: diff.StatusEqual,
					NodeValues: map[string]any{
						"local": "amd64",
						"ci":    "amd64",
					},
				},
			},
		},
		Snapshots: map[string]*snapshot.Snapshot{},
	}

	renderer := NewCLI()
	output := ansi.Strip(renderer.RenderDiff(diffResult))

	for _, want := range []string{
		"local ↔ ci",
		"broken-node: connection refused",
		"RUNTIME",
		"PACKAGES",
		"(missing)",
		"ENVIRONMENT",
		"1 variables match",
		"SYSTEM",
		"1 fields match",
		"3 different · 3 equal · 1 redacted",
		"Note: Redacted values not compared.",
	} {
		if !strings.Contains(output, want) {
			t.Errorf("RenderDiff() missing %q in output:\n%s", want, output)
		}
	}
}

func TestCLIRenderer_RenderDiff_MultiNode(t *testing.T) {
	d := &diff.Diff{
		Nodes: []string{"prod-1", "prod-2", "staging"},
		Summary: diff.Summary{
			TotalNodes: 3,
			Different:  2,
		},
		Diffs: map[string]map[string]*diff.FieldDiff{
			"runtime": {
				"go": {
					Status:   diff.StatusDifferent,
					Majority: "1.22.0",
					Outliers: []string{"staging"},
					NodeValues: map[string]any{
						"prod-1":  "1.22.0",
						"prod-2":  "1.22.0",
						"staging": "1.21.0",
					},
				},
				"node": {
					Status: diff.StatusDifferent,
					NodeValues: map[string]any{
						"prod-1":  "18.0.0",
						"prod-2":  "20.0.0",
						"staging": "22.0.0",
					},
				},
			},
		},
	}

	output := ansi.Strip(NewCLI().RenderDiff(d))
	if !strings.Contains(output, "(outliers: staging=1.21.0)") {
		t.Errorf("expected outlier annotation in multi-node diff:\n%s", output)
	}
	if !strings.Contains(output, "prod-1=18.0.0, prod-2=20.0.0, staging=22.0.0") {
		t.Errorf("expected all node values when no majority exists:\n%s", output)
	}
}

func TestMarkdownRenderer_RenderSnapshot(t *testing.T) {
	snap := &snapshot.Snapshot{
		Hostname:     "test-host",
		Timestamp:    "2024-01-01T00:00:00Z",
		CollectedVia: "local",
		System: snapshot.SystemInfo{
			OSVersion: "Ubuntu 22.04",
			Arch:      "amd64",
			Kernel:    "5.15.0",
			CPUCores:  8,
			MemoryGB:  16,
		},
		Runtime: map[string]*snapshot.RuntimeInfo{
			"go": {Version: "1.22.0", Path: "/usr/bin/go"},
		},
		Env: map[string]string{
			"NODE_ENV": "development",
			"SECRET":   "[REDACTED]",
		},
		Packages: &snapshot.PackageInfo{
			Manager: "apt",
			Items: map[string]string{
				"git": "2.43.0",
			},
		},
	}

	renderer := NewMarkdown()
	output := renderer.RenderSnapshot(snap)

	for _, want := range []string{
		"# Environment Snapshot",
		"## System",
		"## Runtime",
		"2 variables (1 redacted)",
		"## Packages (apt)",
		"| git | 2.43.0 |",
	} {
		if !strings.Contains(output, want) {
			t.Errorf("RenderSnapshot() missing %q in output:\n%s", want, output)
		}
	}
}

func TestMarkdownRenderer_RenderDiff(t *testing.T) {
	diffResult := &diff.Diff{
		GeneratedAt: "2024-01-01T00:00:00Z",
		Nodes:       []string{"prod-1", "prod-2", "staging"},
		Errors: map[string]string{
			"prod-2": "timeout",
		},
		Summary: diff.Summary{
			TotalNodes: 3,
			Different:  4,
			Equal:      2,
			Redacted:   1,
		},
		Diffs: map[string]map[string]*diff.FieldDiff{
			"runtime": {
				"go": {
					Status:   diff.StatusDifferent,
					Majority: "1.22.0",
					Outliers: []string{"staging"},
					NodeValues: map[string]any{
						"prod-1":  "1.22.0",
						"prod-2":  "1.22.0",
						"staging": "1.21.0",
					},
				},
				"git": {
					Status: diff.StatusEqual,
					NodeValues: map[string]any{
						"prod-1":  "2.44.0",
						"prod-2":  "2.44.0",
						"staging": "2.44.0",
					},
				},
			},
			"package": {
				"curl": {
					Status:   diff.StatusDifferent,
					Outliers: []string{"staging"},
					NodeValues: map[string]any{
						"prod-1":  "8.5.0",
						"prod-2":  "8.5.0",
						"staging": nil,
					},
				},
			},
			"env": {
				"API_KEY": {
					Status: diff.StatusRedacted,
					NodeValues: map[string]any{
						"prod-1":  "[REDACTED]",
						"prod-2":  "[REDACTED]",
						"staging": "[REDACTED]",
					},
				},
			},
			"system": {
				"os": {
					Status:   diff.StatusDifferent,
					Outliers: []string{"staging"},
					NodeValues: map[string]any{
						"prod-1":  "linux",
						"prod-2":  "linux",
						"staging": "darwin",
					},
				},
			},
		},
		Snapshots: map[string]*snapshot.Snapshot{},
	}

	renderer := NewMarkdown()
	output := renderer.RenderDiff(diffResult)

	for _, want := range []string{
		"# Environment Diff",
		"## Summary",
		"| prod-1 | ✓ ok | — |",
		"| prod-2 | ❌ error | timeout |",
		"| staging | ⚠ differs |",
		"## Runtime",
		"**1.21.0**",
		"## Packages",
		"**—**",
		"## Environment",
		"🔒",
		"## System",
		"**darwin**",
	} {
		if !strings.Contains(output, want) {
			t.Errorf("RenderDiff() missing %q in output:\n%s", want, output)
		}
	}

	// Verify two-node diff branch in getNodeIssues and renderComparisonTable.
	twoNode := &diff.Diff{
		GeneratedAt: "2024-01-01T00:00:00Z",
		Nodes:       []string{"local", "ci"},
		Summary:     diff.Summary{TotalNodes: 2, Different: 1},
		Diffs: map[string]map[string]*diff.FieldDiff{
			"runtime": {
				"go": {
					Status:     diff.StatusDifferent,
					NodeValues: map[string]any{"local": "1.22.0", "ci": "1.21.0"},
				},
			},
		},
	}
	twoOut := renderer.RenderDiff(twoNode)
	if !strings.Contains(twoOut, "| local | ⚠ differs | go |") {
		t.Errorf("expected two-node summary diff row, got:\n%s", twoOut)
	}
	if got := renderer.renderComparisonTable(twoNode, "empty"); got != "" {
		t.Errorf("renderComparisonTable(empty) = %q, want empty string", got)
	}
}

func TestFormatValue(t *testing.T) {
	tests := []struct {
		input    any
		expected string
	}{
		{nil, "(missing)"},
		{"hello", "hello"},
		{123, "123"},
		{"", ""},
	}

	for _, test := range tests {
		result := formatValue(test.input)
		if result != test.expected {
			t.Errorf("formatValue(%v) = %q, want %q", test.input, result, test.expected)
		}
	}
}

func TestFormatMarkdownValue(t *testing.T) {
	tests := []struct {
		input    any
		expected string
	}{
		{nil, "—"},
		{"hello", "hello"},
		{"[REDACTED]", "🔒"},
	}

	for _, test := range tests {
		result := formatMarkdownValue(test.input)
		if result != test.expected {
			t.Errorf("formatMarkdownValue(%v) = %q, want %q", test.input, result, test.expected)
		}
	}
}

func TestCLIRenderer_LongKeyDoesNotWrap(t *testing.T) {
	d := &diff.Diff{
		Nodes:   []string{"ci", "broken"},
		Summary: diff.Summary{TotalNodes: 2, Different: 1},
		Diffs: map[string]map[string]*diff.FieldDiff{
			"env": {
				"WEBHOOK_SIGNING_SECRET": {
					Status:     diff.StatusDifferent,
					NodeValues: map[string]any{"ci": "[REDACTED]", "broken": nil},
				},
			},
		},
	}

	out := ansi.Strip(NewCLI().RenderDiff(d))
	if !strings.Contains(out, "WEBHOOK_SIGNING_SECRET [REDACTED]") {
		t.Fatalf("expected long env var key on a single line without wrapping, got:\n%s", out)
	}
}
