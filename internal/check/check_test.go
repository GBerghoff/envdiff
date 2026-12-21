package check

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/GBerghoff/envdiff/internal/config"
	"github.com/GBerghoff/envdiff/internal/snapshot"
)

func TestCheck_RuntimeConstraints(t *testing.T) {
	snap := &snapshot.Snapshot{
		Runtime: map[string]*snapshot.RuntimeInfo{
			"go":         {Version: "1.22.0", Path: "/usr/local/go/bin/go"},
			"node":       {Version: "18.17.0", Path: "/usr/bin/node"},
			"docker":     {Version: "26.1.0", Path: "/usr/bin/docker"},
			"bad-semver": {Version: "1.0.0", Path: "/usr/bin/bad-semver"},
			"mystery":    {Version: "unknown", Path: "/usr/bin/mystery"},
		},
	}

	cfg := &config.Config{
		Runtime: map[string]string{
			"go":         ">= 1.21.0",
			"node":       ">= 20.0.0",
			"docker":     "*",
			"python":     "*",
			"bad-semver": "not-a-constraint",
			"mystery":    ">= 1.0.0",
		},
		CustomRuntimes: []config.CustomRuntimeConfig{
			{Name: "custom-cli", Command: "custom-cli"},
			{Name: "go", Command: "go"}, // already checked via Runtime map
		},
		Fix: map[string]config.FixConfig{
			"node":   {WrongVersion: "nvm use 20"},
			"python": {Missing: "brew install python"},
		},
	}

	report := Check(snap, cfg)

	if report.Passed != 2 {
		t.Errorf("Passed = %d, want 2", report.Passed)
	}
	if report.Failed != 3 {
		t.Errorf("Failed = %d, want 3", report.Failed)
	}
	if report.Warned != 2 {
		t.Errorf("Warned = %d, want 2", report.Warned)
	}

	byName := make(map[string]Result, len(report.Results))
	for _, r := range report.Results {
		byName[r.Name] = r
	}

	if byName["node"].FixHint != "nvm use 20" {
		t.Errorf("node FixHint = %q, want %q", byName["node"].FixHint, "nvm use 20")
	}
	if byName["python"].FixHint != "brew install python" {
		t.Errorf("python FixHint = %q, want %q", byName["python"].FixHint, "brew install python")
	}
	if byName["bad-semver"].Status != StatusWarn {
		t.Errorf("bad-semver Status = %q, want %q", byName["bad-semver"].Status, StatusWarn)
	}
	if byName["mystery"].Status != StatusWarn {
		t.Errorf("mystery Status = %q, want %q", byName["mystery"].Status, StatusWarn)
	}
}

func TestCheck_EnvRequiredAndExpected(t *testing.T) {
	snap := &snapshot.Snapshot{
		Env: map[string]string{
			"HOME":      "/home/user",
			"EMPTY_VAR": "",
			"NODE_ENV":  "development",
			"LOG_LEVEL": "info",
		},
	}

	cfg := &config.Config{
		Runtime: map[string]string{},
		Env: config.EnvConfig{
			Required: []string{"HOME", "EMPTY_VAR", "DATABASE_URL"},
			Expected: map[string]string{
				"NODE_ENV":   "development",
				"LOG_LEVEL":  "debug",
				"APP_REGION": "us-east-1",
			},
		},
		Fix: map[string]config.FixConfig{
			"DATABASE_URL": {Missing: "export DATABASE_URL=postgres://..."},
			"LOG_LEVEL":    {WrongVersion: "export LOG_LEVEL=debug"},
			"APP_REGION":   {Missing: "export APP_REGION=us-east-1"},
		},
	}

	report := Check(snap, cfg)

	if report.Passed != 2 {
		t.Errorf("Passed = %d, want 2", report.Passed)
	}
	if report.Failed != 4 {
		t.Errorf("Failed = %d, want 4", report.Failed)
	}

	byName := make(map[string]Result, len(report.Results))
	for _, r := range report.Results {
		byName[r.Name] = r
	}

	if byName["DATABASE_URL"].FixHint != "export DATABASE_URL=postgres://..." {
		t.Errorf("DATABASE_URL FixHint = %q", byName["DATABASE_URL"].FixHint)
	}
	if byName["LOG_LEVEL"].FixHint != "export LOG_LEVEL=debug" {
		t.Errorf("LOG_LEVEL FixHint = %q", byName["LOG_LEVEL"].FixHint)
	}
	if byName["APP_REGION"].FixHint != "export APP_REGION=us-east-1" {
		t.Errorf("APP_REGION FixHint = %q", byName["APP_REGION"].FixHint)
	}
}

func TestCheck_Packages(t *testing.T) {
	t.Run("no package manager collected", func(t *testing.T) {
		snap := &snapshot.Snapshot{}
		cfg := &config.Config{
			Packages: []string{"git"},
		}
		report := Check(snap, cfg)
		if report.Failed != 1 || report.Results[0].Status != StatusFail {
			t.Fatalf("expected package check to fail when Packages is nil, got %+v", report)
		}
	})

	t.Run("installed and missing packages", func(t *testing.T) {
		snap := &snapshot.Snapshot{
			Packages: &snapshot.PackageInfo{
				Manager: "apt",
				Items: map[string]string{
					"git": "2.43.0",
				},
			},
		}
		cfg := &config.Config{
			Packages: []string{"git", "libssl-dev"},
			Fix: map[string]config.FixConfig{
				"libssl-dev": {Missing: "sudo apt-get install libssl-dev"},
			},
		}
		report := Check(snap, cfg)
		if report.Passed != 1 || report.Failed != 1 {
			t.Fatalf("Passed=%d Failed=%d, want 1 and 1", report.Passed, report.Failed)
		}
		if report.Results[1].FixHint != "sudo apt-get install libssl-dev" {
			t.Errorf("FixHint = %q, want apt-get hint", report.Results[1].FixHint)
		}
	})
}

func TestReport_RenderCLIAndJSON(t *testing.T) {
	report := &Report{
		Results: []Result{
			{Category: "runtime", Name: "go", Status: StatusPass, Expected: ">= 1.21.0", Actual: "1.22.4", Message: "satisfies >= 1.21.0"},
			{Category: "runtime", Name: "mystery", Status: StatusWarn, Expected: ">= 1.0.0", Actual: "unknown", Message: "cannot parse version: unknown"},
			{Category: "package", Name: "redis", Status: StatusFail, Expected: "(installed)", Actual: "(missing)", Message: "not installed", FixHint: "brew install redis"},
			{Category: "env", Name: "DATABASE_URL", Status: StatusFail, Expected: "(set)", Actual: "(missing)", Message: "not set", FixHint: "set DATABASE_URL in .env"},
		},
		Passed: 1,
		Failed: 2,
		Warned: 1,
	}

	cliOut := ansi.Strip(report.RenderCLI())
	for _, want := range []string{
		"envdiff — checking requirements",
		"RUNTIME",
		"PACKAGES",
		"ENVIRONMENT",
		"1 passed · 2 failed · 1 warnings",
		"To fix:",
		"redis: brew install redis",
		"DATABASE_URL: set DATABASE_URL in .env",
	} {
		if !strings.Contains(cliOut, want) {
			t.Errorf("RenderCLI() missing %q in output:\n%s", want, cliOut)
		}
	}

	jsonBytes, err := report.RenderJSON()
	if err != nil {
		t.Fatalf("RenderJSON() error = %v", err)
	}
	var decoded Report
	if err := json.Unmarshal(jsonBytes, &decoded); err != nil {
		t.Fatalf("Unmarshal(RenderJSON()) error = %v", err)
	}
	if decoded.Passed != 1 || decoded.Failed != 2 || decoded.Warned != 1 || len(decoded.Results) != 4 {
		t.Errorf("decoded report mismatch: %+v", decoded)
	}
}

func TestNormalizeVersion(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"1.22", "1.22.0"},
		{"v1.22.0", "1.22.0"},
		{"1", "1.0.0"},
		{"1.2.3", "1.2.3"},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got := normalizeVersion(tt.input)
			if got != tt.expected {
				t.Errorf("normalizeVersion(%q) = %q, want %q", tt.input, got, tt.expected)
			}
		})
	}
}

func TestShouldIgnore(t *testing.T) {
	patterns := []string{"HOME", "LC_*", "*_SESSION*", "[invalid*"}

	tests := []struct {
		name     string
		expected bool
	}{
		{"HOME", true},
		{"LC_ALL", true},
		{"LC_CTYPE", true},
		{"SSH_SESSION_ID", true},
		{"PATH", false},
		{"NODE_ENV", false},
		{"[invalid", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ShouldIgnore(tt.name, patterns)
			if got != tt.expected {
				t.Errorf("ShouldIgnore(%q) = %v, want %v", tt.name, got, tt.expected)
			}
		})
	}
}

func TestCheck_ExpectedSecretRedactionAndCompactJSON(t *testing.T) {
	snap := &snapshot.Snapshot{
		Env: map[string]string{
			"API_TOKEN": "live-secret-value-123",
		},
	}
	cfg := &config.Config{
		Env: config.EnvConfig{
			Expected: map[string]string{
				"API_TOKEN": "expected-secret-value-456",
			},
		},
	}

	report := Check(snap, cfg)
	if report.Failed != 1 {
		t.Fatalf("Failed = %d, want 1", report.Failed)
	}
	compact, err := report.RenderCompactJSON()
	if err != nil {
		t.Fatalf("RenderCompactJSON() error = %v", err)
	}
	out := string(compact)
	if strings.Contains(out, "\n") {
		t.Fatalf("expected single-line compact JSON, got %q", out)
	}
	if strings.Contains(out, "live-secret-value-123") || strings.Contains(out, "expected-secret-value-456") {
		t.Fatalf("expected secret values to be redacted in check report, got %s", out)
	}
	var decoded Report
	if err := json.Unmarshal(compact, &decoded); err != nil {
		t.Fatalf("Unmarshal compact check report error = %v", err)
	}
	if len(decoded.Results) != 1 || decoded.Results[0].Actual != "[REDACTED]" || decoded.Results[0].Expected != "[REDACTED]" {
		t.Fatalf("unexpected decoded results: %+v", decoded.Results)
	}
}
