package webui

// Fact-tone contrast test (WebUI/UX review follow-ups 2026-11-28, item 2
// residue): the seeded a11y journal never exercised warning/success fact
// types, so axe's color-contrast rule had not measured every
// factToneClass tone. TestFactToneContrast computes the WCAG ratios
// directly from the theme.css token table and fails any tone under AA
// (4.5:1) on its real surface — the feed pane is bg-white in light and
// bg-gray-900 in dark (fragments.templ journal-scroll); the seed grows
// the two fact types 2026-11-29 (renderbudget_test.go) so axe measures
// the retuned tones on the page too. The hex pins live in the @theme
// table (the red-ramp precedent); a token tweak that regresses a pair
// fails this unit gate before any browser has to measure it. The dark
// tones are asserted on the same bar even though the item scoped the
// retune to light: they measured compliant as shipped, and pinning both
// keeps a future ramp change honest in both schemes.
//
// Library Scrollback audit (2026-11-29, TODO row 2272): the row's
// premise — scrollbackToneClass shipping green-600/amber-600 — is STALE
// at the pinned templ-components v1.27.0: its tone lookup already emits
// text-green-700 / text-amber-700 (the same retuned ramp factToneClass
// uses, 5.02:1 on white), so no tq-side retune is needed for them. The
// audit verdict: info remains the only sub-AA library tone (blue-600,
// 3.7:1) and carries the tq-side unlayered retune from the 2026-11-28
// batch (theme.css .tc-log .text-blue-600 → blue-700; the dark override
// restores blue-400). The "detail pane never renders those tones" escape
// is FALSE: taskDetailTimeline's Scrollback (fragments.templ) is the one
// library mount, and detailFacts (components.go) feeds it every tone —
// a completed task's detail page paints the library success tone. The
// two tests below pin both halves: TestLibraryScrollbackToneDrift pins
// the exact classes the library emits (a dep bump that changes a tone
// fails here and forces a re-audit), TestLibraryScrollbackToneContrast
// measures every tone's EFFECTIVE pane color (post-retune for info)
// against the real pane grounds.

import (
	"bytes"
	"context"
	"os"
	"regexp"
	"strings"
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
	t.Parallel()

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
			t.Errorf(
				"tone %s: token %s/%s not pinned as hex in %s @theme",
				tt.tone,
				tt.lightToken,
				tt.darkToken,
				themeCSSPath,
			)

			continue
		}

		light := wcagContrast(t, lightHex, lightGround)
		if light < threshold {
			t.Errorf(
				"tone %s light: %s on %s = %.2f:1, below WCAG AA %.1f:1",
				tt.tone,
				lightHex,
				lightGround,
				light,
				threshold,
			)
		}

		dark := wcagContrast(t, darkHex, darkGround)
		if dark < threshold {
			t.Errorf(
				"tone %s dark: %s on %s = %.2f:1, below WCAG AA %.1f:1",
				tt.tone,
				darkHex,
				darkGround,
				dark,
				threshold,
			)
		}

		if light >= threshold && dark >= threshold {
			t.Logf("tone %s: light %s %.2f:1, dark %s %.2f:1 — both AA", tt.tone, lightHex, light, darkHex, dark)
		}
	}
}

// libraryToneTable pins the templ-components Scrollback tag colors exactly
// as the pinned version emits them (v1.27.0 scrollbackToneLookup), each
// with the color the tag EFFECTIVELY paints on the tq detail pane: the
// info row's light token is blue-700 (not the emitted blue-600) because
// the tq-side unlayered retune re-colors it inside .tc-log — pinned
// separately in TestLibraryScrollbackToneContrast. tag carries the
// per-line Tag text the drift pin keys on.
var libraryToneTable = []struct {
	tone       display.ScrollbackTone
	tag        string
	classes    string
	lightToken string
	darkToken  string
}{
	{display.ScrollbackToneNeutral, "task.enqueued", "text-gray-500 dark:text-gray-400", "gray-500", "gray-400"},
	{display.ScrollbackToneInfo, "task.claimed", "text-blue-600 dark:text-blue-400", "blue-700", "blue-400"},
	{display.ScrollbackToneSuccess, "task.completed", "text-green-700 dark:text-green-400", "green-700", "green-400"},
	{display.ScrollbackToneWarning, "task.requeued", "text-amber-700 dark:text-amber-400", "amber-700", "amber-400"},
	{display.ScrollbackToneDanger, "task.dead-lettered", "text-red-600 dark:text-red-400", "red-600", "red-400"},
}

// scrollbackTagClass extracts a rendered Scrollback tag span's class list
// by the tag text: the library sorts class tokens, so the drift pin
// compares token SETS, not ordered strings.
func scrollbackTagClass(t *testing.T, html, tag string) string {
	t.Helper()

	re := regexp.MustCompile(`class="([^"]+)">` + regexp.QuoteMeta(tag) + `</span>`)
	m := re.FindStringSubmatch(html)

	if m == nil {
		t.Fatalf("rendered Scrollback has no tag span for %s — component shape changed, re-pin the drift regex", tag)
	}

	return m[1]
}

// scrollbackShapeTokens are the fixed voice tokens the library puts on
// every tag span regardless of tone.
var scrollbackShapeTokens = map[string]bool{
	"font-medium": true, "inline-block": true, "me-2": true, "min-w-12": true,
}

// renderScrollbackTones renders the library Scrollback exactly as the
// detail pane mounts it (fragments.templ taskDetailTimeline) with one
// line per pinned tone, returning the HTML.
func renderScrollbackTones(t *testing.T) string {
	t.Helper()

	lines := make([]display.ScrollbackLine, 0, len(libraryToneTable))
	for _, tt := range libraryToneTable {
		lines = append(lines, display.ScrollbackLine{
			Timestamp: "0s ago",
			Tag:       tt.tag,
			Text:      "drift pin",
			Tone:      tt.tone,
		})
	}

	var buf bytes.Buffer
	if err := display.Scrollback(display.ScrollbackProps{
		Stagger: false,
		Lines:   lines,
		Class:   "border-y-0",
	}).Render(context.Background(), &buf); err != nil {
		t.Fatalf("render Scrollback: %v", err)
	}

	return buf.String()
}

// classTokens splits a class attribute into its token set.
func classTokens(classes string) map[string]bool {
	tokens := make(map[string]bool)
	for c := range strings.FieldsSeq(classes) {
		tokens[c] = true
	}

	return tokens
}

// TestLibraryScrollbackToneDrift pins the exact tag color tokens the
// pinned templ-components emits per tone: a dependency bump that changes
// any tone fails here, forcing the pane-color audit (the contrast test
// below) to be re-run before a changed class ships unmeasured.
func TestLibraryScrollbackToneDrift(t *testing.T) {
	t.Parallel()

	html := renderScrollbackTones(t)

	for _, tt := range libraryToneTable {
		got := classTokens(scrollbackTagClass(t, html, tt.tag))

		want := make(map[string]bool, len(scrollbackShapeTokens)+1)
		for c := range scrollbackShapeTokens {
			want[c] = true
		}

		for c := range strings.FieldsSeq(tt.classes) {
			want[c] = true
		}

		for c := range want {
			if !got[c] {
				t.Errorf(
					"library tone %s lost class token %q (emitted %v) — templ-components changed scrollbackToneLookup: re-measure the tone on the detail pane (TestLibraryScrollbackToneContrast) and update libraryToneTable",
					tt.tone,
					c,
					got,
				)
			}
		}

		for c := range got {
			if !want[c] {
				t.Errorf(
					"library tone %s grew unexpected class token %q (want %v) — same re-audit as a lost token",
					tt.tone,
					c,
					want,
				)
			}
		}
	}
}

// TestLibraryScrollbackToneContrast measures every library tone's
// EFFECTIVE color on the detail pane grounds (bg-white light, bg-gray-900
// dark) against WCAG AA: the tones render through the library's own
// classes, so what must clear AA is the pinned version's palette as
// re-colored by the tq-side retunes — the info row only passes because
// the theme.css .tc-log .text-blue-600 override is live, which this test
// also pins.
func TestLibraryScrollbackToneContrast(t *testing.T) {
	t.Parallel()

	raw, err := os.ReadFile(themeCSSPath)
	if err != nil {
		t.Fatalf("read %s: %v", themeCSSPath, err)
	}

	css := string(raw)
	tokens := themeTokens(t, css)

	const (
		lightGround = "#ffffff" // taskDetailTimeline journal-scroll bg-white
		threshold   = 4.5
	)

	darkGround, ok := tokens["gray-900"]
	if !ok {
		t.Fatalf("gray-900 token missing from %s — the dark pane ground is unpinned", themeCSSPath)
	}

	for _, retune := range []struct {
		name, rule string
	}{
		{"info light retune", ".tc-log .text-blue-600"},
		{"info dark restore", ".dark .tc-log .text-blue-600"},
	} {
		if !strings.Contains(css, retune.rule) {
			t.Errorf(
				"theme.css lost the %s rule (%q) — the info tone falls back to sub-AA blue-600 on the detail pane",
				retune.name,
				retune.rule,
			)
		}
	}

	for _, tt := range libraryToneTable {
		lightHex := tokens[tt.lightToken]
		darkHex := tokens[tt.darkToken]

		if lightHex == "" || darkHex == "" {
			t.Errorf(
				"tone %s: effective token %s/%s not pinned as hex in %s @theme",
				tt.tone,
				tt.lightToken,
				tt.darkToken,
				themeCSSPath,
			)

			continue
		}

		light := wcagContrast(t, lightHex, lightGround)
		if light < threshold {
			t.Errorf(
				"tone %s light (effective %s): %.2f:1 on white, below WCAG AA %.1f:1 — retune like the info tone",
				tt.tone,
				lightHex,
				light,
				threshold,
			)
		}

		dark := wcagContrast(t, darkHex, darkGround)
		if dark < threshold {
			t.Errorf(
				"tone %s dark (effective %s): %.2f:1 on gray-900, below WCAG AA %.1f:1 — extend the theme.css retune",
				tt.tone,
				darkHex,
				dark,
				threshold,
			)
		}

		if light >= threshold && dark >= threshold {
			t.Logf(
				"library tone %s: light %s %.2f:1, dark %s %.2f:1 — both AA on the detail pane",
				tt.tone,
				lightHex,
				light,
				darkHex,
				dark,
			)
		}
	}
}
