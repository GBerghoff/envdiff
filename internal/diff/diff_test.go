package diff

import (
	"encoding/json"
	"testing"

	"github.com/GBerghoff/envdiff/internal/snapshot"
)

func TestNew(t *testing.T) {
	result := New()

	if result.SchemaVersion != snapshot.SchemaVersion {
		t.Errorf("SchemaVersion = %q, want %q", result.SchemaVersion, snapshot.SchemaVersion)
	}
	if result.GeneratedAt == "" {
		t.Error("GeneratedAt should be set")
	}
	if result.Nodes == nil {
		t.Error("Nodes should be initialized")
	}
	if result.Errors == nil {
		t.Error("Errors map should be initialized")
	}
	if result.Diffs == nil {
		t.Error("Diffs map should be initialized")
	}
	if result.Snapshots == nil {
		t.Error("Snapshots map should be initialized")
	}
}

func TestToJSON(t *testing.T) {
	result := New()
	result.Nodes = []string{"node1", "node2"}
	result.Summary.TotalNodes = 2

	data, err := result.ToJSON()
	if err != nil {
		t.Fatalf("ToJSON() error = %v", err)
	}

	if len(data) == 0 {
		t.Error("ToJSON() should return non-empty data")
	}

	var parsed map[string]any
	if err := json.Unmarshal(data, &parsed); err != nil {
		t.Fatalf("Output is not valid JSON: %v", err)
	}
}

func TestFromJSON(t *testing.T) {
	original := New()
	original.Nodes = []string{"local", "ci"}
	original.Summary.TotalNodes = 2
	original.Summary.Different = 3

	data, _ := original.ToJSON()

	restored, err := FromJSON(data)
	if err != nil {
		t.Fatalf("FromJSON() error = %v", err)
	}

	if len(restored.Nodes) != 2 {
		t.Errorf("len(Nodes) = %d, want 2", len(restored.Nodes))
	}
	if restored.Summary.Different != 3 {
		t.Errorf("Summary.Different = %d, want 3", restored.Summary.Different)
	}
}

func TestFromJSON_InvalidData(t *testing.T) {
	_, err := FromJSON([]byte("not valid json"))
	if err == nil {
		t.Error("FromJSON() should return error for invalid JSON")
	}
}

func TestDiffsOnlyAndCompactJSON(t *testing.T) {
	s1 := &snapshot.Snapshot{
		System:  snapshot.SystemInfo{OS: "linux", Arch: "amd64"},
		Runtime: map[string]*snapshot.RuntimeInfo{"go": {Version: "1.26.0"}},
		Env:     map[string]string{"NODE_ENV": "development", "TZ": "UTC", "API_SECRET": "[REDACTED]"},
	}
	s2 := &snapshot.Snapshot{
		System:  snapshot.SystemInfo{OS: "linux", Arch: "amd64"},
		Runtime: map[string]*snapshot.RuntimeInfo{"go": {Version: "1.25.0"}},
		Env:     map[string]string{"NODE_ENV": "production", "TZ": "UTC", "API_SECRET": "[REDACTED]"},
	}

	full := CompareOrdered([]string{"local", "docker:app"}, map[string]*snapshot.Snapshot{
		"local":      s1,
		"docker:app": s2,
	})
	if len(full.Nodes) != 2 || full.Nodes[0] != "local" || full.Nodes[1] != "docker:app" {
		t.Fatalf("Nodes = %v, want [local docker:app]", full.Nodes)
	}

	filtered := full.DiffsOnly()
	if filtered.Snapshots != nil {
		t.Fatal("expected Snapshots to be nil in DiffsOnly view")
	}
	if _, exists := filtered.Diffs["env"]["TZ"]; exists {
		t.Error("expected equal TZ env var to be omitted in DiffsOnly view")
	}
	if _, exists := filtered.Diffs["env"]["API_SECRET"]; exists {
		t.Error("expected matching redacted API_SECRET to be omitted in DiffsOnly view")
	}
	if filtered.Diffs["env"]["NODE_ENV"] == nil || filtered.Diffs["runtime"]["go"] == nil {
		t.Fatal("expected differing NODE_ENV and go runtime to remain in DiffsOnly view")
	}

	compactBytes, err := filtered.ToCompactJSON()
	if err != nil {
		t.Fatalf("ToCompactJSON() error = %v", err)
	}
	for _, b := range compactBytes {
		if b == '\n' {
			t.Fatalf("expected single-line JSON, got newline in %s", string(compactBytes))
		}
	}
	var raw map[string]any
	if err := json.Unmarshal(compactBytes, &raw); err != nil {
		t.Fatalf("Unmarshal compact JSON error = %v", err)
	}
	if _, hasSnapshots := raw["snapshots"]; hasSnapshots {
		t.Errorf("expected snapshots key to be omitted in DiffsOnly JSON, got %s", string(compactBytes))
	}
}
