// Package collector gathers environment data from the local system.
// Each collector is independent and failures are isolated to allow partial snapshots.
package collector

import (
	"os/exec"

	"github.com/GBerghoff/envdiff/internal/snapshot"
)

// Collector gathers a category of environment data into a snapshot.
type Collector interface {
	Collect(snap *snapshot.Snapshot) error
}

func defaultRunCommand(name string, args ...string) ([]byte, error) {
	return exec.Command(name, args...).Output()
}

// CollectAll runs all local collectors and populates snap.
func CollectAll(snap *snapshot.Snapshot, redact bool, customRuntimes []RuntimeDefinition, packageNames []string) error {
	runCollectors(snap, []Collector{
		&SystemCollector{},
		&RuntimeCollector{Definitions: customRuntimes},
		&EnvCollector{Redact: redact},
		&NetworkCollector{},
		&PackageCollector{PackageNames: packageNames},
	})
	return nil
}

func runCollectors(snap *snapshot.Snapshot, collectors []Collector) {
	for _, c := range collectors {
		if err := c.Collect(snap); err != nil {
			// Continue with remaining collectors so partial snapshots succeed.
			continue
		}
	}
}
