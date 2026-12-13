package main

import (
	"fmt"
	"io"
	"os"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/GBerghoff/envdiff/internal/diff"
	"github.com/GBerghoff/envdiff/internal/render"
	"github.com/GBerghoff/envdiff/internal/snapshot"
	"github.com/spf13/cobra"
)

var (
	renderMarkdown bool
	renderOutput   string
)

var renderCmd = &cobra.Command{
	Use:   "render <file.json>",
	Short: "Render a snapshot or diff as CLI or Markdown output",
	Long: `Render a JSON snapshot or diff for human consumption.

Examples:
  envdiff render snapshot.json           # CLI output (default)
  envdiff render diff.json --md          # Markdown output
  envdiff render diff.json --md -o report.md
  envdiff compare a.json b.json | envdiff render -   # Read from stdin`,
	Args: cobra.ExactArgs(1),
	RunE: runRender,
}

func init() {
	renderCmd.Flags().BoolVar(&renderMarkdown, "md", false, "Output as Markdown")
	renderCmd.Flags().StringVarP(&renderOutput, "output", "o", "", "Output file (default: stdout)")
}

func runRender(cmd *cobra.Command, args []string) error {
	var data []byte
	var err error
	if args[0] == "-" {
		data, err = io.ReadAll(cmd.InOrStdin())
	} else {
		data, err = os.ReadFile(args[0])
	}
	if err != nil {
		return fmt.Errorf("failed to read file: %w", err)
	}

	var output string

	// Try to detect if it's a diff or snapshot
	if isDiff(data) {
		d, err := diff.FromJSON(data)
		if err != nil {
			return fmt.Errorf("failed to parse diff: %w", err)
		}
		if renderMarkdown {
			renderer := render.NewMarkdown()
			output = renderer.RenderDiff(d)
		} else {
			renderer := render.NewCLI()
			output = renderer.RenderDiff(d)
		}
	} else {
		snap, err := snapshot.FromJSON(data)
		if err != nil {
			return fmt.Errorf("failed to parse snapshot: %w", err)
		}
		if renderMarkdown {
			renderer := render.NewMarkdown()
			output = renderer.RenderSnapshot(snap)
		} else {
			renderer := render.NewCLI()
			output = renderer.RenderSnapshot(snap)
		}
	}

	if renderOutput != "" {
		if !renderMarkdown {
			output = ansi.Strip(output)
		}
		if err := os.WriteFile(renderOutput, []byte(output), 0600); err != nil {
			return fmt.Errorf("failed to write output: %w", err)
		}
		fmt.Fprintf(os.Stderr, "Output saved to %s\n", renderOutput)
	} else if !renderMarkdown {
		// Downsample colors for stdout's profile (plain text when piped or NO_COLOR).
		_, _ = lipgloss.Print(output)
	} else {
		fmt.Print(output)
	}

	return nil
}

// isDiff checks if the JSON is a diff (has "diffs" key) or snapshot
func isDiff(data []byte) bool {
	// Simple heuristic: diffs have "diffs" and "nodes" keys
	d, err := diff.FromJSON(data)
	if err != nil {
		return false
	}
	return len(d.Nodes) > 0
}
