package webui

// Token-contrast test (WebUI/UX review follow-ups 2026-11-28, item 2,
// report §f4): parses the @theme table and the four label-voice classes
// out of theme.css and asserts every text/background pair they render
// clears WCAG AA (4.5:1). The UX report's contrast numbers were computed
// by hand ("gray-400-on-gray-50 ≈ 2.4:1") and unmeasured; this test pins
// the arithmetic so a token tweak that regresses a pair fails the unit
// gate before any browser has to measure it. The rendered-pixels half of
// the contrast story is axe's color-contrast rule in a11y_test.go.

import (
	"fmt"
	"math"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// themeCSSPath is the design source of truth (compiled into app.css by
// scripts/build-webui-css.sh; the commit-tracked app.css must match).
const themeCSSPath = "theme.css" // package-relative: the test binary runs with cwd = internal/webui

var (
	themeTokenRe = regexp.MustCompile(`--color-([a-z0-9-]+):\s*(#[0-9a-fA-F]{6})\s*;`)
	themeRuleRe  = regexp.MustCompile(`(?s)([^{}]+)\{([^{}]*)\}`)
	themeFgRe    = regexp.MustCompile(`(?m)^\s*color\s*:\s*var\(--color-([a-z0-9-]+)\)`)
)

// themeTokens parses the hex token table from the @theme block.
func themeTokens(t *testing.T, css string) map[string]string {
	t.Helper()

	tokens := make(map[string]string, 64)
	for _, m := range themeTokenRe.FindAllStringSubmatch(css, -1) {
		tokens[m[1]] = m[2]
	}

	if len(tokens) == 0 {
		t.Fatalf("no --color-* hex tokens parsed from %s — the parser or the file drifted", themeCSSPath)
	}

	return tokens
}

// selectorTargetsClass reports whether the selector targets exactly this
// class — the occurrence must sit on a selector-list boundary, not inside
// a compound modifier: `.tq-label` matches the label-voice group rule but
// must NOT match `.tq-label.accent-warn` (a two-class rule that beats the
// group in the cascade and only styles warn-labeled elements).
func selectorTargetsClass(sel, class string) bool {
	for start := 0; ; {
		i := indexOfFrom(sel, class, start)
		if i < 0 {
			return false
		}

		end := i + len(class)

		afterOK := end >= len(sel)
		if !afterOK {
			switch sel[end] {
			case ' ', '\n', '\t', ',', '{', ')':
				afterOK = true
			}
		}

		beforeOK := true

		if i > 0 {
			switch sel[i-1] {
			case ' ', '\n', '\t', ',', '(', '>':
			default:
				beforeOK = false
			}
		}

		if beforeOK && afterOK {
			return true
		}

		start = i + 1
	}
}

// indexOfFrom is strings.Index starting at from.
func indexOfFrom(s, sub string, from int) int {
	if from > len(s) {
		return -1
	}

	if i := strings.Index(s[from:], sub); i >= 0 {
		return from + i
	}

	return -1
}

// themeClassColor returns the effective text color token of one class in
// one theme mode. Rules cascade in file order and the LAST matching
// `color:` declaration wins — mirroring how the browser resolves the
// equal-specificity group retunes in theme.css (the early .tq-kicker rule
// sets gray-400, the later label-voice group overrides it).
func themeClassColor(t *testing.T, css string, tokens map[string]string, class string, dark bool) string {
	t.Helper()

	darkSelRe := regexp.MustCompile(`(^|[\s,])\.dark[\s.{>:]`)

	found := ""

	for _, m := range themeRuleRe.FindAllStringSubmatch(css, -1) {
		sel, body := m[1], m[2]

		if dark != darkSelRe.MatchString(sel) {
			continue
		}

		if !selectorTargetsClass(sel, class) {
			continue
		}

		for _, c := range themeFgRe.FindAllStringSubmatch(body, -1) {
			found = c[1]
		}
	}

	if found == "" {
		t.Fatalf("no text color declaration found for %s (dark=%v) in %s", class, dark, themeCSSPath)
	}

	hex, ok := tokens[found]
	if !ok {
		t.Fatalf("%s (dark=%v) references --color-%s which is not a hex token in %s", class, dark, found, themeCSSPath)
	}

	return hex
}

// wcagLuminance is the WCAG 2.x relative luminance of a #rrggbb color.
func wcagLuminance(hex string) (float64, error) {
	if len(hex) != 7 || hex[0] != '#' {
		return 0, fmt.Errorf("not a #rrggbb color: %q", hex)
	}

	chans := make([]float64, 3)
	for i := range chans {
		v, err := strconv.ParseUint(hex[1+i*2:3+i*2], 16, 8)
		if err != nil {
			return 0, fmt.Errorf("bad channel in %q: %w", hex, err)
		}

		c := float64(v) / 255
		if c <= 0.04045 {
			c /= 12.92
		} else {
			c = math.Pow((c+0.055)/1.055, 2.4)
		}

		chans[i] = c
	}

	return 0.2126*chans[0] + 0.7152*chans[1] + 0.0722*chans[2], nil
}

// wcagContrast is the WCAG contrast ratio between two hex colors.
func wcagContrast(t *testing.T, fg, bg string) float64 {
	t.Helper()

	l1, err := wcagLuminance(fg)
	if err != nil {
		t.Fatalf("fg: %v", err)
	}

	l2, err := wcagLuminance(bg)
	if err != nil {
		t.Fatalf("bg: %v", err)
	}

	lighter, darker := max(l1, l2), min(l1, l2)

	return (lighter + 0.05) / (darker + 0.05)
}

// themeGrounds are the real surfaces the label voices render on: the
// gray-50 page ground (components.go BodyClass bg-gray-50), the white
// .tq-panel surface, and their dark counterparts.
var themeGrounds = []struct {
	name     string
	token    string // "" = tailwind's --color-white, never retuned here
	dark     bool
	fallback string
}{
	{name: "light page ground", token: "gray-50", dark: false},
	{name: "light panel ground", token: "", dark: false, fallback: "#ffffff"},
	{name: "dark panel ground", token: "gray-900", dark: true},
	{name: "dark page ground", token: "gray-950", dark: true},
}

// TestTokenContrastLabelVoices asserts the §f4 class set against every
// ground: each pair must clear AA small-text (4.5:1).
func TestTokenContrastLabelVoices(t *testing.T) {
	raw, err := os.ReadFile(themeCSSPath)
	if err != nil {
		t.Fatalf("read %s: %v", themeCSSPath, err)
	}

	css := string(raw)
	tokens := themeTokens(t, css)

	for _, class := range []string{".tq-label", ".tq-kicker", ".tq-settled-counts", ".tq-feed-chip"} {
		for _, g := range themeGrounds {
			fg := themeClassColor(t, css, tokens, class, g.dark)

			bg := g.fallback
			if g.token != "" {
				hex, ok := tokens[g.token]
				if !ok {
					t.Fatalf("ground token %s missing from %s", g.token, themeCSSPath)
				}

				bg = hex
			}

			ratio := wcagContrast(t, fg, bg)
			if ratio < 4.5 {
				t.Errorf("%s %s on %s (%s) = %.2f:1 — below AA 4.5:1", class, fg, bg, g.name, ratio)
			} else {
				t.Logf("%s on %s = %.2f:1", class, g.name, ratio)
			}
		}
	}
}

// TestTokenContrastAccentDanger pins the one accent label on the page
// ground: the DLQ heading's danger voice must keep AA on gray-50 (the
// red-600 → red-700 retune is what the axe gate demanded).
func TestTokenContrastAccentDanger(t *testing.T) {
	raw, err := os.ReadFile(themeCSSPath)
	if err != nil {
		t.Fatalf("read %s: %v", themeCSSPath, err)
	}

	css := string(raw)
	tokens := themeTokens(t, css)

	fg := themeClassColor(t, css, tokens, ".tq-label.accent-danger", false)

	ratio := wcagContrast(t, fg, tokens["gray-50"])
	if ratio < 4.5 {
		t.Errorf("accent-danger %s on gray-50 = %.2f:1 — below AA 4.5:1", fg, ratio)
	} else {
		t.Logf("accent-danger on gray-50 = %.2f:1", ratio)
	}
}
