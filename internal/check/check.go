// Package check validates snapshots against declared requirements.
// Uses semver constraints for runtime versions and supports glob patterns for env filtering.
package check

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/GBerghoff/envdiff/internal/config"
	"github.com/GBerghoff/envdiff/internal/secrets"
	"github.com/GBerghoff/envdiff/internal/snapshot"
	"github.com/Masterminds/semver/v3"
)

// Result represents a single check result.
type Result struct {
	Category string      `json:"category"` // "runtime", "env", or "package"
	Name     string      `json:"name"`
	Status   CheckStatus `json:"status"`
	Message  string      `json:"message"`
	Expected string      `json:"expected,omitempty"`
	Actual   string      `json:"actual,omitempty"`
	FixHint  string      `json:"fix_hint,omitempty"`
}

// Report contains all check results and summary counts.
type Report struct {
	Results []Result `json:"results"`
	Passed  int      `json:"passed"`
	Failed  int      `json:"failed"`
	Warned  int      `json:"warned"`
}

// Check validates a snapshot against a configuration.
func Check(snap *snapshot.Snapshot, cfg *config.Config) *Report {
	report := &Report{
		Results: []Result{},
	}

	// Check runtime versions in sorted order for deterministic output
	runtimeNames := make([]string, 0, len(cfg.Runtime))
	for name := range cfg.Runtime {
		runtimeNames = append(runtimeNames, name)
	}
	sort.Strings(runtimeNames)
	for _, name := range runtimeNames {
		result := checkRuntime(snap, name, cfg.Runtime[name], cfg.Fix[name])
		report.Results = append(report.Results, result)
		updateCounts(report, result.Status)
	}

	// Check custom runtimes that might not have a version constraint but should exist
	for _, custom := range cfg.CustomRuntimes {
		// Only check if not already checked in Runtime map
		if _, checked := cfg.Runtime[custom.Name]; !checked {
			result := checkRuntime(snap, custom.Name, "*", cfg.Fix[custom.Name])
			report.Results = append(report.Results, result)
			updateCounts(report, result.Status)
		}
	}

	// Check required environment variables
	for _, name := range cfg.Env.Required {
		result := checkEnvRequired(snap, name, cfg.Fix[name])
		report.Results = append(report.Results, result)
		updateCounts(report, result.Status)
	}

	// Check expected environment variable values in sorted order
	expectedNames := make([]string, 0, len(cfg.Env.Expected))
	for name := range cfg.Env.Expected {
		expectedNames = append(expectedNames, name)
	}
	sort.Strings(expectedNames)
	for _, name := range expectedNames {
		result := checkEnvExpected(snap, name, cfg.Env.Expected[name], cfg.Fix[name])
		report.Results = append(report.Results, result)
		updateCounts(report, result.Status)
	}

	// Check required system packages
	for _, name := range cfg.Packages {
		result := checkPackage(snap, name, cfg.Fix[name])
		report.Results = append(report.Results, result)
		updateCounts(report, result.Status)
	}

	return report
}

func checkPackage(snap *snapshot.Snapshot, name string, fix config.FixConfig) Result {
	result := Result{
		Category: "package",
		Name:     name,
		Expected: "(installed)",
	}

	if snap.Packages == nil || snap.Packages.Items == nil {
		result.Status = StatusFail
		result.Message = "no package manager detected or no packages collected"
		result.Actual = "(missing)"
		return result
	}

	version, exists := snap.Packages.Items[name]
	if !exists {
		result.Status = StatusFail
		result.Message = "not installed"
		result.Actual = "(missing)"
		if fix.Missing != "" {
			result.FixHint = fix.Missing
		}
	} else {
		result.Status = StatusPass
		result.Message = fmt.Sprintf("installed via %s", snap.Packages.Manager)
		result.Actual = version
	}

	return result
}

func checkRuntime(snap *snapshot.Snapshot, name, constraint string, fix config.FixConfig) Result {
	result := Result{
		Category: "runtime",
		Name:     name,
		Expected: constraint,
	}

	info, exists := snap.Runtime[name]
	if !exists || info == nil {
		result.Status = StatusFail
		result.Message = "not installed"
		result.Actual = "(missing)"
		if fix.Missing != "" {
			result.FixHint = fix.Missing
		}
		return result
	}

	result.Actual = info.Version

	// Handle wildcard - any version is fine
	if constraint == "*" {
		result.Status = StatusPass
		result.Message = "installed"
		return result
	}

	// Parse and check version constraint
	c, err := semver.NewConstraint(constraint)
	if err != nil {
		result.Status = StatusWarn
		result.Message = fmt.Sprintf("invalid constraint: %s", constraint)
		return result
	}

	// Normalize version string (handle missing patch version)
	version := normalizeVersion(info.Version)
	v, err := semver.NewVersion(version)
	if err != nil {
		result.Status = StatusWarn
		result.Message = fmt.Sprintf("cannot parse version: %s", info.Version)
		return result
	}

	if c.Check(v) {
		result.Status = StatusPass
		result.Message = fmt.Sprintf("satisfies %s", constraint)
	} else {
		result.Status = StatusFail
		result.Message = fmt.Sprintf("does not satisfy %s", constraint)
		if fix.WrongVersion != "" {
			result.FixHint = fix.WrongVersion
		}
	}

	return result
}

func checkEnvRequired(snap *snapshot.Snapshot, name string, fix config.FixConfig) Result {
	result := Result{
		Category: "env",
		Name:     name,
		Expected: "(set)",
	}

	val, exists := snap.Env[name]
	if !exists || val == "" {
		result.Status = StatusFail
		result.Message = "not set"
		result.Actual = "(missing)"
		if fix.Missing != "" {
			result.FixHint = fix.Missing
		}
	} else {
		result.Status = StatusPass
		result.Message = "set"
		result.Actual = "(set)"
	}

	return result
}

func checkEnvExpected(snap *snapshot.Snapshot, name, expected string, fix config.FixConfig) Result {
	isSecret := secrets.IsSecret(name)
	displayExpected := expected
	if isSecret {
		displayExpected = secrets.RedactedValue
	}
	result := Result{
		Category: "env",
		Name:     name,
		Expected: displayExpected,
	}

	val, exists := snap.Env[name]
	if !exists {
		result.Status = StatusFail
		result.Message = "not set"
		result.Actual = "(missing)"
		if fix.Missing != "" {
			result.FixHint = fix.Missing
		}
		return result
	}

	if isSecret {
		result.Actual = secrets.RedactedValue
	} else {
		result.Actual = val
	}
	if val == expected {
		result.Status = StatusPass
		result.Message = "matches"
	} else {
		result.Status = StatusFail
		if isSecret {
			result.Message = "does not match expected value"
		} else {
			result.Message = fmt.Sprintf("expected %s", expected)
		}
		if fix.WrongVersion != "" {
			result.FixHint = fix.WrongVersion
		}
	}

	return result
}

func updateCounts(report *Report, status CheckStatus) {
	switch status {
	case StatusPass:
		report.Passed++
	case StatusFail:
		report.Failed++
	case StatusWarn:
		report.Warned++
	}
}

func normalizeVersion(v string) string {
	// Remove leading 'v' if present
	v = strings.TrimPrefix(v, "v")

	// Add .0 suffix if only major.minor
	parts := strings.Split(v, ".")
	if len(parts) == 2 {
		v = v + ".0"
	} else if len(parts) == 1 {
		v = v + ".0.0"
	}

	return v
}

// ShouldIgnore reports whether an environment variable name matches any ignore pattern.
func ShouldIgnore(name string, patterns []string) bool {
	for _, pattern := range patterns {
		if matchesPattern(name, pattern) {
			return true
		}
	}
	return false
}

func matchesPattern(name, pattern string) bool {
	// Handle glob patterns
	if strings.Contains(pattern, "*") {
		matched, err := filepath.Match(pattern, name)
		if err != nil {
			return false // Invalid pattern syntax
		}
		return matched
	}
	return name == pattern
}
