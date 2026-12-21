package collector

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/GBerghoff/envdiff/internal/snapshot"
)

type failingCollector struct{}

func (f *failingCollector) Collect(_ *snapshot.Snapshot) error {
	return errors.New("collector boom")
}

func TestCollectAll_PopulatesSnapshot(t *testing.T) {
	snap := snapshot.New()

	err := CollectAll(snap, false, nil, nil)
	if err != nil {
		t.Fatalf("CollectAll() error = %v", err)
	}

	if snap.System.OS == "" {
		t.Error("System.OS should be populated")
	}
	if snap.System.Arch == "" {
		t.Error("System.Arch should be populated")
	}
	if len(snap.Env) == 0 {
		t.Error("Env should be populated with environment variables")
	}
}

func TestCollectAll_WithRedaction(t *testing.T) {
	snap := snapshot.New()

	err := CollectAll(snap, true, nil, nil)
	if err != nil {
		t.Fatalf("CollectAll() error = %v", err)
	}

	if len(snap.Env) == 0 {
		t.Error("Env should be populated even with redaction enabled")
	}
}

func TestRunCollectors_IsolatesFailures(t *testing.T) {
	snap := snapshot.New()
	runCollectors(snap, []Collector{
		&failingCollector{},
		&EnvCollector{Redact: false},
	})
	if len(snap.Env) == 0 {
		t.Error("subsequent collectors should still run after a failure")
	}
}

func TestSystemCollector_Collect(t *testing.T) {
	snap := snapshot.New()
	c := &SystemCollector{}

	err := c.Collect(snap)
	if err != nil {
		t.Fatalf("SystemCollector.Collect() error = %v", err)
	}

	if snap.System.OS == "" {
		t.Error("OS should be populated")
	}
	if snap.System.Arch == "" {
		t.Error("Arch should be populated")
	}
	if snap.System.CPUCores <= 0 {
		t.Error("CPUCores should be positive")
	}
	if snap.System.MemoryGB <= 0 {
		t.Errorf("MemoryGB should be positive, got %d", snap.System.MemoryGB)
	}
	if snap.Hostname == "" {
		t.Error("Hostname should be populated")
	}
}

func TestSystemCollector_PlatformParsers(t *testing.T) {
	dir := t.TempDir()
	osRelease := filepath.Join(dir, "os-release")
	if err := os.WriteFile(osRelease, []byte("ID=ubuntu\nPRETTY_NAME=\"Ubuntu 24.04.1 LTS\"\n"), 0o600); err != nil {
		t.Fatalf("WriteFile(os-release) error = %v", err)
	}

	osReleaseNoPretty := filepath.Join(dir, "os-release-minimal")
	if err := os.WriteFile(osReleaseNoPretty, []byte("ID=alpine\n"), 0o600); err != nil {
		t.Fatalf("WriteFile(os-release-minimal) error = %v", err)
	}

	meminfo := filepath.Join(dir, "meminfo")
	if err := os.WriteFile(meminfo, []byte("MemTotal:       16777216 kB\nMemFree:         2048000 kB\n"), 0o600); err != nil {
		t.Fatalf("WriteFile(meminfo) error = %v", err)
	}

	meminfoInvalid := filepath.Join(dir, "meminfo-invalid")
	if err := os.WriteFile(meminfoInvalid, []byte("MemFree: 1024 kB\n"), 0o600); err != nil {
		t.Fatalf("WriteFile(meminfo-invalid) error = %v", err)
	}

	tests := []struct {
		name          string
		collector     SystemCollector
		wantOS        string
		wantOSVersion string
		wantKernel    string
		wantMemoryGB  int
	}{
		{
			name: "linux with os-release and meminfo",
			collector: SystemCollector{
				goos:          "linux",
				osReleasePath: osRelease,
				meminfoPath:   meminfo,
				runCommand: func(name string, _ ...string) ([]byte, error) {
					if name == "uname" {
						return []byte("6.8.0-45-generic\n"), nil
					}
					return nil, errors.New("unexpected command")
				},
			},
			wantOS:        "linux",
			wantOSVersion: "Ubuntu 24.04.1 LTS",
			wantKernel:    "6.8.0-45-generic",
			wantMemoryGB:  16,
		},
		{
			name: "linux fallbacks when files lack fields or missing",
			collector: SystemCollector{
				goos:          "linux",
				osReleasePath: osReleaseNoPretty,
				meminfoPath:   meminfoInvalid,
				runCommand: func(_ string, _ ...string) ([]byte, error) {
					return nil, errors.New("no uname")
				},
			},
			wantOS:        "linux",
			wantOSVersion: "Linux",
			wantKernel:    "",
			wantMemoryGB:  0,
		},
		{
			name: "linux missing files",
			collector: SystemCollector{
				goos:          "linux",
				osReleasePath: filepath.Join(dir, "missing-os"),
				meminfoPath:   filepath.Join(dir, "missing-mem"),
				runCommand: func(_ string, _ ...string) ([]byte, error) {
					return nil, errors.New("no uname")
				},
			},
			wantOS:        "linux",
			wantOSVersion: "Linux",
			wantKernel:    "",
			wantMemoryGB:  0,
		},
		{
			name: "darwin with sw_vers and sysctl",
			collector: SystemCollector{
				goos: "darwin",
				runCommand: func(name string, _ ...string) ([]byte, error) {
					switch name {
					case "sw_vers":
						return []byte("14.6.1\n"), nil
					case "sysctl":
						return []byte("34359738368\n"), nil
					case "uname":
						return []byte("23.6.0\n"), nil
					default:
						return nil, errors.New("unexpected")
					}
				},
			},
			wantOS:        "darwin",
			wantOSVersion: "macOS 14.6.1",
			wantKernel:    "23.6.0",
			wantMemoryGB:  32,
		},
		{
			name: "darwin command and parse failures",
			collector: SystemCollector{
				goos: "darwin",
				runCommand: func(name string, _ ...string) ([]byte, error) {
					if name == "sysctl" {
						return []byte("not-a-number"), nil
					}
					return nil, errors.New("failed")
				},
			},
			wantOS:        "darwin",
			wantOSVersion: "macOS",
			wantKernel:    "",
			wantMemoryGB:  0,
		},
		{
			name: "windows with mocked ver and memory",
			collector: SystemCollector{
				goos: "windows",
				runCommand: func(name string, _ ...string) ([]byte, error) {
					if name == "cmd" {
						return []byte("Microsoft Windows [Version 10.0.22631.4169]\r\n"), nil
					}
					return nil, errors.New("no uname")
				},
				windowsMemory: func() int { return 64 },
			},
			wantOS:        "windows",
			wantOSVersion: "Microsoft Windows [Version 10.0.22631.4169]",
			wantKernel:    "",
			wantMemoryGB:  64,
		},
		{
			name: "windows fallback on ver failure",
			collector: SystemCollector{
				goos: "windows",
				runCommand: func(_ string, _ ...string) ([]byte, error) {
					return nil, errors.New("cmd failed")
				},
			},
			wantOS:        "windows",
			wantOSVersion: "Windows",
			wantKernel:    "",
			wantMemoryGB:  getWindowsMemoryGB(),
		},
		{
			name: "unsupported OS fallback",
			collector: SystemCollector{
				goos: "freebsd",
				runCommand: func(_ string, _ ...string) ([]byte, error) {
					return nil, errors.New("unavailable")
				},
			},
			wantOS:        "freebsd",
			wantOSVersion: "freebsd",
			wantKernel:    "",
			wantMemoryGB:  0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			snap := snapshot.New()
			if err := tt.collector.Collect(snap); err != nil {
				t.Fatalf("Collect() error = %v", err)
			}
			if snap.System.OS != tt.wantOS {
				t.Errorf("OS = %q, want %q", snap.System.OS, tt.wantOS)
			}
			if snap.System.OSVersion != tt.wantOSVersion {
				t.Errorf("OSVersion = %q, want %q", snap.System.OSVersion, tt.wantOSVersion)
			}
			if snap.System.Kernel != tt.wantKernel {
				t.Errorf("Kernel = %q, want %q", snap.System.Kernel, tt.wantKernel)
			}
			if snap.System.MemoryGB != tt.wantMemoryGB {
				t.Errorf("MemoryGB = %d, want %d", snap.System.MemoryGB, tt.wantMemoryGB)
			}
		})
	}
}

func TestBytesToGB(t *testing.T) {
	const gib = uint64(1024 * 1024 * 1024)
	tests := []struct {
		name  string
		bytes uint64
		want  int
	}{
		{name: "zero", bytes: 0, want: 0},
		{name: "sub-gigabyte rounds up to 1", bytes: 256 * 1024 * 1024, want: 1},
		{name: "exact 16 GiB", bytes: 16 * gib, want: 16},
		{name: "hardware-reserved 15.75 GiB rounds to 16", bytes: 15*gib + 3*gib/4, want: 16},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := bytesToGB(tt.bytes); got != tt.want {
				t.Errorf("bytesToGB(%d) = %d, want %d", tt.bytes, got, tt.want)
			}
		})
	}
}

func TestEnvCollector_Collect(t *testing.T) {
	t.Setenv("ENVDIFF_TEST_PLAIN", "visible")
	t.Setenv("ENVDIFF_TEST_SECRET_TOKEN", "s3cr3t")

	snapPlain := snapshot.New()
	if err := (&EnvCollector{Redact: false}).Collect(snapPlain); err != nil {
		t.Fatalf("EnvCollector.Collect() error = %v", err)
	}
	if snapPlain.Env["ENVDIFF_TEST_PLAIN"] != "visible" {
		t.Errorf("ENVDIFF_TEST_PLAIN = %q, want %q", snapPlain.Env["ENVDIFF_TEST_PLAIN"], "visible")
	}
	if snapPlain.Env["ENVDIFF_TEST_SECRET_TOKEN"] != "s3cr3t" {
		t.Errorf("ENVDIFF_TEST_SECRET_TOKEN = %q, want unredacted value", snapPlain.Env["ENVDIFF_TEST_SECRET_TOKEN"])
	}

	snapRedacted := snapshot.New()
	if err := (&EnvCollector{Redact: true}).Collect(snapRedacted); err != nil {
		t.Fatalf("EnvCollector.Collect() error = %v", err)
	}
	if snapRedacted.Env["ENVDIFF_TEST_SECRET_TOKEN"] != "[REDACTED]" {
		t.Errorf("ENVDIFF_TEST_SECRET_TOKEN = %q, want [REDACTED]", snapRedacted.Env["ENVDIFF_TEST_SECRET_TOKEN"])
	}
}

func TestRuntimeCollector_Collect(t *testing.T) {
	snap := snapshot.New()
	rc := &RuntimeCollector{}

	if err := rc.Collect(snap); err != nil {
		t.Fatalf("RuntimeCollector.Collect() error = %v", err)
	}
	if snap.Runtime == nil {
		t.Error("Runtime map should be initialized")
	}
}

func TestNetworkCollector_Collect(t *testing.T) {
	snap := snapshot.New()
	nc := &NetworkCollector{}

	if err := nc.Collect(snap); err != nil {
		t.Fatalf("NetworkCollector.Collect() error = %v", err)
	}
	if snap.Network == nil {
		t.Error("Network should be populated")
	}
}

func TestNetworkCollector_HostsAndPorts(t *testing.T) {
	dir := t.TempDir()
	hostsFile := filepath.Join(dir, "hosts")
	hostsContent := `# Loopback entries
127.0.0.1 localhost mybox.local # inline comment
::1 ipv6-localhost

10.0.0.5 internal.api
`
	if err := os.WriteFile(hostsFile, []byte(hostsContent), 0o600); err != nil {
		t.Fatalf("WriteFile(hosts) error = %v", err)
	}

	t.Run("linux ss output and hosts parsing", func(t *testing.T) {
		nc := &NetworkCollector{
			goos:      "linux",
			hostsPath: hostsFile,
			runCommand: func(name string, _ ...string) ([]byte, error) {
				if name == "ss" {
					return []byte("State  Recv-Q Send-Q Local Address:Port Peer Address:Port\nLISTEN 0 128 0.0.0.0:22 0.0.0.0:*\nLISTEN 0 128 [::]:22 [::]:*\nLISTEN 0 4096 127.0.0.1:5432 0.0.0.0:*\n"), nil
				}
				return nil, errors.New("unexpected")
			},
		}
		snap := snapshot.New()
		if err := nc.Collect(snap); err != nil {
			t.Fatalf("Collect() error = %v", err)
		}

		wantHosts := map[string]string{
			"localhost":      "127.0.0.1",
			"mybox.local":    "127.0.0.1",
			"ipv6-localhost": "::1",
			"internal.api":   "10.0.0.5",
		}
		if !reflect.DeepEqual(snap.Network.Hosts, wantHosts) {
			t.Errorf("Hosts = %+v, want %+v", snap.Network.Hosts, wantHosts)
		}
		wantPorts := []int{22, 5432}
		if !reflect.DeepEqual(snap.Network.ListeningPorts, wantPorts) {
			t.Errorf("ListeningPorts = %v, want %v", snap.Network.ListeningPorts, wantPorts)
		}
	})

	t.Run("linux netstat fallback", func(t *testing.T) {
		nc := &NetworkCollector{
			goos:      "linux",
			hostsPath: filepath.Join(dir, "missing-hosts"),
			runCommand: func(name string, _ ...string) ([]byte, error) {
				if name == "ss" {
					return nil, errors.New("ss not installed")
				}
				if name == "netstat" {
					return []byte("tcp 0 0 0.0.0.0:8080 0.0.0.0:* LISTEN 100/app\n"), nil
				}
				return nil, errors.New("unexpected")
			},
		}
		snap := snapshot.New()
		if err := nc.Collect(snap); err != nil {
			t.Fatalf("Collect() error = %v", err)
		}
		if !reflect.DeepEqual(snap.Network.ListeningPorts, []int{8080}) {
			t.Errorf("ListeningPorts = %v, want [8080]", snap.Network.ListeningPorts)
		}
	})

	t.Run("linux both ss and netstat unavailable", func(t *testing.T) {
		nc := &NetworkCollector{
			goos:      "linux",
			hostsPath: filepath.Join(dir, "missing-hosts"),
			runCommand: func(_ string, _ ...string) ([]byte, error) {
				return nil, errors.New("not found")
			},
		}
		snap := snapshot.New()
		if err := nc.Collect(snap); err != nil {
			t.Fatalf("Collect() error = %v", err)
		}
		if len(snap.Network.ListeningPorts) != 0 {
			t.Errorf("expected no ports, got %v", snap.Network.ListeningPorts)
		}
	})

	t.Run("darwin lsof output and error fallback", func(t *testing.T) {
		nc := &NetworkCollector{
			goos:      "darwin",
			hostsPath: filepath.Join(dir, "missing-hosts"),
			runCommand: func(name string, _ ...string) ([]byte, error) {
				if name == "lsof" {
					return []byte("COMMAND PID USER FD TYPE DEVICE SIZE/OFF NODE NAME\nnode 123 user 22u IPv4 0x1 0t0 TCP *:3000 (LISTEN)\nnode 123 user 23u IPv6 0x2 0t0 TCP *:3000 (LISTEN)\npostgres 456 user 5u IPv4 0x3 0t0 TCP 127.0.0.1:5432 (LISTEN)\n"), nil
				}
				return nil, errors.New("unexpected")
			},
		}
		snap := snapshot.New()
		if err := nc.Collect(snap); err != nil {
			t.Fatalf("Collect() error = %v", err)
		}
		if !reflect.DeepEqual(snap.Network.ListeningPorts, []int{3000, 5432}) {
			t.Errorf("ListeningPorts = %v, want [3000 5432]", snap.Network.ListeningPorts)
		}

		ncFail := &NetworkCollector{
			goos:      "darwin",
			hostsPath: filepath.Join(dir, "missing-hosts"),
			runCommand: func(_ string, _ ...string) ([]byte, error) {
				return nil, errors.New("lsof failed")
			},
		}
		snapFail := snapshot.New()
		if err := ncFail.Collect(snapFail); err != nil {
			t.Fatalf("Collect() error = %v", err)
		}
		if len(snapFail.Network.ListeningPorts) != 0 {
			t.Errorf("expected empty ports on lsof failure, got %v", snapFail.Network.ListeningPorts)
		}
	})

	t.Run("windows returns empty ports", func(t *testing.T) {
		nc := &NetworkCollector{
			goos:      "windows",
			hostsPath: filepath.Join(dir, "missing-hosts"),
		}
		snap := snapshot.New()
		if err := nc.Collect(snap); err != nil {
			t.Fatalf("Collect() error = %v", err)
		}
		if len(snap.Network.ListeningPorts) != 0 {
			t.Errorf("expected empty ports on windows, got %v", snap.Network.ListeningPorts)
		}
	})
}

func TestPackageCollector_Collect(t *testing.T) {
	t.Run("empty package list is no-op", func(t *testing.T) {
		snap := snapshot.New()
		pc := &PackageCollector{}
		if err := pc.Collect(snap); err != nil {
			t.Fatalf("Collect() error = %v", err)
		}
		if snap.Packages != nil {
			t.Errorf("expected nil Packages, got %+v", snap.Packages)
		}
	})

	t.Run("no supported package manager detected", func(t *testing.T) {
		snap := snapshot.New()
		pc := &PackageCollector{
			PackageNames: []string{"git"},
			goos:         "windows",
		}
		if err := pc.Collect(snap); err != nil {
			t.Fatalf("Collect() error = %v", err)
		}
		if snap.Packages != nil {
			t.Errorf("expected nil Packages when no manager detected, got %+v", snap.Packages)
		}
	})

	t.Run("darwin homebrew packages", func(t *testing.T) {
		snap := snapshot.New()
		pc := &PackageCollector{
			PackageNames: []string{"git", "jq", "missing-pkg"},
			goos:         "darwin",
			lookPath: func(file string) (string, error) {
				if file == "brew" {
					return "/opt/homebrew/bin/brew", nil
				}
				return "", errors.New("not found")
			},
			runCommand: func(_ string, args ...string) ([]byte, error) {
				pkg := args[len(args)-1]
				switch pkg {
				case "git":
					return []byte("git 2.46.0\n"), nil
				case "jq":
					return []byte("\n"), nil
				default:
					return nil, errors.New("not installed")
				}
			},
		}

		if err := pc.Collect(snap); err != nil {
			t.Fatalf("Collect() error = %v", err)
		}
		if snap.Packages == nil || snap.Packages.Manager != "brew" {
			t.Fatalf("unexpected Packages header: %+v", snap.Packages)
		}
		if snap.Packages.Items["git"] != "2.46.0" {
			t.Errorf("git version = %q, want 2.46.0", snap.Packages.Items["git"])
		}
		if snap.Packages.Items["jq"] != "installed" {
			t.Errorf("jq version = %q, want installed", snap.Packages.Items["jq"])
		}
		if _, ok := snap.Packages.Items["missing-pkg"]; ok {
			t.Error("missing-pkg should not be present")
		}
	})

	t.Run("linux apt, dnf, and yum detection", func(t *testing.T) {
		managers := []struct {
			binary      string
			wantManager string
			queryCmd    string
		}{
			{binary: "apt-get", wantManager: "apt", queryCmd: "dpkg-query"},
			{binary: "dnf", wantManager: "dnf", queryCmd: "rpm"},
			{binary: "yum", wantManager: "yum", queryCmd: "rpm"},
		}

		for _, tc := range managers {
			t.Run(tc.wantManager, func(t *testing.T) {
				snap := snapshot.New()
				pc := &PackageCollector{
					PackageNames: []string{"curl"},
					goos:         "linux",
					lookPath: func(file string) (string, error) {
						if file == tc.binary {
							return "/usr/bin/" + file, nil
						}
						return "", errors.New("not found")
					},
					runCommand: func(name string, _ ...string) ([]byte, error) {
						if name != tc.queryCmd {
							t.Errorf("query command = %q, want %q", name, tc.queryCmd)
						}
						return []byte("8.5.0\n"), nil
					},
				}

				if err := pc.Collect(snap); err != nil {
					t.Fatalf("Collect() error = %v", err)
				}
				if snap.Packages == nil || snap.Packages.Manager != tc.wantManager {
					t.Fatalf("Manager = %+v, want %q", snap.Packages, tc.wantManager)
				}
				if snap.Packages.Items["curl"] != "8.5.0" {
					t.Errorf("curl version = %q, want 8.5.0", snap.Packages.Items["curl"])
				}
			})
		}
	})

	t.Run("linux alpine apk detection", func(t *testing.T) {
		snap := snapshot.New()
		pc := &PackageCollector{
			PackageNames: []string{"musl", "missing"},
			goos:         "linux",
			lookPath: func(file string) (string, error) {
				if file == "apk" {
					return "/sbin/apk", nil
				}
				return "", errors.New("not found")
			},
			runCommand: func(_ string, args ...string) ([]byte, error) {
				pkg := args[len(args)-1]
				if pkg != "musl" {
					return nil, errors.New("not installed")
				}
				if len(args) >= 2 && args[0] == "info" {
					return []byte("musl\n"), nil
				}
				return []byte("musl-utils-1.2.5-r12 x86_64 {musl} [installed]\nmusl-1.2.5-r12 x86_64 {musl} [installed]\n"), nil
			},
		}

		if err := pc.Collect(snap); err != nil {
			t.Fatalf("Collect() error = %v", err)
		}
		if snap.Packages == nil || snap.Packages.Manager != "apk" {
			t.Fatalf("Manager = %+v, want apk", snap.Packages)
		}
		if snap.Packages.Items["musl"] != "1.2.5-r12" {
			t.Errorf("musl version = %q, want 1.2.5-r12", snap.Packages.Items["musl"])
		}
		if _, ok := snap.Packages.Items["missing"]; ok {
			t.Error("missing should not be present")
		}
	})
}
