package render

import (
	"fmt"
	"sort"
	"strings"

	"github.com/GBerghoff/envdiff/internal/diff"
	"github.com/GBerghoff/envdiff/internal/secrets"
	"github.com/GBerghoff/envdiff/internal/snapshot"
	"github.com/GBerghoff/envdiff/internal/ui"
)

// CLIRenderer renders snapshots and diffs for terminal display.
type CLIRenderer struct{}

var styles = ui.DefaultStyles()

// NewCLI creates a new CLI renderer.
func NewCLI() *CLIRenderer {
	return &CLIRenderer{}
}

// RenderSnapshot renders a snapshot for terminal display.
func (r *CLIRenderer) RenderSnapshot(s *snapshot.Snapshot) string {
	var b strings.Builder

	b.WriteString(styles.Title.Render("envdiff") + " — snapshot of " + s.Hostname + "\n")

	// System info
	b.WriteString(styles.Header.Render("SYSTEM") + "\n")
	fmt.Fprintf(&b, "  %s %s\n", styles.Key.Render("os"), styles.Value.Render(s.System.OSVersion))
	fmt.Fprintf(&b, "  %s %s\n", styles.Key.Render("arch"), styles.Value.Render(s.System.Arch))
	fmt.Fprintf(&b, "  %s %s\n", styles.Key.Render("kernel"), styles.Value.Render(s.System.Kernel))
	fmt.Fprintf(&b, "  %s %d cores\n", styles.Key.Render("cpu"), s.System.CPUCores)
	fmt.Fprintf(&b, "  %s %dGB\n", styles.Key.Render("memory"), s.System.MemoryGB)

	// Runtime info
	b.WriteString(styles.Header.Render("RUNTIME") + "\n")
	runtimes := sortedKeys(s.Runtime)
	for _, name := range runtimes {
		info := s.Runtime[name]
		if info != nil {
			fmt.Fprintf(&b, "  %s %s %s\n",
				styles.Pass.Render("✓"),
				styles.Key.Render(name),
				styles.Value.Render(info.Version))
		}
	}

	// Environment summary
	b.WriteString(styles.Header.Render("ENVIRONMENT") + "\n")
	redactedCount := 0
	for _, v := range s.Env {
		if v == secrets.RedactedValue {
			redactedCount++
		}
	}
	fmt.Fprintf(&b, "  %d variables (%d redacted)\n", len(s.Env), redactedCount)

	// Packages info
	if s.Packages != nil && len(s.Packages.Items) > 0 {
		b.WriteString(styles.Header.Render("PACKAGES") + " (" + s.Packages.Manager + ")\n")
		pkgNames := make([]string, 0, len(s.Packages.Items))
		for name := range s.Packages.Items {
			pkgNames = append(pkgNames, name)
		}
		sort.Strings(pkgNames)

		for _, name := range pkgNames {
			version := s.Packages.Items[name]
			fmt.Fprintf(&b, "  %s %s %s\n",
				styles.Pass.Render("✓"),
				styles.Key.Render(name),
				styles.Value.Render(version))
		}
	}

	return b.String()
}

// RenderDiff renders a diff for terminal display.
func (r *CLIRenderer) RenderDiff(d *diff.Diff) string {
	var b strings.Builder

	nodeList := strings.Join(d.Nodes, " ↔ ")
	b.WriteString(styles.Title.Render("envdiff") + " — comparing " + nodeList + "\n")

	if len(d.Errors) > 0 {
		for node, err := range d.Errors {
			fmt.Fprintf(&b, "  %s %s: %s\n", styles.Fail.Render("⚠"), node, err)
		}
		b.WriteString("\n")
	}

	if len(d.Diffs["runtime"]) > 0 {
		b.WriteString(styles.Header.Render("RUNTIME") + "\n")
		runtimes := sortedMapKeys(d.Diffs["runtime"])
		for _, name := range runtimes {
			fieldDiff := d.Diffs["runtime"][name]
			b.WriteString(r.renderFieldDiff(name, fieldDiff, d.Nodes))
		}
	}

	if len(d.Diffs["package"]) > 0 {
		b.WriteString(styles.Header.Render("PACKAGES") + "\n")
		pkgs := sortedMapKeys(d.Diffs["package"])
		for _, name := range pkgs {
			fieldDiff := d.Diffs["package"][name]
			b.WriteString(r.renderFieldDiff(name, fieldDiff, d.Nodes))
		}
	}

	if len(d.Diffs["env"]) > 0 {
		b.WriteString(styles.Header.Render("ENVIRONMENT") + "\n")
		envKeys := sortedMapKeys(d.Diffs["env"])
		equalCount := 0
		for _, name := range envKeys {
			fieldDiff := d.Diffs["env"][name]
			if fieldDiff.Status != diff.StatusEqual {
				b.WriteString(r.renderFieldDiff(name, fieldDiff, d.Nodes))
			} else {
				equalCount++
			}
		}
		if equalCount > 0 {
			fmt.Fprintf(&b, "  %s %d variables match\n", styles.Pass.Render("✓"), equalCount)
		}
	}

	if len(d.Diffs["system"]) > 0 {
		b.WriteString(styles.Header.Render("SYSTEM") + "\n")
		systemKeys := sortedMapKeys(d.Diffs["system"])
		equalCount := 0
		for _, name := range systemKeys {
			fieldDiff := d.Diffs["system"][name]
			if fieldDiff.Status != diff.StatusEqual {
				b.WriteString(r.renderFieldDiff(name, fieldDiff, d.Nodes))
			} else {
				equalCount++
			}
		}
		if equalCount > 0 {
			fmt.Fprintf(&b, "  %s %d fields match\n", styles.Pass.Render("✓"), equalCount)
		}
	}

	b.WriteString("\n")
	b.WriteString(ui.RenderDivider(ui.DefaultDividerWidth) + "\n")
	fmt.Fprintf(&b, "%d different · %d equal · %d redacted\n",
		d.Summary.Different, d.Summary.Equal, d.Summary.Redacted)

	if d.Summary.Redacted > 0 {
		b.WriteString(styles.Dim.Render("\nNote: Redacted values not compared. Use --no-redact to include.") + "\n")
	}

	return b.String()
}

func (r *CLIRenderer) renderFieldDiff(name string, fieldDiff *diff.FieldDiff, nodes []string) string {
	switch fieldDiff.Status {
	case diff.StatusEqual:
		val := formatValue(fieldDiff.NodeValues[nodes[0]])
		return fmt.Sprintf("  %s %s %s\n",
			styles.Pass.Render("✓"),
			styles.Key.Render(name),
			styles.Value.Render(val))

	case diff.StatusRedacted:
		return fmt.Sprintf("  %s %s %s\n",
			styles.Dim.Render("⊘"),
			styles.Key.Render(name),
			styles.Dim.Render(secrets.RedactedValue))

	case diff.StatusDifferent:
		if len(nodes) == 2 {
			val1 := formatValue(fieldDiff.NodeValues[nodes[0]])
			val2 := formatValue(fieldDiff.NodeValues[nodes[1]])
			return fmt.Sprintf("  %s %s %s → %s\n",
				styles.Fail.Render("✗"),
				styles.Key.Render(name),
				styles.Value.Render(val1),
				styles.Value.Render(val2))
		}

		var line strings.Builder
		fmt.Fprintf(&line, "  %s %s ",
			styles.Fail.Render("✗"),
			styles.Key.Render(name))

		if fieldDiff.Majority != nil {
			fmt.Fprintf(&line, "%s ", styles.Value.Render(formatValue(fieldDiff.Majority)))
			if len(fieldDiff.Outliers) > 0 {
				outlierValues := make([]string, 0, len(fieldDiff.Outliers))
				for _, node := range fieldDiff.Outliers {
					outlierValues = append(outlierValues,
						fmt.Sprintf("%s=%s", node, formatValue(fieldDiff.NodeValues[node])))
				}
				line.WriteString(styles.Dim.Render("(outliers: " + strings.Join(outlierValues, ", ") + ")"))
			}
		} else {
			values := make([]string, 0, len(nodes))
			for _, node := range nodes {
				values = append(values, fmt.Sprintf("%s=%s", node, formatValue(fieldDiff.NodeValues[node])))
			}
			line.WriteString(styles.Dim.Render(strings.Join(values, ", ")))
		}
		line.WriteString("\n")
		return line.String()
	}
	return ""
}

func formatValue(v any) string {
	if v == nil {
		return "(missing)"
	}
	return fmt.Sprintf("%v", v)
}

func sortedKeys[V any](m map[string]*V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func sortedMapKeys(m map[string]*diff.FieldDiff) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
