package collector

import (
	"regexp"
	"testing"

	"github.com/GBerghoff/envdiff/internal/snapshot"
)

func TestRegisterRuntime(t *testing.T) {
	def := RuntimeDefinition{
		Name:      "test-runtime",
		Command:   "go",
		Args:      []string{"version"},
		VersionRE: regexp.MustCompile(`go(\d+\.\d+)`),
	}

	RegisterRuntime(def)
	t.Cleanup(func() {
		delete(Registry, "test-runtime")
	})

	if _, ok := Registry["test-runtime"]; !ok {
		t.Fatal("test-runtime should be in Registry")
	}

	snap := snapshot.New()
	rc := &RuntimeCollector{
		Definitions: []RuntimeDefinition{def},
	}

	if err := rc.Collect(snap); err != nil {
		t.Fatalf("Collect() error = %v", err)
	}

	info, ok := snap.Runtime["test-runtime"]
	if !ok {
		t.Fatal("test-runtime should be in snapshot")
	}

	if !regexp.MustCompile(`^\d+\.\d+$`).MatchString(info.Version) {
		t.Errorf("expected major.minor version, got %q", info.Version)
	}
	if info.Path == "" {
		t.Error("expected runtime path to be populated")
	}
}

func TestNewRuntimeDefinition(t *testing.T) {
	def, err := NewRuntimeDefinition("custom-go", "go", `go(\d+\.\d+)`, []string{"version"})
	if err != nil {
		t.Fatalf("NewRuntimeDefinition() unexpected error: %v", err)
	}
	if def.Name != "custom-go" || def.Command != "go" || len(def.Args) != 1 {
		t.Errorf("unexpected definition: %+v", def)
	}

	if _, err := NewRuntimeDefinition("bad", "go", `([unclosed`, nil); err == nil {
		t.Error("expected error for invalid regular expression")
	}
}

func TestRuntimeCollector_EdgeCases(t *testing.T) {
	defs := []RuntimeDefinition{
		{
			Name:      "missing-binary",
			Command:   "envdiff-nonexistent-binary-xyz",
			Args:      []string{"--version"},
			VersionRE: regexp.MustCompile(`(\d+)`),
		},
		{
			Name:      "failing-subcommand",
			Command:   "go",
			Args:      []string{"envdiff-unknown-subcommand"},
			VersionRE: regexp.MustCompile(`go(\d+\.\d+)`),
		},
		{
			Name:      "unmatched-version",
			Command:   "go",
			Args:      []string{"version"},
			VersionRE: regexp.MustCompile(`no-such-prefix-(\d+\.\d+)`),
		},
	}

	snap := snapshot.New()
	rc := &RuntimeCollector{Definitions: defs}
	if err := rc.Collect(snap); err != nil {
		t.Fatalf("Collect() error = %v", err)
	}

	if _, exists := snap.Runtime["missing-binary"]; exists {
		t.Error("missing-binary should not be present in snapshot")
	}
	if got := snap.Runtime["failing-subcommand"]; got == nil || got.Version != "unknown" {
		t.Errorf("failing-subcommand = %+v, want Version=\"unknown\"", got)
	}
	if got := snap.Runtime["unmatched-version"]; got == nil || got.Version != "unknown" {
		t.Errorf("unmatched-version = %+v, want Version=\"unknown\"", got)
	}
}
