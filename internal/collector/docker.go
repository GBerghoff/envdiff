package collector

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/GBerghoff/envdiff/internal/secrets"
	"github.com/GBerghoff/envdiff/internal/snapshot"
)

// DockerCommandRunner executes docker CLI commands. Extracted for testability.
type DockerCommandRunner interface {
	Run(ctx context.Context, args ...string) ([]byte, error)
}

type execDockerRunner struct{}

func (r *execDockerRunner) Run(ctx context.Context, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "docker", args...)
	return cmd.CombinedOutput()
}

// DockerCollector gathers environment data from a running Docker container.
type DockerCollector struct {
	Container   string
	Redact      bool
	Definitions []RuntimeDefinition
	Runner      DockerCommandRunner
	Timeout     time.Duration
}

type dockerInspectResult struct {
	Name   string `json:"Name"`
	Config struct {
		Hostname string   `json:"Hostname"`
		Env      []string `json:"Env"`
	} `json:"Config"`
	State struct {
		Status  string `json:"Status"`
		Running bool   `json:"Running"`
	} `json:"State"`
	Platform string `json:"Platform"`
}

// Collect populates snap with environment data from the target Docker container.
func (c *DockerCollector) Collect(snap *snapshot.Snapshot) error {
	if strings.TrimSpace(c.Container) == "" {
		return fmt.Errorf("docker container name or ID cannot be empty")
	}

	runner := c.Runner
	if runner == nil {
		runner = &execDockerRunner{}
	}

	timeout := c.Timeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}

	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	// 1. Inspect container metadata (also validates docker CLI + container existence).
	inspectOut, err := runner.Run(ctx, "inspect", c.Container)
	if err != nil {
		return fmt.Errorf("failed to inspect docker container %q: %w (%s)", c.Container, err, strings.TrimSpace(string(inspectOut)))
	}

	var inspected []dockerInspectResult
	if err := json.Unmarshal(inspectOut, &inspected); err != nil || len(inspected) == 0 {
		return fmt.Errorf("failed to parse docker inspect output for %q", c.Container)
	}
	meta := inspected[0]

	if !meta.State.Running {
		return fmt.Errorf("docker container %q is not running (status: %s)", c.Container, meta.State.Status)
	}

	snap.CollectedVia = "docker"
	if meta.Config.Hostname != "" {
		snap.Hostname = meta.Config.Hostname
		snap.System.Hostname = meta.Config.Hostname
	}
	if meta.Platform != "" {
		snap.System.OS = meta.Platform
	}

	// 2. Collect environment variables: prefer live `docker exec env`, fall back to Config.Env.
	envMap := parseEnvLines(meta.Config.Env)
	if envOut, err := runner.Run(ctx, "exec", c.Container, "env"); err == nil {
		if liveEnv := parseEnvLines(strings.Split(string(envOut), "\n")); len(liveEnv) > 0 {
			envMap = liveEnv
		}
	}
	if c.Redact {
		envMap = secrets.RedactEnv(envMap)
	}
	snap.Env = envMap

	// 3. Collect system info via sh (gracefully skipped on distroless containers without a shell).
	c.collectSystem(ctx, runner, snap)

	// 4. Collect runtimes in a single batched sh invocation.
	c.collectRuntimes(ctx, runner, snap)

	// 5. Collect /etc/hosts if readable.
	c.collectHosts(ctx, runner, snap)

	return nil
}

func (c *DockerCollector) collectSystem(ctx context.Context, runner DockerCommandRunner, snap *snapshot.Snapshot) {
	const script = `uname -s 2>/dev/null; echo "---SEP---"; uname -m 2>/dev/null; echo "---SEP---"; uname -r 2>/dev/null; echo "---SEP---"; nproc 2>/dev/null || echo 0; echo "---SEP---"; cat /etc/os-release 2>/dev/null`
	out, err := runner.Run(ctx, "exec", c.Container, "sh", "-c", script)
	if err != nil {
		return
	}

	parts := strings.Split(string(out), "---SEP---")
	if len(parts) < 5 {
		return
	}

	if osName := strings.ToLower(strings.TrimSpace(parts[0])); osName != "" {
		snap.System.OS = osName
	}
	if arch := normalizeArch(strings.TrimSpace(parts[1])); arch != "" {
		snap.System.Arch = arch
	}
	if kernel := strings.TrimSpace(parts[2]); kernel != "" {
		snap.System.Kernel = kernel
	}
	if cpus, err := strconv.Atoi(strings.TrimSpace(parts[3])); err == nil && cpus > 0 {
		snap.System.CPUCores = cpus
	}
	if osVer := parseOSReleasePrettyName(parts[4]); osVer != "" {
		snap.System.OSVersion = osVer
	}
}

func (c *DockerCollector) collectRuntimes(ctx context.Context, runner DockerCommandRunner, snap *snapshot.Snapshot) {
	defs := c.Definitions
	if len(defs) == 0 {
		defs = make([]RuntimeDefinition, 0, len(Registry))
		for _, def := range Registry {
			defs = append(defs, def)
		}
	}
	if len(defs) == 0 {
		return
	}

	const itemMarker = "===ENVDIFF_RT==="
	var sb strings.Builder
	for _, def := range defs {
		quotedCmd := shellQuote(def.Command)
		argParts := make([]string, 0, len(def.Args))
		for _, a := range def.Args {
			argParts = append(argParts, shellQuote(a))
		}
		cmdCall := quotedCmd
		if len(argParts) > 0 {
			cmdCall += " " + strings.Join(argParts, " ")
		}

		// Emit: marker + name + path + version output
		fmt.Fprintf(&sb,
			"p=$(command -v %s 2>/dev/null); if [ -n \"$p\" ]; then printf '%s%%s\\n%%s\\n' %s \"$p\"; %s 2>&1 || true; printf '\\n'; fi; ",
			quotedCmd, itemMarker, shellQuote(def.Name), cmdCall,
		)
	}

	out, err := runner.Run(ctx, "exec", c.Container, "sh", "-c", sb.String())
	if err != nil && len(out) == 0 {
		return
	}

	defByName := make(map[string]RuntimeDefinition, len(defs))
	for _, def := range defs {
		defByName[def.Name] = def
	}

	rc := &RuntimeCollector{}
	blocks := strings.Split(string(out), itemMarker)
	for _, block := range blocks[1:] {
		lines := strings.SplitN(block, "\n", 3)
		if len(lines) < 2 {
			continue
		}
		name := strings.TrimSpace(lines[0])
		path := strings.TrimSpace(lines[1])
		output := ""
		if len(lines) == 3 {
			output = lines[2]
		}

		def, ok := defByName[name]
		if !ok {
			continue
		}

		version := rc.extractVersion(output, def.VersionRE)
		if version == "" {
			version = "unknown"
		}
		snap.Runtime[name] = &snapshot.RuntimeInfo{
			Version: version,
			Path:    path,
		}
	}
}

func (c *DockerCollector) collectHosts(ctx context.Context, runner DockerCommandRunner, snap *snapshot.Snapshot) {
	out, err := runner.Run(ctx, "exec", c.Container, "cat", "/etc/hosts")
	if err != nil {
		return
	}

	hosts := make(map[string]string)
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		ip := fields[0]
		for _, host := range fields[1:] {
			if strings.HasPrefix(host, "#") {
				break
			}
			hosts[host] = ip
		}
	}

	if len(hosts) > 0 {
		if snap.Network == nil {
			snap.Network = &snapshot.NetworkInfo{}
		}
		snap.Network.Hosts = hosts
	}
}

func parseEnvLines(lines []string) map[string]string {
	env := make(map[string]string)
	for _, line := range lines {
		line = strings.TrimRight(line, "\r")
		if line == "" {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok || k == "" {
			continue
		}
		env[k] = v
	}
	return env
}

func normalizeArch(raw string) string {
	switch strings.ToLower(raw) {
	case "x86_64":
		return "amd64"
	case "aarch64":
		return "arm64"
	default:
		return raw
	}
}

func parseOSReleasePrettyName(content string) string {
	for _, line := range strings.Split(content, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "PRETTY_NAME=") {
			val := strings.TrimPrefix(line, "PRETTY_NAME=")
			return strings.Trim(val, `"'`)
		}
	}
	return ""
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
