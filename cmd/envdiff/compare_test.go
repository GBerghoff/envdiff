package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/GBerghoff/envdiff/internal/diff"
	"github.com/GBerghoff/envdiff/internal/snapshot"
)

func TestResolveCompareFormat(t *testing.T) {
	tests := []struct {
		name       string
		formatFlag string
		outputFile string
		isTTY      bool
		want       string
		wantErr    bool
	}{
		{name: "auto TTY stdout defaults to cli", formatFlag: "", outputFile: "", isTTY: true, want: "cli"},
		{name: "auto piped stdout defaults to json", formatFlag: "", outputFile: "", isTTY: false, want: "json"},
		{name: "auto with output file defaults to json even in TTY", formatFlag: "", outputFile: "diff.json", isTTY: true, want: "json"},
		{name: "explicit cli overrides pipe", formatFlag: "cli", outputFile: "", isTTY: false, want: "cli"},
		{name: "explicit json overrides TTY", formatFlag: "json", outputFile: "", isTTY: true, want: "json"},
		{name: "explicit md", formatFlag: "md", outputFile: "", isTTY: true, want: "md"},
		{name: "explicit markdown normalized to md", formatFlag: "markdown", outputFile: "", isTTY: false, want: "md"},
		{name: "unknown format returns error", formatFlag: "yaml", outputFile: "", isTTY: true, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := resolveCompareFormat(tt.formatFlag, tt.outputFile, tt.isTTY)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("expected error, got nil (format=%q)", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.want {
				t.Errorf("resolveCompareFormat() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestLoadSnapshotTarget(t *testing.T) {
	t.Run("local target snapshots live machine", func(t *testing.T) {
		name, snap, err := loadSnapshotTarget("local", true, "nonexistent.yaml")
		if err != nil {
			t.Fatalf("loadSnapshotTarget(local) error: %v", err)
		}
		if name != "local" {
			t.Errorf("name = %q, want %q", name, "local")
		}
		if snap == nil || snap.SnapshotID == "" {
			t.Errorf("expected populated snapshot with ID, got: %+v", snap)
		}
	})

	t.Run("file target loads JSON snapshot", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "ci.json")
		snap := snapshot.New()
		snap.Hostname = "ci-runner"
		if err := snap.ComputeID(); err != nil {
			t.Fatalf("ComputeID() error: %v", err)
		}
		data, err := snap.ToJSON()
		if err != nil {
			t.Fatalf("ToJSON() error: %v", err)
		}
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatalf("WriteFile() error: %v", err)
		}

		name, loaded, err := loadSnapshotTarget(path, true, "")
		if err != nil {
			t.Fatalf("loadSnapshotTarget(file) error: %v", err)
		}
		if name != "ci" {
			t.Errorf("name = %q, want %q", name, "ci")
		}
		if loaded.Hostname != "ci-runner" {
			t.Errorf("Hostname = %q, want %q", loaded.Hostname, "ci-runner")
		}
	})

	t.Run("empty docker target returns error", func(t *testing.T) {
		_, _, err := loadSnapshotTarget("docker://", true, "")
		if err == nil || !strings.Contains(err.Error(), "container name or ID required") {
			t.Fatalf("expected invalid docker target error, got: %v", err)
		}
	})
}

func TestResolveFormatAndCompactFlags(t *testing.T) {
	if got, err := resolveCompareOptions("", "", true, true, false, false); err != nil || got != "json" {
		t.Fatalf("resolveCompareOptions(--json in TTY) = (%q, %v), want (json, nil)", got, err)
	}
	if got, err := resolveCompareOptions("", "", true, false, true, true); err != nil || got != "json" {
		t.Fatalf("resolveCompareOptions(-c --diffs-only in TTY) = (%q, %v), want (json, nil)", got, err)
	}
	if _, err := resolveCompareOptions("cli", "", true, false, true, false); err == nil {
		t.Fatal("expected error combining --compact with --format cli")
	}
	if _, err := resolveCompareOptions("md", "", false, false, false, true); err == nil {
		t.Fatal("expected error combining --diffs-only with --format md")
	}

	if got, err := resolveSnapshotFormat("json", false, false, true); err != nil || got != "json" {
		t.Fatalf("resolveSnapshotFormat(-c) = (%q, %v), want (json, nil)", got, err)
	}
	if _, err := resolveSnapshotFormat("cli", true, false, true); err == nil {
		t.Fatal("expected error combining snapshot --compact with --format cli")
	}

	if useJSON, err := resolveCheckJSON("", false, true); err != nil || !useJSON {
		t.Fatalf("resolveCheckJSON(-c) = (%v, %v), want (true, nil)", useJSON, err)
	}
	if _, err := resolveCheckJSON("cli", false, true); err == nil {
		t.Fatal("expected error combining check --compact with --format cli")
	}

	existing := map[string]*snapshot.Snapshot{"ci": snapshot.New()}
	if got := uniqueTargetName("ci", existing); got != "ci#2" {
		t.Fatalf("uniqueTargetName(ci) = %q, want ci#2", got)
	}
}

func TestRunCompareHonorsEnvIgnore(t *testing.T) {
	resetCLIFlags(t)
	dir := t.TempDir()
	t.Chdir(dir)

	for _, name := range []string{"dev", "ci"} {
		snap := snapshot.New()
		snap.Env = map[string]string{
			"TERM":           name,
			"SSH_SESSION_ID": name,
			"TEMP_1":         name,
			"WORKER_2":       name,
			"APP_ENV":        name,
		}
		if err := snap.ComputeID(); err != nil {
			t.Fatal(err)
		}
		data, err := snap.ToJSON()
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name+".json", data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	cfg := []byte("env:\n  ignore:\n    - TERM\n    - '*_SESSION*'\n    - 'TEMP_?'\n    - 'WORKER_[12]'\n")
	if err := os.WriteFile("envdiff.yaml", cfg, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("custom.yaml", cfg, 0600); err != nil {
		t.Fatal(err)
	}
	compareOutput = "diff.json"
	compareFormat = "json"

	for _, tc := range []struct {
		name, configFile string
		wantDifferent    int
	}{
		{"default config", "envdiff.yaml", 1},
		{"explicit config", "custom.yaml", 1},
		{"missing optional config", "missing.yaml", 5},
	} {
		t.Run(tc.name, func(t *testing.T) {
			compareFile = tc.configFile
			if err := runCompare(compareCmd, []string{"dev.json", "ci.json"}); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(compareOutput)
			if err != nil {
				t.Fatal(err)
			}
			d, err := diff.FromJSON(data)
			if err != nil {
				t.Fatal(err)
			}
			if got := len(d.Diffs["env"]); got != tc.wantDifferent {
				t.Errorf("env fields = %d, want %d", got, tc.wantDifferent)
			}
			if d.Summary.Different != tc.wantDifferent || d.Summary.TotalFields != tc.wantDifferent+6 {
				t.Errorf("unexpected summary: %+v", d.Summary)
			}
			if fd := d.Diffs["env"]["APP_ENV"]; fd == nil || fd.Status != diff.StatusDifferent {
				t.Errorf("non-ignored difference missing: %+v", fd)
			}
			if got := d.Snapshots["dev"].Env["SSH_SESSION_ID"]; got != "dev" {
				t.Errorf("raw input snapshot changed: %q", got)
			}
		})
	}
}
