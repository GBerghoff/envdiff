package collector

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"testing"

	"github.com/GBerghoff/envdiff/internal/secrets"
	"github.com/GBerghoff/envdiff/internal/snapshot"
)

type fakeDockerRunner struct {
	handler func(args []string) ([]byte, error)
}

func (f *fakeDockerRunner) Run(_ context.Context, args ...string) ([]byte, error) {
	return f.handler(args)
}

func TestDockerCollector_CollectFull(t *testing.T) {
	inspectJSON := `[{
		"Name": "/my-app",
		"Platform": "linux",
		"Config": {
			"Hostname": "app-container-01",
			"Env": ["APP_ENV=staging", "API_KEY=super-secret"]
		},
		"State": {
			"Status": "running",
			"Running": true
		}
	}]`

	runner := &fakeDockerRunner{
		handler: func(args []string) ([]byte, error) {
			joined := strings.Join(args, " ")
			switch {
			case args[0] == "inspect":
				return []byte(inspectJSON), nil
			case joined == "exec my-app env":
				return []byte("APP_ENV=production\nAPI_KEY=live-secret\nNODE_ENV=production\n"), nil
			case args[0] == "exec" && len(args) >= 4 && args[2] == "sh" && strings.Contains(args[4], "uname -s"):
				return []byte("Linux\n---SEP---\nx86_64\n---SEP---\n6.6.0-linuxkit\n---SEP---\n4\n---SEP---\nNAME=\"Alpine Linux\"\nPRETTY_NAME=\"Alpine Linux v3.20\"\n"), nil
			case args[0] == "exec" && len(args) >= 4 && args[2] == "sh" && strings.Contains(args[4], "ENVDIFF_RT"):
				return []byte("===ENVDIFF_RT===node\n/usr/local/bin/node\nv20.11.1\n===ENVDIFF_RT===go\n/usr/local/go/bin/go\ngo version go1.22.3 linux/amd64\n"), nil
			case joined == "exec my-app cat /etc/hosts":
				return []byte("127.0.0.1\tlocalhost\n172.17.0.2\tapp-container-01\n"), nil
			default:
				return nil, errors.New("unexpected command: " + joined)
			}
		},
	}

	dc := &DockerCollector{
		Container: "my-app",
		Redact:    true,
		Definitions: []RuntimeDefinition{
			{Name: "node", Command: "node", Args: []string{"-v"}, VersionRE: regexp.MustCompile(`v?(\d+\.\d+\.\d+)`)},
			{Name: "go", Command: "go", Args: []string{"version"}, VersionRE: regexp.MustCompile(`go(\d+\.\d+\.?\d*)`)},
		},
		Runner: runner,
	}

	snap := snapshot.New()
	if err := dc.Collect(snap); err != nil {
		t.Fatalf("Collect() unexpected error: %v", err)
	}

	if snap.CollectedVia != "docker" {
		t.Errorf("CollectedVia = %q, want %q", snap.CollectedVia, "docker")
	}
	if snap.Hostname != "app-container-01" {
		t.Errorf("Hostname = %q, want %q", snap.Hostname, "app-container-01")
	}
	if snap.System.OS != "linux" || snap.System.Arch != "amd64" || snap.System.Kernel != "6.6.0-linuxkit" || snap.System.CPUCores != 4 {
		t.Errorf("unexpected System info: %+v", snap.System)
	}
	if snap.System.OSVersion != "Alpine Linux v3.20" {
		t.Errorf("OSVersion = %q, want %q", snap.System.OSVersion, "Alpine Linux v3.20")
	}
	if snap.Env["APP_ENV"] != "production" {
		t.Errorf("APP_ENV = %q, want %q", snap.Env["APP_ENV"], "production")
	}
	if snap.Env["API_KEY"] != secrets.RedactedValue {
		t.Errorf("API_KEY = %q, want %q", snap.Env["API_KEY"], secrets.RedactedValue)
	}
	if snap.Runtime["node"] == nil || snap.Runtime["node"].Version != "20.11.1" || snap.Runtime["node"].Path != "/usr/local/bin/node" {
		t.Errorf("unexpected node runtime: %+v", snap.Runtime["node"])
	}
	if snap.Runtime["go"] == nil || snap.Runtime["go"].Version != "1.22.3" {
		t.Errorf("unexpected go runtime: %+v", snap.Runtime["go"])
	}
	if snap.Network == nil || snap.Network.Hosts["localhost"] != "127.0.0.1" {
		t.Errorf("unexpected network hosts: %+v", snap.Network)
	}
}

func TestDockerCollector_DistrolessFallback(t *testing.T) {
	inspectJSON := `[{
		"Name": "/distroless-svc",
		"Platform": "linux",
		"Config": {
			"Hostname": "distroless-01",
			"Env": ["SERVICE=billing", "DB_PASSWORD=topsecret"]
		},
		"State": {
			"Status": "running",
			"Running": true
		}
	}]`

	runner := &fakeDockerRunner{
		handler: func(args []string) ([]byte, error) {
			if args[0] == "inspect" {
				return []byte(inspectJSON), nil
			}
			// Simulate distroless container with no shell or env binary.
			return []byte("executable file not found in $PATH"), errors.New("exit status 126")
		},
	}

	dc := &DockerCollector{
		Container: "distroless-svc",
		Redact:    false,
		Runner:    runner,
	}

	snap := snapshot.New()
	if err := dc.Collect(snap); err != nil {
		t.Fatalf("Collect() should degrade gracefully on distroless, got error: %v", err)
	}
	if snap.Env["SERVICE"] != "billing" {
		t.Errorf("SERVICE = %q, want %q", snap.Env["SERVICE"], "billing")
	}
	if snap.Env["DB_PASSWORD"] != "topsecret" {
		t.Errorf("DB_PASSWORD = %q, want %q when Redact=false", snap.Env["DB_PASSWORD"], "topsecret")
	}
}

func TestDockerCollector_Errors(t *testing.T) {
	t.Run("empty container", func(t *testing.T) {
		dc := &DockerCollector{Container: "   "}
		if err := dc.Collect(snapshot.New()); err == nil {
			t.Fatal("expected error for empty container name")
		}
	})

	t.Run("container not running", func(t *testing.T) {
		runner := &fakeDockerRunner{
			handler: func(args []string) ([]byte, error) {
				return []byte(`[{"State":{"Status":"exited","Running":false}}]`), nil
			},
		}
		dc := &DockerCollector{Container: "stopped-app", Runner: runner}
		err := dc.Collect(snapshot.New())
		if err == nil || !strings.Contains(err.Error(), "not running") {
			t.Fatalf("expected not running error, got: %v", err)
		}
	})

	t.Run("inspect fails", func(t *testing.T) {
		runner := &fakeDockerRunner{
			handler: func(args []string) ([]byte, error) {
				return []byte("Error: No such object: missing"), errors.New("exit status 1")
			},
		}
		dc := &DockerCollector{Container: "missing", Runner: runner}
		if err := dc.Collect(snapshot.New()); err == nil {
			t.Fatal("expected error when docker inspect fails")
		}
	})
}
