package check

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/GBerghoff/envdiff/internal/ui"
)

var styles = ui.DefaultStyles()

// RenderCLI formats the check report for terminal display.
func (r *Report) RenderCLI() string {
	var b strings.Builder

	b.WriteString(styles.Title.Render("envdiff") + " — checking requirements\n")

	runtimeResults := []Result{}
	envResults := []Result{}
	pkgResults := []Result{}

	for _, result := range r.Results {
		switch result.Category {
		case "runtime":
			runtimeResults = append(runtimeResults, result)
		case "env":
			envResults = append(envResults, result)
		case "package":
			pkgResults = append(pkgResults, result)
		}
	}

	if len(runtimeResults) > 0 {
		b.WriteString(styles.Header.Render("RUNTIME") + "\n")
		for _, result := range runtimeResults {
			b.WriteString(renderResult(result))
		}
	}

	if len(pkgResults) > 0 {
		b.WriteString(styles.Header.Render("PACKAGES") + "\n")
		for _, result := range pkgResults {
			b.WriteString(renderResult(result))
		}
	}

	if len(envResults) > 0 {
		b.WriteString(styles.Header.Render("ENVIRONMENT") + "\n")
		for _, result := range envResults {
			b.WriteString(renderResult(result))
		}
	}

	b.WriteString("\n")
	b.WriteString(ui.RenderDivider(ui.DefaultDividerWidth) + "\n")
	fmt.Fprintf(&b, "%d passed · %d failed", r.Passed, r.Failed)
	if r.Warned > 0 {
		fmt.Fprintf(&b, " · %d warnings", r.Warned)
	}
	b.WriteString("\n")

	hints := collectFixHints(r)
	if len(hints) > 0 {
		b.WriteString("\n")
		b.WriteString(styles.Dim.Render("To fix:") + "\n")
		for _, hint := range hints {
			fmt.Fprintf(&b, "  • %s\n", hint)
		}
	}

	return b.String()
}

func renderResult(r Result) string {
	var icon string
	switch r.Status {
	case StatusPass:
		icon = styles.Pass.Render("✓")
	case StatusFail:
		icon = styles.Fail.Render("✗")
	case StatusWarn:
		icon = styles.Warn.Render("⚠")
	}

	line := fmt.Sprintf("  %s %s %s",
		icon,
		styles.FormatKey(r.Name),
		styles.Value.Render(r.Actual))

	if r.Status == StatusPass || r.Status == StatusFail {
		line += styles.Dim.Render(fmt.Sprintf(" (requires %s)", r.Expected))
	}

	return line + "\n"
}

func collectFixHints(r *Report) []string {
	var hints []string
	for _, result := range r.Results {
		if result.Status == StatusFail && result.FixHint != "" {
			hints = append(hints, fmt.Sprintf("%s: %s", result.Name, result.FixHint))
		}
	}
	return hints
}

// RenderJSON serializes the check report as indented JSON.
func (r *Report) RenderJSON() ([]byte, error) {
	return json.MarshalIndent(r, "", "  ")
}

// RenderCompactJSON serializes the check report as single-line JSON.
func (r *Report) RenderCompactJSON() ([]byte, error) {
	return json.Marshal(r)
}
