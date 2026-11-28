//go:build unix

package webui

// Accessibility gate (WebUI/UX review follow-ups 2026-11-28, item 2):
// axe-core 4.14.1 (MPL-2.0, vendored under testdata/) runs against the
// seeded fixture journal in real chromium and the test FAILS on every
// serious/critical violation. Moderate/minor findings stay advisory —
// this is the report's §e6 ruling: a mechanical a11y gate, not a
// perfect-score chase. The contrast numbers the UX report computed by
// hand are now MEASURED by axe's color-contrast rule in a real layout
// engine; the token-table half of this item lives in
// tokencontrast_test.go (hermetic, parses theme.css directly).

import (
	_ "embed"
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
)

//go:embed testdata/axe-core-4.14.1.min.js
var axeCoreJS string

type axePair struct {
	Colors  string   `json:"colors"`
	Targets []string `json:"targets"`
}

type axeViolation struct {
	ID     string    `json:"id"`
	Impact string    `json:"impact"`
	Help   string    `json:"help"`
	Nodes  int       `json:"nodes"`
	Pairs  []axePair `json:"pairs"`
}

type axeResult struct {
	Violations []axeViolation `json:"violations"`
}

// axeScanJS injects axe-core (fresh per page) and runs the full default
// ruleset, returning violations with the distinct failing color pairs
// (color-contrast data) and sample node targets so a failure names its
// fix instead of only counting nodes.
func axeScanJS(axe string) string {
	return `(() => {
  ` + axe + `
  return axe.run(document, {resultTypes: ["violations"]}).then((res) => ({
    violations: res.violations.map((v) => {
      const pairs = {};
      for (const n of v.nodes) {
        const c = (n.any || []).find((c) => c.id === "color-contrast" && c.data);
        if (!c) continue;
        const key = c.data.fgColor + " on " + c.data.bgColor;
        (pairs[key] = pairs[key] || []).push(n.target.join(" "));
      }
      return {
        id: v.id, impact: v.impact, help: v.help, nodes: v.nodes.length,
        pairs: Object.entries(pairs).map(([colors, targets]) => ({
          colors, targets: targets.slice(0, 4),
        })),
      };
    }),
  }));
})()`
}

// a11yPages are the operator surfaces scanned: the dashboard (table, DLQ,
// feed), the board, and one dead task's detail page.
var a11yPages = []string{"/", "/?view=board", "/task/%TASK%"}

// settleJS waits out the first SSE burst, then finishes every running
// animation (the library's 0.36s tc-log-in entrance fade re-runs on each
// SSE swap; axe would otherwise measure the mid-flight opacity of feed
// lines and report transient colors as contrast failures).
const settleJS = `new Promise((resolve) => setTimeout(() => {
  for (const a of document.getAnimations()) {
    try {
      a.finish();
    } catch (e) {
      try { a.cancel(); } catch (_) {}
    }
  }
  setTimeout(resolve, 50);
}, 600))`

// TestA11yAxeSeededPages runs axe-core over the seeded fixture journal
// pages in headless chromium and fails on serious/critical violations.
func TestA11yAxeSeededPages(t *testing.T) {
	bin := chromeBinary(t)

	ts, deadID := seededFixtureServer(t)

	ctx, cancel, viewport := browserCtx(t, bin, 1440, 1200)
	defer cancel()

	for _, pathTmpl := range a11yPages {
		path := strings.ReplaceAll(pathTmpl, "%TASK%", deadID)

		if _, err := chromedp.Run(ctx, chromedp.Steps(chromedp.Navigate(ts.URL+path), viewport)); err != nil {
			t.Fatalf("navigate %s: %v", path, err)
		}

		if _, err := chromedp.Run(ctx, chromedp.Evaluate[any](settleJS, chromedp.EvalAwaitPromise)); err != nil {
			t.Fatalf("settle %s: %v", path, err)
		}

		res, err := chromedp.Run(ctx,
			chromedp.Evaluate[axeResult](axeScanJS(axeCoreJS), chromedp.EvalAwaitPromise),
		)
		if err != nil {
			t.Fatalf("axe.run %s: %v", path, err)
		}

		blocked := 0
		for _, v := range res.Violations {
			if v.Impact != "serious" && v.Impact != "critical" {
				t.Logf("%s: %s [%s/%s] x%d (advisory)", path, v.ID, v.Impact, v.Help, v.Nodes)

				continue
			}

			blocked++
			t.Errorf("%s: axe %s violation %s (%s) on %d node(s)", path, v.Impact, v.ID, v.Help, v.Nodes)

			for _, p := range v.Pairs {
				t.Errorf("  %s e.g. %v", p.Colors, p.Targets)
			}
		}

		if blocked == 0 {
			t.Logf("%s: %d violation(s), none serious/critical", path, len(res.Violations))
		}
	}
}
