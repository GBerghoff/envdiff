package collector

import (
	"bufio"
	"os"
	"regexp"
	"runtime"
	"strconv"
	"strings"

	"github.com/GBerghoff/envdiff/internal/snapshot"
)

// NetworkCollector gathers host mappings and listening TCP ports.
type NetworkCollector struct {
	goos       string
	hostsPath  string
	runCommand func(name string, args ...string) ([]byte, error)
}

// Collect populates snap with network host mappings and listening ports.
func (c *NetworkCollector) Collect(snap *snapshot.Snapshot) error {
	snap.Network = &snapshot.NetworkInfo{
		Hosts:          c.getHosts(),
		ListeningPorts: c.getListeningPorts(),
	}
	return nil
}

func (c *NetworkCollector) targetGOOS() string {
	if c.goos != "" {
		return c.goos
	}
	return runtime.GOOS
}

func (c *NetworkCollector) execOutput(name string, args ...string) ([]byte, error) {
	if c.runCommand != nil {
		return c.runCommand(name, args...)
	}
	return defaultRunCommand(name, args...)
}

func (c *NetworkCollector) getHosts() map[string]string {
	hosts := make(map[string]string)

	path := c.hostsPath
	if path == "" {
		path = "/etc/hosts"
	}

	file, err := os.Open(path)
	if err != nil {
		return hosts
	}
	defer func() { _ = file.Close() }()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		fields := strings.Fields(line)
		if len(fields) >= 2 {
			ip := fields[0]
			for _, hostname := range fields[1:] {
				if strings.HasPrefix(hostname, "#") {
					break
				}
				hosts[hostname] = ip
			}
		}
	}

	return hosts
}

func (c *NetworkCollector) getListeningPorts() []int {
	switch c.targetGOOS() {
	case "linux":
		return c.getLinuxListeningPorts()
	case "darwin":
		return c.getMacListeningPorts()
	default:
		return []int{}
	}
}

func (c *NetworkCollector) getLinuxListeningPorts() []int {
	var ports []int

	// Try ss first, fall back to netstat.
	out, err := c.execOutput("ss", "-tlnp")
	if err != nil {
		out, err = c.execOutput("netstat", "-tlnp")
		if err != nil {
			return ports
		}
	}

	// ss format: "LISTEN  0  128  0.0.0.0:22  ..."
	// netstat format: "tcp  0  0  0.0.0.0:22  0.0.0.0:*  LISTEN  ..."
	portRE := regexp.MustCompile(`:(\d+)\s`)

	seen := make(map[int]bool)
	for _, match := range portRE.FindAllStringSubmatch(string(out), -1) {
		if len(match) >= 2 {
			port, err := strconv.Atoi(match[1])
			if err == nil && !seen[port] {
				ports = append(ports, port)
				seen[port] = true
			}
		}
	}

	return ports
}

func (c *NetworkCollector) getMacListeningPorts() []int {
	var ports []int

	out, err := c.execOutput("lsof", "-iTCP", "-sTCP:LISTEN", "-nP")
	if err != nil {
		return ports
	}

	// lsof format: "node    12345  user  ...  TCP *:3000 (LISTEN)"
	portRE := regexp.MustCompile(`:(\d+)\s+\(LISTEN\)`)

	seen := make(map[int]bool)
	for _, match := range portRE.FindAllStringSubmatch(string(out), -1) {
		if len(match) >= 2 {
			port, err := strconv.Atoi(match[1])
			if err == nil && !seen[port] {
				ports = append(ports, port)
				seen[port] = true
			}
		}
	}

	return ports
}
