package collector

import (
	"bufio"
	"math"
	"os"
	"runtime"
	"strconv"
	"strings"

	"github.com/GBerghoff/envdiff/internal/snapshot"
)

// SystemCollector gathers OS and hardware information.
type SystemCollector struct {
	goos          string
	osReleasePath string
	meminfoPath   string
	runCommand    func(name string, args ...string) ([]byte, error)
	windowsMemory func() int
}

// Collect populates snap with OS, kernel, CPU, and memory metadata.
func (c *SystemCollector) Collect(snap *snapshot.Snapshot) error {
	hostname, err := os.Hostname()
	if err != nil {
		hostname = "unknown"
	}
	snap.Hostname = hostname
	snap.System.Hostname = hostname
	snap.System.OS = c.targetGOOS()
	snap.System.Arch = runtime.GOARCH
	snap.System.CPUCores = runtime.NumCPU()
	snap.System.OSVersion = c.getOSVersion()
	snap.System.Kernel = c.getKernel()
	snap.System.MemoryGB = c.getMemoryGB()

	return nil
}

func (c *SystemCollector) targetGOOS() string {
	if c.goos != "" {
		return c.goos
	}
	return runtime.GOOS
}

func (c *SystemCollector) execOutput(name string, args ...string) ([]byte, error) {
	if c.runCommand != nil {
		return c.runCommand(name, args...)
	}
	return defaultRunCommand(name, args...)
}

func (c *SystemCollector) getOSVersion() string {
	switch c.targetGOOS() {
	case "linux":
		return c.getLinuxOSVersion()
	case "darwin":
		return c.getMacOSVersion()
	case "windows":
		return c.getWindowsVersion()
	default:
		return c.targetGOOS()
	}
}

func (c *SystemCollector) getLinuxOSVersion() string {
	path := c.osReleasePath
	if path == "" {
		path = "/etc/os-release"
	}
	file, err := os.Open(path)
	if err != nil {
		return "Linux"
	}
	defer func() { _ = file.Close() }()

	scanner := bufio.NewScanner(file)
	var prettyName string
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "PRETTY_NAME=") {
			prettyName = strings.Trim(strings.TrimPrefix(line, "PRETTY_NAME="), "\"")
			break
		}
	}
	if prettyName != "" {
		return prettyName
	}
	return "Linux"
}

func (c *SystemCollector) getMacOSVersion() string {
	out, err := c.execOutput("sw_vers", "-productVersion")
	if err != nil {
		return "macOS"
	}
	return "macOS " + strings.TrimSpace(string(out))
}

func (c *SystemCollector) getWindowsVersion() string {
	out, err := c.execOutput("cmd", "/c", "ver")
	if err != nil {
		return "Windows"
	}
	return strings.TrimSpace(string(out))
}

func (c *SystemCollector) getKernel() string {
	out, err := c.execOutput("uname", "-r")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func (c *SystemCollector) getMemoryGB() int {
	switch c.targetGOOS() {
	case "linux":
		return c.getLinuxMemory()
	case "darwin":
		return c.getMacMemory()
	case "windows":
		if c.windowsMemory != nil {
			return c.windowsMemory()
		}
		return getWindowsMemoryGB()
	default:
		return 0
	}
}

func (c *SystemCollector) getLinuxMemory() int {
	path := c.meminfoPath
	if path == "" {
		path = "/proc/meminfo"
	}
	file, err := os.Open(path)
	if err != nil {
		return 0
	}
	defer func() { _ = file.Close() }()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "MemTotal:") {
			// Format: "MemTotal:       16384000 kB"
			fields := strings.Fields(line)
			if len(fields) >= 2 {
				kb, err := strconv.ParseUint(fields[1], 10, 64)
				if err == nil {
					return bytesToGB(kb * 1024)
				}
			}
		}
	}
	return 0
}

func (c *SystemCollector) getMacMemory() int {
	out, err := c.execOutput("sysctl", "-n", "hw.memsize")
	if err != nil {
		return 0
	}
	totalBytes, err := strconv.ParseUint(strings.TrimSpace(string(out)), 10, 64)
	if err != nil {
		return 0
	}
	return bytesToGB(totalBytes)
}

func bytesToGB(totalBytes uint64) int {
	const bytesPerGB = 1024 * 1024 * 1024
	if totalBytes == 0 {
		return 0
	}
	gb := totalBytes / bytesPerGB
	if totalBytes%bytesPerGB >= bytesPerGB/2 {
		gb++
	}
	if gb == 0 {
		return 1
	}
	if gb > math.MaxInt {
		return math.MaxInt
	}
	return int(gb)
}
