// Package ui provides shared UI constants and styles for CLI rendering.
package ui

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
)

// ANSI 256-color palette codes used across terminal renderers.
const (
	// ColorPrimary styles application titles and primary accents.
	ColorPrimary = "99"
	// ColorSecondary styles section headers, muted labels, and redacted placeholders.
	ColorSecondary = "241"
	// ColorPass styles passing checks and matching fields.
	ColorPass = "42"
	// ColorFail styles failed checks and differing fields.
	ColorFail = "196"
	// ColorWarn styles warning indicators.
	ColorWarn = "214"
	// ColorValue styles field and version values.
	ColorValue = "250"
	// ColorDivider styles horizontal rule dividers.
	ColorDivider = "238"
)

// Layout widths shared by terminal renderers.
const (
	// DefaultKeyWidth is the column width used for aligned field names.
	DefaultKeyWidth = 20
	// DefaultDividerWidth is the character width of summary dividers.
	DefaultDividerWidth = 40
)

// Styles groups shared terminal styles for CLI output.
type Styles struct {
	Title   lipgloss.Style
	Header  lipgloss.Style
	Pass    lipgloss.Style
	Fail    lipgloss.Style
	Warn    lipgloss.Style
	Key     lipgloss.Style
	Value   lipgloss.Style
	Dim     lipgloss.Style
	Divider lipgloss.Style
}

// DefaultStyles returns the standard terminal style set for CLI output.
func DefaultStyles() Styles {
	return Styles{
		Title:   lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(ColorPrimary)),
		Header:  lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(ColorSecondary)).MarginTop(1),
		Pass:    lipgloss.NewStyle().Foreground(lipgloss.Color(ColorPass)),
		Fail:    lipgloss.NewStyle().Foreground(lipgloss.Color(ColorFail)),
		Warn:    lipgloss.NewStyle().Foreground(lipgloss.Color(ColorWarn)),
		Key:     lipgloss.NewStyle(),
		Value:   lipgloss.NewStyle().Foreground(lipgloss.Color(ColorValue)),
		Dim:     lipgloss.NewStyle().Foreground(lipgloss.Color(ColorSecondary)),
		Divider: lipgloss.NewStyle().Foreground(lipgloss.Color(ColorDivider)),
	}
}

// FormatKey right-pads short field names to DefaultKeyWidth without wrapping longer identifiers.
func (s Styles) FormatKey(name string) string {
	if len(name) < DefaultKeyWidth {
		return s.Key.Render(fmt.Sprintf("%-*s", DefaultKeyWidth, name))
	}
	return s.Key.Render(name)
}

// RenderDivider renders a horizontal divider line of the given character width.
// If width is zero or negative, DefaultDividerWidth is used.
func RenderDivider(width int) string {
	if width <= 0 {
		width = DefaultDividerWidth
	}
	return DefaultStyles().Divider.Render(strings.Repeat("─", width))
}
