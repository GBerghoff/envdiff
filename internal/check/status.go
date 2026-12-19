package check

// CheckStatus represents the result status of a requirement check.
type CheckStatus string

// Check status constants for validation results.
const (
	// StatusPass indicates a requirement was satisfied.
	StatusPass CheckStatus = "pass"
	// StatusFail indicates a requirement was not met.
	StatusFail CheckStatus = "fail"
	// StatusWarn indicates a constraint or version could not be evaluated.
	StatusWarn CheckStatus = "warn"
)
