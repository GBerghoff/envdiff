package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/GBerghoff/envdiff/internal/check"
	"github.com/GBerghoff/envdiff/internal/collector"
	"github.com/GBerghoff/envdiff/internal/config"
	"github.com/GBerghoff/envdiff/internal/diff"
	"github.com/GBerghoff/envdiff/internal/render"
	"github.com/GBerghoff/envdiff/internal/snapshot"
	"github.com/spf13/cobra"
)

const dockerTargetPrefix = "docker://"

var (
	compareOutput    string
	compareFormat    string
	compareJSON      bool
	compareCompact   bool
	compareDiffsOnly bool
	compareNoRedact  bool
	compareFile      string
	dockerRunner     collector.DockerCommandRunner
)

var compareCmd = &cobra.Command{
	Use:   "compare <target1> <target2> [target3...]",
	Short: "Compare two or more environments or snapshots",
	Long: `Compare environment snapshots or live targets and produce a diff.

Each target can be:
  • A snapshot JSON file (e.g., ci.json)
  • local — snapshot the current machine on the fly
  • docker://<container> — snapshot a running Docker container on the fly

When writing to an interactive terminal, output defaults to pretty CLI format.
When piped or writing to a file (-o), output defaults to JSON. Use --format to override.

Examples:
  envdiff compare local ci.json                       # Compare live machine vs snapshot
  envdiff compare local docker://my-app               # Compare live machine vs Docker container
  envdiff compare local.json ci.json                  # Compare two snapshot files
  envdiff compare local.json ci.json --format md      # Output Markdown
  envdiff compare local.json ci.json -o diff.json     # Save JSON diff to file`,
	Args: cobra.MinimumNArgs(2),
	RunE: runCompare,
}

func init() {
	compareCmd.Flags().StringVarP(&compareOutput, "output", "o", "", "Output file (default: stdout)")
	compareCmd.Flags().StringVar(&compareFormat, "format", "", "Output format: cli, md, json (default: cli in TTY, json when piped or using -o)")
	compareCmd.Flags().BoolVar(&compareJSON, "json", false, "Output as JSON (shorthand for --format json)")
	compareCmd.Flags().BoolVarP(&compareCompact, "compact", "c", false, "Output single-line compact JSON")
	compareCmd.Flags().BoolVar(&compareDiffsOnly, "diffs-only", false, "Omit raw snapshots and unchanged fields from JSON output")
	compareCmd.Flags().BoolVar(&compareNoRedact, "no-redact", false, "Include actual secret values when snapshotting live targets (use with caution)")
	compareCmd.Flags().StringVarP(&compareFile, "file", "f", "envdiff.yaml", "Path to optional config file for custom runtimes and environment ignore patterns")
}

func runCompare(cmd *cobra.Command, args []string) error {
	format, err := resolveCompareOptions(compareFormat, compareOutput, isTerminal(os.Stdout), compareJSON, compareCompact, compareDiffsOnly)
	if err != nil {
		return err
	}

	snapshots := make(map[string]*snapshot.Snapshot, len(args))
	order := make([]string, 0, len(args))
	redact := !compareNoRedact

	for _, target := range args {
		name, snap, err := loadSnapshotTarget(target, redact, compareFile)
		if err != nil {
			return err
		}
		uniqueName := uniqueTargetName(name, snapshots)
		snapshots[uniqueName] = snap
		order = append(order, uniqueName)
	}

	var ignoredEnv []string
	if cfg, err := config.Load(compareFile); err == nil {
		ignoredEnv = cfg.Env.Ignore
	}
	d := diff.CompareOrderedWithEnvFilter(order, snapshots, func(name string) bool {
		return check.ShouldIgnore(name, ignoredEnv)
	})

	var output []byte
	switch format {
	case "json":
		targetDiff := d
		if compareDiffsOnly {
			targetDiff = d.DiffsOnly()
		}
		if compareCompact {
			output, err = targetDiff.ToCompactJSON()
			if err == nil {
				output = append(output, '\n')
			}
		} else {
			output, err = targetDiff.ToJSON()
		}
		if err != nil {
			return fmt.Errorf("failed to format diff: %w", err)
		}
	case "cli":
		renderer := render.NewCLI()
		output = []byte(renderer.RenderDiff(d))
	case "md":
		renderer := render.NewMarkdown()
		output = []byte(renderer.RenderDiff(d))
	}

	if compareOutput != "" {
		if format == "cli" {
			output = []byte(ansi.Strip(string(output)))
		}
		if err := os.WriteFile(compareOutput, output, 0600); err != nil {
			return fmt.Errorf("failed to write output: %w", err)
		}
		fmt.Fprintf(os.Stderr, "Diff saved to %s\n", compareOutput)
	} else if format == "cli" {
		// Downsample colors for stdout's profile (plain text when piped or NO_COLOR).
		_, _ = lipgloss.Print(string(output))
	} else {
		fmt.Print(string(output))
	}

	return nil
}

func loadSnapshotTarget(target string, redact bool, configPath string) (string, *snapshot.Snapshot, error) {
	if target == "local" {
		snap, err := collectLocalSnapshot(redact, configPath)
		if err != nil {
			return "", nil, fmt.Errorf("failed to snapshot local environment: %w", err)
		}
		return "local", snap, nil
	}

	if strings.HasPrefix(target, dockerTargetPrefix) {
		container := strings.TrimSpace(strings.TrimPrefix(target, dockerTargetPrefix))
		if container == "" {
			return "", nil, fmt.Errorf("invalid docker target %q: container name or ID required", target)
		}

		runtimesToProbe, _ := loadRuntimesAndPackages(configPath)
		snap := snapshot.New()
		dc := &collector.DockerCollector{
			Container:   container,
			Redact:      redact,
			Definitions: runtimesToProbe,
			Runner:      dockerRunner,
		}
		if err := dc.Collect(snap); err != nil {
			return "", nil, err
		}
		if err := snap.ComputeID(); err != nil {
			return "", nil, fmt.Errorf("failed to compute snapshot ID: %w", err)
		}
		return "docker:" + container, snap, nil
	}

	data, err := os.ReadFile(target)
	if err != nil {
		return "", nil, fmt.Errorf("failed to read %s: %w", target, err)
	}

	snap, err := snapshot.FromJSON(data)
	if err != nil {
		return "", nil, fmt.Errorf("failed to parse %s: %w", target, err)
	}

	name := strings.TrimSuffix(filepath.Base(target), filepath.Ext(target))
	return name, snap, nil
}

func uniqueTargetName(base string, existing map[string]*snapshot.Snapshot) string {
	if _, exists := existing[base]; !exists {
		return base
	}
	for i := 2; ; i++ {
		candidate := fmt.Sprintf("%s#%d", base, i)
		if _, exists := existing[candidate]; !exists {
			return candidate
		}
	}
}

func resolveCompareOptions(formatFlag, outputFile string, isTTY, forceJSON, compact, diffsOnly bool) (string, error) {
	if forceJSON || compact || diffsOnly {
		if f := strings.ToLower(strings.TrimSpace(formatFlag)); f != "" && f != "json" {
			return "", fmt.Errorf("--json, --compact, and --diffs-only cannot be combined with --format %s", formatFlag)
		}
		return "json", nil
	}
	return resolveCompareFormat(formatFlag, outputFile, isTTY)
}

func resolveCompareFormat(formatFlag, outputFile string, isTTY bool) (string, error) {
	f := strings.ToLower(strings.TrimSpace(formatFlag))
	if f == "" {
		if outputFile != "" {
			return "json", nil
		}
		if isTTY {
			return "cli", nil
		}
		return "json", nil
	}

	switch f {
	case "json", "cli":
		return f, nil
	case "md", "markdown":
		return "md", nil
	default:
		return "", fmt.Errorf("unknown format: %s (use json, cli, or md)", formatFlag)
	}
}

func isTerminal(f *os.File) bool {
	fi, err := f.Stat()
	if err != nil {
		return false
	}
	return (fi.Mode() & os.ModeCharDevice) != 0
}
