package webui

// Pin for the "?" shortcut dialog (UX review 2026-11-28 §f32): the
// overlay is a NATIVE <dialog> server-rendered in every page shell, so
// the focus trap, top layer and Escape-to-cancel are the platform's and
// app.js only drives showModal/close. This pins the markup contract the
// JS (and its jstest pins) depend on: dialog id, aria-modal, the close
// button, and the shortcut rows.

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestShortcutOverlayDialogMarkup(t *testing.T) {
	srv, s := newTestServer(t)
	seedBudgetJournal(t, s)

	for _, path := range []string{"/", "/?view=board"} {
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))

		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s: rc=%d", path, rec.Code)
		}

		body := rec.Body.String()

		for _, want := range []string{
			`<dialog id="shortcut-overlay" class="tq-overlay-box"`,
			`aria-label="keyboard shortcuts"`,
			`aria-modal="true"`,
			`class="tq-overlay-close">close</button>`,
			"<td>Esc</td><td>close</td>",
		} {
			if !strings.Contains(body, want) {
				t.Errorf(
					"GET %s: dialog markup missing %q — app.js showModal/close expects the static dialog",
					path,
					want,
				)
			}
		}

		if strings.Contains(body, `role="dialog"`) {
			t.Errorf("GET %s: legacy JS-built overlay markup leaked into the page", path)
		}
	}
}
