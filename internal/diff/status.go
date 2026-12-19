package diff

// FieldStatus represents the comparison status of a field.
type FieldStatus string

// Field status constants for diff comparisons.
const (
	// StatusEqual indicates all compared nodes share the same field value.
	StatusEqual FieldStatus = "equal"
	// StatusDifferent indicates at least one node differs for the field.
	StatusDifferent FieldStatus = "different"
	// StatusRedacted indicates the field contains redacted secret values.
	StatusRedacted FieldStatus = "redacted"
)
