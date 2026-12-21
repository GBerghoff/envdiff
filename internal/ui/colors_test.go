package ui

import (
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
)

func TestColorConstants_ValidANSI256(t *testing.T) {
	colors := map[string]string{
		"ColorPrimary":   ColorPrimary,
		"ColorSecondary": ColorSecondary,
		"ColorPass":      ColorPass,
		"ColorFail":      ColorFail,
		"ColorWarn":      ColorWarn,
		"ColorValue":     ColorValue,
		"ColorDivider":   ColorDivider,
	}

	for name, code := range colors {
		t.Run(name, func(t *testing.T) {
			n, err := strconv.Atoi(code)
			if err != nil {
				t.Fatalf("%s = %q is not an integer ANSI 256 code: %v", name, code, err)
			}
			if n < 0 || n > 255 {
				t.Errorf("%s = %d, want value in [0, 255]", name, n)
			}
		})
	}
}

func TestDefaultStyles(t *testing.T) {
	s := DefaultStyles()

	samples := map[string]string{
		"Title":   s.Title.Render("envdiff"),
		"Header":  s.Header.Render("SYSTEM"),
		"Pass":    s.Pass.Render("✓"),
		"Fail":    s.Fail.Render("✗"),
		"Warn":    s.Warn.Render("⚠"),
		"Value":   s.Value.Render("1.22.0"),
		"Dim":     s.Dim.Render("muted"),
		"Divider": s.Divider.Render("───"),
	}

	for name, rendered := range samples {
		plain := strings.TrimSpace(ansi.Strip(rendered))
		if plain == "" {
			t.Errorf("%s rendered empty output", name)
		}
	}

	keyRendered := ansi.Strip(s.FormatKey("go"))
	if utf8.RuneCountInString(keyRendered) != DefaultKeyWidth {
		t.Errorf("FormatKey(short) width = %d, want %d", utf8.RuneCountInString(keyRendered), DefaultKeyWidth)
	}

	longKey := "WEBHOOK_SIGNING_SECRET"
	longRendered := ansi.Strip(s.FormatKey(longKey))
	if strings.Contains(longRendered, "\n") || longRendered != longKey {
		t.Errorf("FormatKey(long) = %q, want single-line %q", longRendered, longKey)
	}
}

func TestRenderDivider(t *testing.T) {
	tests := []struct {
		name      string
		width     int
		wantWidth int
	}{
		{name: "default width on zero", width: 0, wantWidth: DefaultDividerWidth},
		{name: "default width on negative", width: -5, wantWidth: DefaultDividerWidth},
		{name: "custom width", width: 12, wantWidth: 12},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			plain := ansi.Strip(RenderDivider(tt.width))
			if got := utf8.RuneCountInString(plain); got != tt.wantWidth {
				t.Errorf("RenderDivider(%d) rune count = %d, want %d", tt.width, got, tt.wantWidth)
			}
			if strings.Trim(plain, "─") != "" {
				t.Errorf("RenderDivider(%d) contained unexpected characters: %q", tt.width, plain)
			}
		})
	}
}
