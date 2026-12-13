package main

import (
	"fmt"
	"os"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/GBerghoff/envdiff/internal/collector"
	"github.com/GBerghoff/envdiff/internal/config"
	"github.com/GBerghoff/envdiff/internal/render"
	"github.com/GBerghoff/envdiff/internal/snapshot"
	"github.com/spf13/cobra"
)

var (
	snapshotNoRedact bool
	snapshotOutput   string
	snapshotFormat   string
	snapshotFile     string
)

var snapshotCmd = &cobra.Command{
	Use:   "snapshot",
	Short: "Capture an environment snapshot",
	Long: `Capture a snapshot of the current environment.

The snapshot includes:
  • System info (OS, arch, kernel, memory, CPU)
  • Runtime versions (go, node, python, docker, etc.)
  • Environment variables (secrets auto-redacted)
  • Network info (/etc/hosts, listening ports)

Examples:
  envdiff snapshot                    # Output JSON to stdout
  envdiff snapshot -o local.json      # Save to file
  envdiff snapshot --no-redact        # Include secret values
  envdiff snapshot --format cli       # Pretty terminal output`,
	RunE: runSnapshot,
}

func init() {
	snapshotCmd.Flags().BoolVar(&snapshotNoRedact, "no-redact", false, "Include actual secret values (use with caution)")
	snapshotCmd.Flags().StringVarP(&snapshotOutput, "output", "o", "", "Output file (default: stdout)")
	snapshotCmd.Flags().StringVar(&snapshotFormat, "format", "json", "Output format: json, cli, md")
	snapshotCmd.Flags().StringVarP(&snapshotFile, "file", "f", "envdiff.yaml", "Path to optional config file for custom runtimes")
}

func runSnapshot(cmd *cobra.Command, args []string) error {
	// Create snapshot
	snap := snapshot.New()

	// Optionally load config for custom runtimes and packages
	var runtimesToProbe []collector.RuntimeDefinition
	var packageNames []string

	// 1. Add all registered runtimes
	for _, def := range collector.Registry {
		runtimesToProbe = append(runtimesToProbe, def)
	}

	// 2. Add config from file if it exists
	if cfg, err := config.Load(snapshotFile); err == nil {
		packageNames = cfg.Packages
		for _, custom := range cfg.CustomRuntimes {
			def, err := collector.NewRuntimeDefinition(custom.Name, custom.Command, custom.VersionRE, custom.Args)
			if err == nil {
				runtimesToProbe = append(runtimesToProbe, def)
			}
		}
	}

	// Run collectors
	redact := !snapshotNoRedact
	if err := collector.CollectAll(snap, redact, runtimesToProbe, packageNames); err != nil {
		return fmt.Errorf("failed to collect environment: %w", err)
	}

	// Compute snapshot ID
	if err := snap.ComputeID(); err != nil {
		return fmt.Errorf("failed to compute snapshot ID: %w", err)
	}

	// Format output
	var output []byte
	var err error

	switch snapshotFormat {
	case "json":
		output, err = snap.ToJSON()
	case "cli":
		renderer := render.NewCLI()
		output = []byte(renderer.RenderSnapshot(snap))
	case "md", "markdown":
		renderer := render.NewMarkdown()
		output = []byte(renderer.RenderSnapshot(snap))
	default:
		return fmt.Errorf("unknown format: %s (use json, cli, or md)", snapshotFormat)
	}

	if err != nil {
		return fmt.Errorf("failed to format output: %w", err)
	}

	// Write output
	if snapshotOutput != "" {
		if snapshotFormat == "cli" {
			output = []byte(ansi.Strip(string(output)))
		}
		if err := os.WriteFile(snapshotOutput, output, 0600); err != nil {
			return fmt.Errorf("failed to write output: %w", err)
		}
		fmt.Fprintf(os.Stderr, "Snapshot saved to %s\n", snapshotOutput)
	} else if snapshotFormat == "cli" {
		// Downsample colors for stdout's profile (plain text when piped or NO_COLOR).
		_, _ = lipgloss.Print(string(output))
	} else {
		fmt.Print(string(output))
	}

	return nil
}
