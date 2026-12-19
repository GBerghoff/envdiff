package collector

import (
	"os"
	"strings"

	"github.com/GBerghoff/envdiff/internal/secrets"
	"github.com/GBerghoff/envdiff/internal/snapshot"
)

// EnvCollector gathers environment variables from the current process.
type EnvCollector struct {
	Redact bool
}

// Collect populates snap with environment variables, redacting secrets when Redact is true.
func (c *EnvCollector) Collect(snap *snapshot.Snapshot) error {
	env := make(map[string]string)

	for _, e := range os.Environ() {
		parts := strings.SplitN(e, "=", 2)
		if len(parts) == 2 {
			env[parts[0]] = parts[1]
		}
	}

	if c.Redact {
		snap.Env = secrets.RedactEnv(env)
	} else {
		snap.Env = env
	}

	return nil
}
