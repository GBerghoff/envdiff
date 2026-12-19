package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/GBerghoff/envdiff/internal/diff"
	"github.com/GBerghoff/envdiff/internal/snapshot"
)

type stubDockerRunner struct {
	fn func(args []string) ([]byte, error)
}

func (s *stubDockerRunner) Run(_ context.Context, args ...string) ([]byte, error) {
	return s.fn(args)
}

func resetCLIFlags(t *testing.T) {
	t.Helper()
	t.Cleanup(func() {
		snapshotNoRedact = false
		snapshotOutput = ""
		snapshotFormat = "json"
		snapshotFile = "envdiff.yaml"

		compareOutput = ""
		compareFormat = ""
		compareNoRedact = false
		compareFile = "envdiff.yaml"
		dockerRunner = nil

		renderMarkdown = false
		renderOutput = ""

		checkFile = "envdiff.yaml"
		checkJSON = false
		checkQuiet = false

		initForce = false
		exitFunc = os.Exit
	})
}

func writeTestSnapshotFile(t *testing.T, dir, filename, host, goVer string) string {
	t.Helper()
	snap := snapshot.New()
	snap.Hostname = host
	snap.System = snapshot.SystemInfo{
		OS:        "linux",
		OSVersion: "Ubuntu 24.04",
		Arch:      "amd64",
		CPUCores:  4,
		MemoryGB:  16,
		Hostname:  host,
	}
	snap.Runtime["go"] = &snapshot.RuntimeInfo{Version: goVer, Path: "/usr/local/go/bin/go"}
	snap.Env["APP_ENV"] = host
	if err := snap.ComputeID(); err != nil {
		t.Fatalf("ComputeID() error = %v", err)
	}
	data, err := snap.ToJSON()
	if err != nil {
		t.Fatalf("ToJSON() error = %v", err)
	}
	p := filepath.Join(dir, filename)
	if err := os.WriteFile(p, data, 0o600); err != nil {
		t.Fatalf("WriteFile(%s) error = %v", p, err)
	}
	return p
}

func TestRunInit(t *testing.T) {
	resetCLIFlags(t)
	dir := t.TempDir()
	t.Chdir(dir)

	initForce = false
	if err := runInit(initCmd, nil); err != nil {
		t.Fatalf("runInit() error = %v", err)
	}

	target := filepath.Join(dir, "envdiff.yaml")
	content, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("ReadFile(envdiff.yaml) error = %v", err)
	}
	if !strings.Contains(string(content), "runtime:") {
		t.Error("expected generated envdiff.yaml to contain runtime section")
	}

	if err := runInit(initCmd, nil); err == nil {
		t.Fatal("expected error when envdiff.yaml already exists without --force")
	}

	if err := os.WriteFile(target, []byte("custom"), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	initForce = true
	if err := runInit(initCmd, nil); err != nil {
		t.Fatalf("runInit(--force) error = %v", err)
	}
	overwritten, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}
	if string(overwritten) == "custom" {
		t.Error("expected --force to overwrite existing file")
	}
}

func TestLoadRuntimesAndPackages(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "envdiff.yaml")
	yamlData := `packages:
  - git
  - curl
custom_runtimes:
  - name: custom-go
    command: go
    args: ["version"]
    regex: "go(\\d+\\.\\d+)"
  - name: invalid-re
    command: go
    regex: "([unclosed"
`
	if err := os.WriteFile(cfgPath, []byte(yamlData), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	defs, pkgs := loadRuntimesAndPackages(cfgPath)
	if len(pkgs) != 2 {
		t.Errorf("len(pkgs) = %d, want 2", len(pkgs))
	}

	foundCustom := false
	for _, d := range defs {
		if d.Name == "custom-go" {
			foundCustom = true
		}
		if d.Name == "invalid-re" {
			t.Error("invalid regex runtime should have been skipped")
		}
	}
	if !foundCustom {
		t.Error("expected custom-go runtime definition to be loaded")
	}
}

func TestRunSnapshot_FormatsAndErrors(t *testing.T) {
	resetCLIFlags(t)
	dir := t.TempDir()
	snapshotFile = filepath.Join(dir, "nonexistent.yaml")

	tests := []struct {
		name    string
		format  string
		outFile string
		wantSub string
		wantErr bool
	}{
		{
			name:    "json to file",
			format:  "json",
			outFile: filepath.Join(dir, "snap.json"),
			wantSub: `"schema_version"`,
		},
		{
			name:    "cli to file strips ansi",
			format:  "cli",
			outFile: filepath.Join(dir, "snap.txt"),
			wantSub: "SYSTEM",
		},
		{
			name:    "markdown to file",
			format:  "md",
			outFile: filepath.Join(dir, "snap.md"),
			wantSub: "# Environment Snapshot",
		},
		{
			name:   "cli to stdout",
			format: "cli",
		},
		{
			name:   "json to stdout",
			format: "json",
		},
		{
			name:    "unknown format",
			format:  "xml",
			wantErr: true,
		},
		{
			name:    "unwritable output path",
			format:  "json",
			outFile: filepath.Join(dir, "missing-dir", "snap.json"),
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			snapshotFormat = tt.format
			snapshotOutput = tt.outFile
			err := runSnapshot(snapshotCmd, nil)
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("runSnapshot() error = %v", err)
			}
			if tt.outFile != "" {
				got, err := os.ReadFile(tt.outFile)
				if err != nil {
					t.Fatalf("ReadFile(%s) error = %v", tt.outFile, err)
				}
				if !strings.Contains(string(got), tt.wantSub) {
					t.Errorf("output missing %q:\n%s", tt.wantSub, string(got))
				}
				if tt.format == "cli" && strings.Contains(string(got), "\x1b[") {
					t.Error("expected ANSI escape sequences to be stripped when writing CLI output to file")
				}
			}
		})
	}
}

func TestRunCompare_FormatsTargetsAndErrors(t *testing.T) {
	resetCLIFlags(t)
	dir := t.TempDir()
	fileA := writeTestSnapshotFile(t, dir, "local.json", "dev-laptop", "1.22.0")
	fileB := writeTestSnapshotFile(t, dir, "ci.json", "ci-runner", "1.21.0")
	compareFile = filepath.Join(dir, "nonexistent.yaml")

	tests := []struct {
		name    string
		args    []string
		format  string
		outFile string
		wantSub string
		wantErr bool
	}{
		{
			name:    "json diff to file",
			args:    []string{fileA, fileB},
			format:  "json",
			outFile: filepath.Join(dir, "diff.json"),
			wantSub: `"diffs"`,
		},
		{
			name:    "cli diff to file strips ansi",
			args:    []string{fileA, fileB},
			format:  "cli",
			outFile: filepath.Join(dir, "diff.txt"),
			wantSub: "RUNTIME",
		},
		{
			name:    "markdown diff to file",
			args:    []string{fileA, fileB},
			format:  "md",
			outFile: filepath.Join(dir, "diff.md"),
			wantSub: "# Environment Diff",
		},
		{
			name:   "cli diff to stdout",
			args:   []string{fileA, fileB},
			format: "cli",
		},
		{
			name:   "markdown diff to stdout",
			args:   []string{fileA, fileB},
			format: "md",
		},
		{
			name:    "invalid format",
			args:    []string{fileA, fileB},
			format:  "csv",
			wantErr: true,
		},
		{
			name:    "missing target file",
			args:    []string{fileA, filepath.Join(dir, "missing.json")},
			format:  "json",
			wantErr: true,
		},
		{
			name:    "unwritable output file",
			args:    []string{fileA, fileB},
			format:  "json",
			outFile: filepath.Join(dir, "no-such-dir", "diff.json"),
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			compareFormat = tt.format
			compareOutput = tt.outFile
			err := runCompare(compareCmd, tt.args)
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("runCompare() error = %v", err)
			}
			if tt.outFile != "" {
				got, err := os.ReadFile(tt.outFile)
				if err != nil {
					t.Fatalf("ReadFile(%s) error = %v", tt.outFile, err)
				}
				if !strings.Contains(string(got), tt.wantSub) {
					t.Errorf("output missing %q", tt.wantSub)
				}
			}
		})
	}

	// Invalid JSON target file.
	badJSON := filepath.Join(dir, "corrupt.json")
	if err := os.WriteFile(badJSON, []byte("{bad"), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	if _, _, err := loadSnapshotTarget(badJSON, true, ""); err == nil {
		t.Error("expected error for invalid snapshot JSON")
	}

	// Docker target via injected runner (both success and failure).
	dockerRunner = &stubDockerRunner{
		fn: func(args []string) ([]byte, error) {
			if args[0] == "inspect" {
				return []byte(`[{"Name":"/web","Platform":"linux","Config":{"Hostname":"web-01","Env":["PORT=8080"]},"State":{"Status":"running","Running":true}}]`), nil
			}
			return nil, errors.New("no shell")
		},
	}
	name, snap, err := loadSnapshotTarget("docker://web", true, filepath.Join(dir, "none.yaml"))
	if err != nil {
		t.Fatalf("loadSnapshotTarget(docker://web) error = %v", err)
	}
	if name != "docker:web" || snap.Hostname != "web-01" || snap.SnapshotID == "" {
		t.Errorf("unexpected docker snapshot: name=%q snap=%+v", name, snap)
	}

	dockerRunner = &stubDockerRunner{
		fn: func(_ []string) ([]byte, error) {
			return []byte("no such container"), errors.New("exit 1")
		},
	}
	if _, _, err := loadSnapshotTarget("docker://missing", true, ""); err == nil {
		t.Error("expected error when docker inspect fails")
	}
}

func TestIsTerminal(t *testing.T) {
	f, err := os.CreateTemp(t.TempDir(), "file-*")
	if err != nil {
		t.Fatalf("CreateTemp() error = %v", err)
	}
	if isTerminal(f) {
		t.Error("regular file should not be reported as terminal")
	}
	if err := f.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	if isTerminal(f) {
		t.Error("closed file should return false")
	}
}

func TestRunRender(t *testing.T) {
	resetCLIFlags(t)
	dir := t.TempDir()
	snapPath := writeTestSnapshotFile(t, dir, "snap.json", "render-host", "1.22.0")

	snapA, err := snapshot.FromJSON([]byte(`{"schema_version":"1","hostname":"a","system":{"os":"linux"},"runtime":{},"env":{}}`))
	if err != nil {
		t.Fatalf("FromJSON() error = %v", err)
	}
	snapB, err := snapshot.FromJSON([]byte(`{"schema_version":"1","hostname":"b","system":{"os":"darwin"},"runtime":{},"env":{}}`))
	if err != nil {
		t.Fatalf("FromJSON() error = %v", err)
	}
	d := diff.Compare(map[string]*snapshot.Snapshot{"a": snapA, "b": snapB})
	diffJSON, err := d.ToJSON()
	if err != nil {
		t.Fatalf("d.ToJSON() error = %v", err)
	}
	diffPath := filepath.Join(dir, "diff.json")
	if err := os.WriteFile(diffPath, diffJSON, 0o600); err != nil {
		t.Fatalf("WriteFile(diff.json) error = %v", err)
	}

	// Render snapshot as CLI and Markdown to files and stdout.
	renderMarkdown = false
	renderOutput = filepath.Join(dir, "snap.txt")
	if err := runRender(renderCmd, []string{snapPath}); err != nil {
		t.Fatalf("runRender(snap cli) error = %v", err)
	}
	renderMarkdown = true
	renderOutput = filepath.Join(dir, "snap.md")
	if err := runRender(renderCmd, []string{snapPath}); err != nil {
		t.Fatalf("runRender(snap md) error = %v", err)
	}

	// Render diff as CLI and Markdown to stdout.
	renderOutput = ""
	renderMarkdown = false
	if err := runRender(renderCmd, []string{diffPath}); err != nil {
		t.Fatalf("runRender(diff cli stdout) error = %v", err)
	}
	renderMarkdown = true
	if err := runRender(renderCmd, []string{diffPath}); err != nil {
		t.Fatalf("runRender(diff md stdout) error = %v", err)
	}

	// Render diff from stdin ("-").
	renderCmd.SetIn(strings.NewReader(string(diffJSON)))
	if err := runRender(renderCmd, []string{"-"}); err != nil {
		t.Fatalf("runRender(stdin) error = %v", err)
	}

	// Error cases: missing file, invalid JSON, unwritable output.
	if err := runRender(renderCmd, []string{filepath.Join(dir, "missing.json")}); err == nil {
		t.Error("expected error for missing input file")
	}
	invalidPath := filepath.Join(dir, "invalid.json")
	if err := os.WriteFile(invalidPath, []byte("not-json"), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	if err := runRender(renderCmd, []string{invalidPath}); err == nil {
		t.Error("expected error for invalid JSON")
	}
	renderOutput = filepath.Join(dir, "no-dir", "out.md")
	if err := runRender(renderCmd, []string{snapPath}); err == nil {
		t.Error("expected error for unwritable output path")
	}
}

func TestRunCheck(t *testing.T) {
	resetCLIFlags(t)
	dir := t.TempDir()

	// 1. Missing config file.
	checkFile = filepath.Join(dir, "missing.yaml")
	if err := runCheck(checkCmd, nil); err == nil || !strings.Contains(err.Error(), "envdiff init") {
		t.Fatalf("expected missing config hint, got %v", err)
	}

	// 2. Malformed YAML config.
	badCfg := filepath.Join(dir, "bad.yaml")
	if err := os.WriteFile(badCfg, []byte("runtime: [unclosed"), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	checkFile = badCfg
	if err := runCheck(checkCmd, nil); err == nil {
		t.Fatal("expected error for malformed YAML")
	}

	// 3. Invalid custom runtime regex.
	badRegexCfg := filepath.Join(dir, "bad-regex.yaml")
	if err := os.WriteFile(badRegexCfg, []byte("custom_runtimes:\n  - name: bad\n    command: go\n    regex: \"([\"\n"), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	checkFile = badRegexCfg
	if err := runCheck(checkCmd, nil); err == nil || !strings.Contains(err.Error(), "invalid custom runtime") {
		t.Fatalf("expected invalid custom runtime error, got %v", err)
	}

	// 4. Passing config in CLI, JSON, and quiet modes.
	t.Setenv("ENVDIFF_TEST_REQUIRED_VAR", "ok")
	passCfg := filepath.Join(dir, "pass.yaml")
	passYAML := `runtime:
  go: "*"
custom_runtimes:
  - name: custom-go-check
    command: go
    args: ["version"]
    regex: "go(\\d+\\.\\d+)"
env:
  required:
    - ENVDIFF_TEST_REQUIRED_VAR
`
	if err := os.WriteFile(passCfg, []byte(passYAML), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	checkFile = passCfg

	checkJSON = false
	checkQuiet = false
	if err := runCheck(checkCmd, nil); err != nil {
		t.Fatalf("runCheck(CLI pass) error = %v", err)
	}

	checkJSON = true
	if err := runCheck(checkCmd, nil); err != nil {
		t.Fatalf("runCheck(JSON pass) error = %v", err)
	}

	checkQuiet = true
	if err := runCheck(checkCmd, nil); err != nil {
		t.Fatalf("runCheck(quiet pass) error = %v", err)
	}

	// 5. Failing config triggers exitFunc(1) in both quiet and normal modes.
	failCfg := filepath.Join(dir, "fail.yaml")
	if err := os.WriteFile(failCfg, []byte("env:\n  required:\n    - ENVDIFF_DEFINITELY_UNSET_VAR\n"), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	checkFile = failCfg

	exitCodes := []int{}
	exitFunc = func(code int) {
		exitCodes = append(exitCodes, code)
	}

	checkQuiet = true
	if err := runCheck(checkCmd, nil); err != nil {
		t.Fatalf("runCheck(quiet fail) error = %v", err)
	}
	checkQuiet = false
	checkJSON = true
	if err := runCheck(checkCmd, nil); err != nil {
		t.Fatalf("runCheck(json fail) error = %v", err)
	}
	if len(exitCodes) != 2 || exitCodes[0] != 1 || exitCodes[1] != 1 {
		t.Errorf("exitCodes = %v, want [1 1]", exitCodes)
	}
}

func TestMainEntry(t *testing.T) {
	resetCLIFlags(t)
	origArgs := os.Args
	t.Cleanup(func() { os.Args = origArgs })

	var exited int
	exitFunc = func(code int) { exited = code }

	os.Args = []string{"envdiff", "--version"}
	main()
	if exited != 0 {
		t.Errorf("expected exit code 0 for --version, got %d", exited)
	}

	os.Args = []string{"envdiff", "unknown-command-xyz"}
	main()
	if exited != 1 {
		t.Errorf("expected exit code 1 for unknown command, got %d", exited)
	}
}
