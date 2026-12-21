package collector

import (
	"os/exec"
	"runtime"
	"strings"
	"sync"

	"github.com/GBerghoff/envdiff/internal/snapshot"
)

// PackageCollector gathers versions of requested system packages.
type PackageCollector struct {
	PackageNames []string
	goos         string
	lookPath     func(file string) (string, error)
	runCommand   func(name string, args ...string) ([]byte, error)
}

// Collect populates snap with installed versions of the configured packages.
func (c *PackageCollector) Collect(snap *snapshot.Snapshot) error {
	if len(c.PackageNames) == 0 {
		return nil
	}

	manager := c.detectManager()
	if manager == "" {
		return nil
	}

	snap.Packages = &snapshot.PackageInfo{
		Manager: manager,
		Items:   make(map[string]string),
	}

	var wg sync.WaitGroup
	var mu sync.Mutex

	for _, name := range c.PackageNames {
		wg.Add(1)
		go func(pkgName string) {
			defer wg.Done()
			version := c.checkPackage(manager, pkgName)
			if version != "" {
				mu.Lock()
				snap.Packages.Items[pkgName] = version
				mu.Unlock()
			}
		}(name)
	}

	wg.Wait()
	return nil
}

func (c *PackageCollector) targetGOOS() string {
	if c.goos != "" {
		return c.goos
	}
	return runtime.GOOS
}

func (c *PackageCollector) hasBinary(file string) bool {
	if c.lookPath != nil {
		_, err := c.lookPath(file)
		return err == nil
	}
	_, err := exec.LookPath(file)
	return err == nil
}

func (c *PackageCollector) execOutput(name string, args ...string) ([]byte, error) {
	if c.runCommand != nil {
		return c.runCommand(name, args...)
	}
	return defaultRunCommand(name, args...)
}

func (c *PackageCollector) detectManager() string {
	switch c.targetGOOS() {
	case "darwin":
		if c.hasBinary("brew") {
			return "brew"
		}
	case "linux":
		if c.hasBinary("apt-get") {
			return "apt"
		}
		if c.hasBinary("dnf") {
			return "dnf"
		}
		if c.hasBinary("yum") {
			return "yum"
		}
		if c.hasBinary("apk") {
			return "apk"
		}
	}
	return ""
}

func (c *PackageCollector) checkPackage(manager, name string) string {
	var out []byte
	var err error

	switch manager {
	case "brew":
		out, err = c.execOutput("brew", "list", "--versions", name)
	case "apt":
		out, err = c.execOutput("dpkg-query", "-W", "-f=${Version}", name)
	case "dnf", "yum":
		out, err = c.execOutput("rpm", "-q", "--queryformat", "%{VERSION}", name)
	case "apk":
		if _, err = c.execOutput("apk", "info", "-e", name); err != nil {
			return ""
		}
		out, err = c.execOutput("apk", "list", "-I", name)
	default:
		return ""
	}

	if err != nil {
		return ""
	}

	version := strings.TrimSpace(string(out))
	if manager == "apk" {
		return parseAPKVersion(version, name)
	}
	if manager == "brew" && version != "" {
		parts := strings.Fields(version)
		if len(parts) >= 2 {
			version = parts[1]
		}
	}

	if version == "" {
		return "installed"
	}

	return version
}

func parseAPKVersion(output, pkgName string) string {
	prefix := pkgName + "-"
	for _, line := range strings.Split(output, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 || !strings.HasPrefix(fields[0], prefix) {
			continue
		}
		rest := strings.TrimPrefix(fields[0], prefix)
		if len(rest) > 0 && rest[0] >= '0' && rest[0] <= '9' {
			return rest
		}
	}
	return "installed"
}
