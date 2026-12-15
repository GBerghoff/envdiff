package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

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
