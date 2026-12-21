package main

import (
	"fmt"
	"os"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/GBerghoff/envdiff/internal/check"
	"github.com/GBerghoff/envdiff/internal/collector"
	"github.com/GBerghoff/envdiff/internal/config"
	"github.com/GBerghoff/envdiff/internal/snapshot"
	"github.com/spf13/cobra"
)

var (
	checkFile    string
	checkFormat  string
	checkJSON    bool
	checkCompact bool
	checkQuiet   bool
)

var checkCmd = &cobra.Command{
	Use:   "check",
	Short: "Validate local environment against requirements",
	Long: `Check that your local environment meets the requirements defined in envdiff.yaml.

Examples:
  envdiff check                    # Use ./envdiff.yaml
  envdiff check --file staging.yaml
  envdiff check --json             # Output as JSON
  envdiff check --quiet            # Exit code only (for git hooks)`,
	RunE: runCheck,
}

func init() {
	checkCmd.Flags().StringVarP(&checkFile, "file", "f", "envdiff.yaml", "Path to requirements file")
	checkCmd.Flags().StringVar(&checkFormat, "format", "", "Output format: cli, json (default: cli)")
	checkCmd.Flags().BoolVar(&checkJSON, "json", false, "Output as JSON")
	checkCmd.Flags().BoolVarP(&checkCompact, "compact", "c", false, "Output single-line compact JSON")
	checkCmd.Flags().BoolVarP(&checkQuiet, "quiet", "q", false, "Suppress output, exit code only")
}

func runCheck(cmd *cobra.Command, args []string) error {
	useJSON, err := resolveCheckJSON(checkFormat, checkJSON, checkCompact)
	if err != nil {
		return err
	}

	// Load configuration
	cfg, err := config.Load(checkFile)
	if err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("no %s found. Run 'envdiff init' to create one", checkFile)
		}
		return fmt.Errorf("failed to load config: %w", err)
	}

	// Take a snapshot (no redaction needed for check)
	snap := snapshot.New()

	// Filter collectors to only probe what's in the config
	requiredRuntimes := cfg.GetRequiredRuntimes()
	var runtimesToProbe []collector.RuntimeDefinition

	// 1. Add requested runtimes from registry
	for name := range requiredRuntimes {
		if def, ok := collector.Registry[name]; ok {
			runtimesToProbe = append(runtimesToProbe, def)
		}
	}

	// 2. Add custom runtimes from config
	for _, custom := range cfg.CustomRuntimes {
		def, err := collector.NewRuntimeDefinition(custom.Name, custom.Command, custom.VersionRE, custom.Args)
		if err != nil {
			return fmt.Errorf("invalid custom runtime %s: %w", custom.Name, err)
		}
		runtimesToProbe = append(runtimesToProbe, def)
	}

	if err := collector.CollectAll(snap, false, runtimesToProbe, cfg.Packages); err != nil {
		return fmt.Errorf("failed to collect environment: %w", err)
	}

	// Run checks
	report := check.Check(snap, cfg)

	// Output
	if checkQuiet {
		// Silent mode - just return exit code
		if report.Failed > 0 {
			exitFunc(1)
		}
		return nil
	}

	if useJSON {
		var output []byte
		if checkCompact {
			output, err = report.RenderCompactJSON()
		} else {
			output, err = report.RenderJSON()
		}
		if err != nil {
			return fmt.Errorf("failed to render JSON: %w", err)
		}
		fmt.Println(string(output))
	} else {
		_, _ = lipgloss.Print(report.RenderCLI())
	}

	if report.Failed > 0 {
		exitFunc(1)
	}

	return nil
}

func resolveCheckJSON(formatFlag string, forceJSON, compact bool) (bool, error) {
	f := strings.ToLower(strings.TrimSpace(formatFlag))
	if forceJSON || compact {
		if f != "" && f != "json" {
			return false, fmt.Errorf("--json and --compact cannot be combined with --format %s", formatFlag)
		}
		return true, nil
	}
	switch f {
	case "":
		return false, nil
	case "cli":
		return false, nil
	case "json":
		return true, nil
	default:
		return false, fmt.Errorf("unknown format: %s (use cli or json)", formatFlag)
	}
}
