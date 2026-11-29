package webui

// Fact-tone contrast test (WebUI/UX review follow-ups 2026-11-28, item 2
// residue): the seeded a11y journal never exercises warning/success fact
// types, so axe's color-contrast rule has not measured every
// factToneClass tone. This test computes the WCAG ratios directly from
// the theme.css token table and fails any tone under AA (4.5:1) on its
// real surface — the feed pane is bg-white in light and bg-gray-900 in
// dark (fragments.templ journal-scroll). The hex pins live in the @theme
// table (the red-ramp precedent); a token tweak that regresses a pair
// fails this unit gate before any browser has to measure it. The dark
// tones are asserted on the same bar even though the item scoped the
// retune to light: they measured compliant as shipped, and pinning both
// keeps a future ramp change honest in both schemes.

import (
	"os"
	"testing"

	"github.com/larsartmann/templ-components/display"
)

// factToneTable pins every factToneClass branch with the exact class pair
// the code must ship, so the table and factToneClass cannot drift apart:
// lightHexToken resolves against the @theme table onto the light pane
// (white, Tailwind's own --color-white), darkHexToken onto gray-900.
var factToneTable = []struct {
	tone         display.ScrollbackTone
	lightClasses string
	darkClasses  string
	lightToken   string
	darkToken    string
}{
	{display.ScrollbackToneInfo, "text-blue-700", "dark:text-blue-400", "blue-700", "blue-400"},
	{display.ScrollbackToneSuccess, "text-green-700", "dark:text-green-400", "green-700", "green-400"},
	{display.ScrollbackToneWarning, "text-amber-700", "dark:text-amber-400", "amber-700", "amber-400"},
	{display.ScrollbackToneDanger, "text-red-600", "dark:text-red-400", "red-600", "red-400"},
	{display.ScrollbackToneNeutral, "text-gray-500", "dark:text-gray-400", "gray-500", "gray-400"},
}

// TestFactToneContrast asserts every factToneClass tone clears WCAG AA
// (4.5:1) on the feed pane in both color schemes, and that the class
// pairs in factToneClass match this table exactly.
func TestFactToneContrast(t *testing.T) {
	raw, err := os.ReadFile(themeCSSPath)
	if err != nil {
		t.Fatalf("read %s: %v", themeCSSPath, err)
	}

	tokens := themeTokens(t, string(raw))

	const (
		lightGround = "#ffffff" // journal-scroll bg-white
		threshold   = 4.5
	)

	darkGround, ok := tokens["gray-900"]
	if !ok {
		t.Fatalf("gray-900 token missing from %s — the dark pane ground is unpinned", themeCSSPath)
	}

	for _, tt := range factToneTable {
		want := tt.lightClasses + " " + tt.darkClasses
		if got := factToneClass(tt.tone); got != want {
			t.Errorf("factToneClass(%s) = %q, want %q — update factToneTable with it", tt.tone, got, want)

			continue
		}

		lightHex := tokens[tt.lightToken]
		darkHex := tokens[tt.darkToken]
		if lightHex == "" || darkHex == "" {
			t.Errorf("tone %s: token %s/%s not pinned as hex in %s @theme", tt.tone, tt.lightToken, tt.darkToken, themeCSSPath)

			continue
		}

		light := wcagContrast(t, lightHex, lightGround)
		if light < threshold {
			t.Errorf("tone %s light: %s on %s = %.2f:1, below WCAG AA %.1f:1", tt.tone, lightHex, lightGround, light, threshold)
		}

		dark := wcagContrast(t, darkHex, darkGround)
		if dark < threshold {
			t.Errorf("tone %s dark: %s on %s = %.2f:1, below WCAG AA %.1f:1", tt.tone, darkHex, darkGround, dark, threshold)
		}

		if light >= threshold && dark >= threshold {
			t.Logf("tone %s: light %s %.2f:1, dark %s %.2f:1 — both AA", tt.tone, lightHex, light, darkHex, dark)
		}
	}
}
