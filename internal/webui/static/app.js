/* tq live dashboard client: SSE-driven fragment swapping. */
(function () {
  "use strict";

  var conn = document.getElementById("conn");
  var staleTimer = null;

  function setConn(state) {
    if (!conn) return;
    /* Early return: reassigning the text node re-queues a polite-live
       announcement on every server burst. The layout class (ms-auto) stays
       put — only the state class is toggled. */
    if (conn.textContent === state) return;
    conn.textContent = state;
    conn.classList.remove("conn-live", "conn-reconnecting", "conn-stale");
    conn.classList.add("conn-" + state);
  }

  function markFresh() {
    setConn("live");
    if (staleTimer) clearTimeout(staleTimer);
    /* no update for 3x the heartbeat interval => connection is stale */
    staleTimer = setTimeout(function () {
      setConn("stale");
    }, 45000);
  }

  /* Swap-guard: a fragment the operator is interacting with (text entry,
     open cancel/reason form, expanded error cell) must not be replaced
     mid-interaction. Skipped ids queue their LATEST payload and flush on
     the next tick after a short grace window — data never goes stale by
     more than ~2 ticks; the re-apply below preserves the open state when
     the grace period forces the swap through. */
  var pendingSwap = {};
  var FLUSH_GRACE_MS = 2500;

  function fragmentBusy(el) {
    var ae = document.activeElement;
    if (ae && el.contains(ae)) {
      var tag = (ae.tagName || "").toLowerCase();
      if (tag === "input" || tag === "select" || tag === "textarea" || ae.isContentEditable)
        return true;
    }
    if (el.querySelector("details[open]")) return true;
    if (el.querySelector('[data-expanded="1"]')) return true;
    return false;
  }

  /* State re-apply: capture the bits the swap would reset — per-<details>
     open state (matched by data-state-key or summary text, stable across
     re-renders), expanded error cells (matched by their short text),
     form-control values the operator typed (matched by name/id), and
     keyboard focus — then put them back on the fresh subtree. Scroll
     containers keep their scrollTop. */
  function controlKey(c) {
    return c.getAttribute("data-state-key") || c.name || c.id || "";
  }

  /* Focus key: the swap replaces the fragment's DOM, so focus must be
     re-found by a stable identity. data-focus-key (rendered on task links,
     fact links, error cells and feed chips) survives row reordering;
     #id / [name] cover form controls; the tag name is the last resort. */
  function focusKeyOf(el) {
    if (!el) return "";
    var fk = el.getAttribute && el.getAttribute("data-focus-key");
    if (fk) return "fk:" + fk;
    return controlKey(el) || el.tagName;
  }

  function captureState(el) {
    var st = { details: {}, expanded: {}, scrolls: [], values: {}, focus: "" };
    el.querySelectorAll("details").forEach(function (d) {
      var key = d.getAttribute("data-state-key");
      if (!key) {
        var s = d.querySelector("summary");
        key = s ? s.textContent.trim() : d.id || d.className;
      }
      st.details[key] = d.open;
    });
    el.querySelectorAll('[data-expanded="1"]').forEach(function (c) {
      st.expanded[c.getAttribute("data-short") || c.textContent] = true;
    });
    el.querySelectorAll("input, select, textarea").forEach(function (c) {
      var t = (c.type || "").toLowerCase();
      if (t === "hidden" || t === "submit" || t === "button") return;
      var key = controlKey(c);
      if (key) st.values[key] = c.value;
    });
    var ae = document.activeElement;
    if (ae && el.contains(ae)) st.focus = focusKeyOf(ae);
    el.querySelectorAll(".journal-scroll").forEach(function (s) {
      st.scrolls.push({
        top: s.scrollTop,
        /* A tail pane pinned to the bottom stays pinned: new facts must
           roll into view instead of piling up below the fold. */
        atBottom: s.scrollTop + s.clientHeight >= s.scrollHeight - 24,
      });
    });
    return st;
  }

  function restoreState(el, st) {
    el.querySelectorAll("details").forEach(function (d) {
      var key = d.getAttribute("data-state-key");
      if (!key) {
        var s = d.querySelector("summary");
        key = s ? s.textContent.trim() : d.id || d.className;
      }
      if (st.details[key]) d.open = true;
    });
    el.querySelectorAll("[data-error]").forEach(function (c) {
      var short = c.getAttribute("data-short") || "";
      if (st.expanded[short] && c.getAttribute("data-expanded") !== "1") {
        var region = document.getElementById(c.getAttribute("aria-controls") || "");
        c.setAttribute("data-expanded", "1");
        c.setAttribute("aria-expanded", "true");
        if (region) region.hidden = false;
      }
    });
    el.querySelectorAll("input, select, textarea").forEach(function (c) {
      var t = (c.type || "").toLowerCase();
      if (t === "hidden" || t === "submit" || t === "button") return;
      var key = controlKey(c);
      if (key && Object.prototype.hasOwnProperty.call(st.values, key)) c.value = st.values[key];
    });
    var scrolls = el.querySelectorAll(".journal-scroll");
    for (var i = 0; i < scrolls.length && i < st.scrolls.length; i++) {
      /* Feed pause-on-hover (design-pass §f26): while the operator's
         cursor is over the fragment, a burst must not re-pin the tail —
         the reading position is restored, the pin is withheld; the next
         un-hovered burst resumes the ladder. The check keys on the
         fragment container (it survives the swap; the scroll pane does
         not). */
      var hovered = el.matches && el.matches(":hover");
      if (st.scrolls[i].atBottom && !hovered) scrolls[i].scrollTop = scrolls[i].scrollHeight;
      else scrolls[i].scrollTop = st.scrolls[i].top;
    }
    if (st.focus) {
      try {
        var target = null;
        if (st.focus.indexOf("fk:") === 0) {
          var fk = st.focus.slice(3);
          target = el.querySelector('[data-focus-key="' + fk.replace(/["\\]/g, "\\$&") + '"]');
        } else {
          target = el.querySelector(
            '[data-state-key="' + st.focus + '"], [name="' + st.focus + '"], #' + st.focus,
          );
        }
        if (target) target.focus();
      } catch (e) {
        /* malformed key: skip focus restore */
      }
    }
  }

  /* Per-burst feed highlight (design-pass §f25): a fact-feed swap that
     added lines surfaces "N new facts" as a chip in the filter-chips row
     instead of only the last line settling in. The count is EXACT: every
     line carries data-seq (the fact's journal seq), so the count is the
     seq gap between the pre-swap and post-swap tails — a full window
     shift counts every fact that streamed in, not just the window size.
     When the pre-swap tail has no seq (or seqs regress), the window
     size stays the honest fallback. The badge is server-free and clears
     on the next zero-new swap. */
  function feedLastSeq(el) {
    var lines = el.querySelectorAll("[data-fact-type]");
    if (!lines.length) return 0;
    var seq = parseInt(lines[lines.length - 1].getAttribute("data-seq"), 10);
    return isNaN(seq) ? 0 : seq;
  }

  function feedBurstCount(el, prevSeq) {
    var lines = el.querySelectorAll("[data-fact-type]");
    if (!lines.length) return 0;
    if (prevSeq > 0) {
      var seq = parseInt(lines[lines.length - 1].getAttribute("data-seq"), 10);
      if (!isNaN(seq) && seq >= prevSeq) return seq - prevSeq;
    }
    return lines.length;
  }

  function showFeedBurst(el, count) {
    if (count <= 0) {
      var badge = el.querySelector(".tq-feed-burst");
      if (badge && badge.parentNode) badge.parentNode.removeChild(badge);
      return;
    }
    ensureFeedBadge(el).textContent = count + " new facts";
  }

  function ensureFeedBadge(el) {
    var badge = el.querySelector(".tq-feed-burst");
    if (!badge) {
      badge = document.createElement("span");
      badge.setAttribute("class", "tq-feed-burst");
      badge.setAttribute("aria-live", "polite");
      var chips = el.querySelector(".tq-feed-chips");
      if (chips) chips.appendChild(badge);
      else el.insertBefore(badge, el.firstChild);
    }
    return badge;
  }

  /* Pause-on-hover burst pairing (design-pass §f26/§f4): while the feed
     is hovered the tail pin is withheld; the burst count no longer just
     evaporates — each hovered burst accumulates, and un-hovering
     resurfaces the total as "N new while paused" instead of silently
     resuming the tail ladder. The next unhovered swap takes the badge
     over: its own count, or the zero-new clear. The accumulator is a
     per-element attribute, not module-global: two feed-like panes (the
     detail-page timeline is a candidate) must not share one session,
     and a count dies with its fragment instead of leaking into the
     next one. */
  function feedHoverNew(el) {
    var n = parseInt(el.getAttribute("data-feed-hover-new"), 10);
    return isNaN(n) ? 0 : n;
  }

  function wireFeedPause(el) {
    if (el.getAttribute("data-feed-pause-wired")) return;
    el.setAttribute("data-feed-pause-wired", "1");
    el.addEventListener("mouseenter", function () {
      el.setAttribute("data-feed-hover-new", "0");
    });
    el.addEventListener("mouseleave", function () {
      var n = feedHoverNew(el);
      if (n <= 0) return;
      ensureFeedBadge(el).textContent = n + " new while paused";
      el.setAttribute("data-feed-hover-new", "0");
    });
  }

  function swapIn(el, frag) {
    var isFeed = el.id === "frag-feed";
    var prevSeq = isFeed ? feedLastSeq(el) : 0;
    var st = captureState(el);
    el.innerHTML = frag.html;
    restoreState(el, st);
    if (isFeed) {
      var burst = feedBurstCount(el, prevSeq);
      showFeedBurst(el, burst);
      if (burst > 0 && el.matches && el.matches(":hover")) {
        el.setAttribute("data-feed-hover-new", feedHoverNew(el) + burst);
      }
      wireFeedPause(el);
    }
    updateBoardAffordance();
    applyFeedFilter();
  }

  /* Board scroll affordance: the edge fade (theme.css .board-overflow) is
     honest — it only appears when the lane strip actually overflows. */
  function updateBoardAffordance() {
    var boards = document.querySelectorAll(".board");
    for (var i = 0; i < boards.length; i++) {
      var b = boards[i];
      if (b.scrollWidth > b.clientWidth + 4) b.classList.add("board-overflow");
      else b.classList.remove("board-overflow");
    }
  }
  window.addEventListener("resize", updateBoardAffordance);
  document.addEventListener("DOMContentLoaded", updateBoardAffordance);
  updateBoardAffordance();

  function flushPendingSwap() {
    var now = Date.now();
    var youngest = Infinity;
    for (var id in pendingSwap) {
      var entry = pendingSwap[id];
      var age = now - entry.at;
      if (age < FLUSH_GRACE_MS) {
        youngest = Math.min(youngest, FLUSH_GRACE_MS - age);
        continue;
      }
      var el = document.getElementById(id);
      if (!el) {
        delete pendingSwap[id];
        continue;
      }
      swapIn(el, entry.frag);
      delete pendingSwap[id];
    }
    pendingTimer = youngest < Infinity ? setTimeout(flushPendingSwap, youngest + 50) : null;
  }
  var pendingTimer = null;

  function applyFragment(raw) {
    var frag;
    try {
      frag = JSON.parse(raw);
    } catch (e) {
      return;
    }
    var el = document.getElementById(frag.id);
    if (!el) return;
    if (fragmentBusy(el)) {
      pendingSwap[frag.id] = { frag: frag, at: Date.now() };
      if (!pendingTimer) pendingTimer = setTimeout(flushPendingSwap, FLUSH_GRACE_MS);
      return;
    }
    swapIn(el, frag);
  }

  /* Live relative ages between SSE bursts: cells carry their wall time in
     data-age (ms epoch); a 30s ticker re-renders "3m" -> "4m" without a
     server round-trip. Reduced-motion users still get correct text. */
  function fmtAge(ms) {
    var s = Math.max(0, Math.floor((Date.now() - ms) / 1000));
    if (s < 60) return s + "s";
    if (s < 3600) return Math.floor(s / 60) + "m";
    if (s < 86400) return Math.floor(s / 3600) + "h";
    return Math.floor(s / 86400) + "d";
  }

  function tickAges() {
    var cells = document.querySelectorAll("[data-age]");
    for (var i = 0; i < cells.length; i++) {
      var ms = parseInt(cells[i].getAttribute("data-age"), 10);
      if (!isNaN(ms)) cells[i].textContent = fmtAge(ms);
    }
  }

  setInterval(tickAges, 30000);

  /* Error cells expand on click (or Enter/Space when focused): the full
     message lives in the sibling region aria-controls names (2026-11-28
     §b6/§f30 re-model: native button, no title= duplicate), and the
     toggle just flips the region. aria-expanded tracks the state for
     assistive tech. */
  function toggleErrorCell(cell) {
    var expanded = cell.getAttribute("data-expanded") === "1";
    var region = document.getElementById(cell.getAttribute("aria-controls") || "");
    cell.setAttribute("data-expanded", expanded ? "0" : "1");
    cell.setAttribute("aria-expanded", expanded ? "false" : "true");
    if (region) region.hidden = expanded;
  }

  document.addEventListener("click", function (e) {
    var cell = e.target.closest ? e.target.closest("[data-error]") : null;
    if (!cell) return;
    toggleErrorCell(cell);
  });

  /* Fact-feed type filter (design-pass §f24): the chips row filters the
     feed lines client-side — the journal never learns about it. The
     selection persists across SSE swaps via sessionStorage and is
     re-applied after every fragment swap; "all" (data-feed-type="") is
     the reset. Lines carry data-fact-type, chips carry data-feed-type. */
  var feedFilter = "";
  try {
    feedFilter = sessionStorage.getItem("tq-feed-filter") || "";
  } catch (err) {
    feedFilter = "";
  }

  function applyFeedFilter() {
    var feed = document.getElementById("frag-feed");
    if (!feed) return;
    var lines = feed.querySelectorAll("[data-fact-type]");
    for (var i = 0; i < lines.length; i++) {
      lines[i].hidden = feedFilter !== "" && lines[i].getAttribute("data-fact-type") !== feedFilter;
    }
    var chips = feed.querySelectorAll("[data-feed-type]");
    for (var j = 0; j < chips.length; j++) {
      var active = chips[j].getAttribute("data-feed-type") === feedFilter;
      chips[j].classList.toggle("tq-feed-chip-active", active);
      chips[j].setAttribute("aria-pressed", active ? "true" : "false");
    }
  }

  function setFeedFilter(type) {
    feedFilter = type;
    try {
      sessionStorage.setItem("tq-feed-filter", type);
    } catch (err) {
      /* storage unavailable (private mode): filter stays session-local */
    }
    applyFeedFilter();
  }

  document.addEventListener("click", function (e) {
    var chip = e.target.closest ? e.target.closest("[data-feed-type]") : null;
    if (!chip) return;
    setFeedFilter(chip.getAttribute("data-feed-type"));
  });

  document.addEventListener("DOMContentLoaded", applyFeedFilter);
  applyFeedFilter();

  /* "?" toggles the keyboard-shortcut DIALOG. The markup is
     server-rendered (layout.templ shortcutOverlayDialog) as a native
     <dialog>: showModal() gives the focus trap, the top layer and
     Escape-to-cancel for free (UX review 2026-11-28 §f32 — Tab can no
     longer walk out of the box). app.js only drives showModal/close and
     restores focus to the opener when the close event fires. */
  var overlayEl = null;
  var overlayOpener = null;

  function shortcutOverlay() {
    if (overlayEl) return overlayEl;
    overlayEl = document.getElementById("shortcut-overlay");
    if (!overlayEl) return null;
    overlayEl.addEventListener("close", function () {
      if (overlayOpener && overlayOpener.focus) {
        try {
          overlayOpener.focus();
        } catch (e) {
          /* detached opener: leave focus where it is */
        }
      }
      overlayOpener = null;
    });
    overlayEl.addEventListener("click", function (e) {
      /* clicking the ::backdrop lands on the dialog element itself */
      if (e.target === overlayEl) hideOverlay();
    });
    var close = overlayEl.querySelector(".tq-overlay-close");
    if (close) close.addEventListener("click", hideOverlay);
    return overlayEl;
  }

  function showOverlay() {
    var ov = shortcutOverlay();
    if (!ov || typeof ov.showModal !== "function") return;
    overlayOpener = document.activeElement;
    ov.showModal();
  }

  function hideOverlay() {
    if (!overlayEl || typeof overlayEl.close !== "function") return;
    if (overlayEl.open) overlayEl.close();
  }

  /* The only page params /api/events understands: the view filter the
     server re-applies to every snapshot plus the token, which EventSource
     cannot send as a header. "view" keeps live ticks rendering whichever
     task projection (table or board) is on screen. */
  var STREAM_PARAMS = ["project", "status", "q", "page", "sort", "view", "token"];

  function streamURL() {
    var pageQuery = new URLSearchParams(window.location.search);

    /* Task detail pages stream their own two fragments from a task-scoped
       endpoint; the token still rides the query for EventSource. */
    var task = window.location.pathname.match(/^\/task\/([^/]+)\/?$/);
    if (task) {
      var tok = pageQuery.get("token");
      return "/task/" + task[1] + "/events" + (tok ? "?token=" + encodeURIComponent(tok) : "");
    }

    var params = new URLSearchParams();
    STREAM_PARAMS.forEach(function (key) {
      var value = pageQuery.get(key);
      if (value !== null) params.set(key, value);
    });
    var query = params.toString();
    return "/api/events" + (query ? "?" + query : "");
  }

  var es = null;

  function connect() {
    /* Forwarding the page's filter params keeps live ticks and reconnects
       scoped to the view on screen: the browser reuses this exact URL when
       reconnecting, so resume restores the same filtered projection
       instead of clobbering it with the unfiltered table. */
    es = new EventSource(streamURL());

    es.addEventListener("frag", function (e) {
      applyFragment(e.data);
      markFresh();
    });

    es.addEventListener("title", function (e) {
      document.title = e.data;
    });

    es.onopen = function () {
      markFresh();
    };
    es.onerror = function () {
      setConn("reconnecting");
      /* EventSource retries automatically; nothing else to do. */
    };
  }

  function reconnectStream() {
    if (es) es.close();
    connect();
  }

  /* Filter auto-submit (G1): the filter form applies via fetch + fragment
     swap + pushState — no full reload, the SSE stream re-scopes itself to
     the new filter from the pushed location. The swap-guard and state
     re-apply above apply to these swaps too. A seq counter drops stale
     responses when a debounce fires after an Enter submit. */
  var FRAG_IDS = ["frag-filters", "frag-stats", "frag-table", "frag-dlq", "frag-questions"];
  var applySeq = 0;
  var searchDebounce = null;

  function formURL(form) {
    var params = new URLSearchParams();
    new FormData(form).forEach(function (value, key) {
      if (value !== "") params.set(key, value);
    });
    var qs = params.toString();
    return window.location.pathname + (qs ? "?" + qs : "");
  }

  function applyFilterURL(url, push) {
    var seq = ++applySeq;
    var btn = document.querySelector("#frag-filters button[type='submit']");
    if (btn) btn.classList.add("tq-busy");

    fetch(url, { headers: { "X-TQ-Fragment": "1" } })
      .then(function (r) {
        if (!r.ok) throw new Error("HTTP " + r.status);
        return r.text();
      })
      .then(function (html) {
        if (seq !== applySeq) return;
        var doc = new DOMParser().parseFromString(html, "text/html");
        FRAG_IDS.forEach(function (id) {
          var remote = doc.getElementById(id);
          var local = document.getElementById(id);
          if (remote && local) swapIn(local, { html: remote.innerHTML });
        });
        if (push) history.pushState({}, "", url);
        reconnectStream();
      })
      .catch(function () {
        /* Network or server hiccup: fall back to a full navigation so the
           operator's action still lands. */
        if (seq === applySeq) window.location.href = url;
      })
      .finally(function () {
        if (btn) btn.classList.remove("tq-busy");
      });
  }

  document.addEventListener("submit", function (e) {
    var form = e.target;
    if (!(form instanceof HTMLFormElement)) return;
    if ((form.getAttribute("method") || "get").toLowerCase() !== "get") return;
    if (!form.querySelector("#search-box, select[name='status'], select[name='band']")) return;
    e.preventDefault();
    if (searchDebounce) clearTimeout(searchDebounce);
    applyFilterURL(formURL(form), true);
  });

  document.addEventListener("input", function (e) {
    if (!e.target || e.target.id !== "search-box") return;
    if (searchDebounce) clearTimeout(searchDebounce);
    searchDebounce = setTimeout(function () {
      var form = e.target.closest("form");
      if (form) applyFilterURL(formURL(form), true);
    }, 300);
  });

  window.addEventListener("popstate", function () {
    applyFilterURL(window.location.pathname + window.location.search, false);
  });

  /* Full-journal browser: pages forward through history via the
     /api/facts cursor (the SSE feed above only carries the tail). Opens
     lazily on first toggle; "load older" pages BACKWARD from the live
     end (after=-N is the tail window; older pages are prepended). */
  var oldestLoaded = 0;
  var browserBusy = false;

  function factRow(f) {
    var div = document.createElement("div");
    div.className = "flex gap-2 py-0.5";
    var ts = document.createElement("span");
    ts.className = "text-gray-500 dark:text-gray-400";
    ts.textContent = (f.time || "").replace("T", " ").slice(0, 19);
    var tag = document.createElement("span");
    tag.className = "text-gray-600 dark:text-gray-300";
    tag.textContent = f.type;
    var id = document.createElement("a");
    id.className = "text-blue-600 hover:underline dark:text-blue-400";
    id.href = "/task/" + f.taskId;
    /* Task ids are right-padded with zeros: slice the padding off before
       showing the tail (same rule as the server's shortIDTail). */
    var body = (f.taskId || "").replace(/0+$/, "") || f.taskId || "";
    id.textContent = body.length > 8 ? "…" + body.slice(-8) : body;
    div.appendChild(ts);
    div.appendChild(tag);
    div.appendChild(id);
    return div;
  }

  function loadJournalFacts() {
    var rows = document.getElementById("journal-browser-rows");
    var more = document.getElementById("journal-browser-more");
    var status = document.getElementById("journal-browser-status");
    if (!rows || browserBusy) return;
    browserBusy = true;
    if (more) more.setAttribute("aria-busy", "true");
    var prepend = oldestLoaded > 0;
    var cursor = prepend ? Math.max(0, oldestLoaded - 100) : -100;
    fetch("/api/facts?after=" + cursor + "&limit=100")
      .then(function (r) {
        return r.json();
      })
      .then(function (page) {
        var facts = page.facts || [];
        facts.forEach(function (f) {
          if (prepend) rows.insertBefore(factRow(f), rows.firstChild);
          else rows.appendChild(factRow(f));
        });
        if (facts.length > 0) oldestLoaded = facts[0].seq;
        if (more) {
          more.hidden = facts.length === 0 || oldestLoaded <= 1;
          more.setAttribute("aria-busy", "false");
        }
        if (status)
          status.textContent =
            facts.length > 0 ? "loaded " + facts.length + " more facts" : "no older facts";
        browserBusy = false;
      })
      .catch(function () {
        if (more) more.setAttribute("aria-busy", "false");
        if (status) status.textContent = "could not load older facts — retry";
        browserBusy = false;
      });
  }

  document.addEventListener("toggle", function (e) {
    var det = e.target;
    if (det && det.id === "journal-browser" && det.open && !det.getAttribute("data-loaded")) {
      det.setAttribute("data-loaded", "1");
      loadJournalFacts();
    }
  });

  document.addEventListener("click", function (e) {
    if (e.target && e.target.id === "journal-browser-more") loadJournalFacts();
  });

  connect();

  /* keyboard navigation: 1-4 jump between sections, / focuses search. */
  document.addEventListener("keydown", function (e) {
    var tag = (e.target.tagName || "").toLowerCase();
    if (tag === "input" || tag === "select" || tag === "textarea") return;
    if (e.ctrlKey || e.metaKey || e.altKey) return;

    var sections = ["sec-overview", "sec-tasks", "sec-dlq", "sec-feed"];
    var idx = "1234".indexOf(e.key);

    if (idx >= 0 && sections[idx]) {
      var el = document.getElementById(sections[idx]);
      if (el) {
        el.scrollIntoView({ behavior: "smooth" });
        /* Move focus too: scrolling alone navigates nothing for keyboard
           and screen-reader users. The heading is the section's name. */
        var heading = el.querySelector("h2");
        if (heading) {
          heading.setAttribute("tabindex", "-1");
          heading.focus({ preventScroll: true });
        }
      }

      return;
    }

    if (e.key === "/") {
      e.preventDefault();
      var box = document.getElementById("search-box");
      if (box) box.focus();
    }

    if (e.key === "?") {
      if (overlayEl && overlayEl.open) hideOverlay();
      else showOverlay();
    }
  });

  /* L2 live agent pane: an append-only EventSource consumer for
     /agents/live. The pane stays hidden until the first routed-run event
     (the endpoint 503s when serve runs without --crush-server, and the
     error handler keeps the pane hidden). Lines are capped so a long
     fleet day cannot grow the DOM unbounded.

     Screen readers never get the raw list (server-rendered aria-hidden):
     #agent-pane-status is the AT interface, announcing new activity as a
     COALESCED count ("N new agent lines") on a short trailing timer — a
     burst of 50 frames is one announcement, and the first reveal of the
     pane announces nothing at all (UX review 2026-11-28 §f31/§f39). Once
     the cap trim has dropped its first line, every count carries the
     "keeping the last 200" suffix so the bound is announced, not silent. */
  var AGENT_LINE_CAP = 200;
  var AGENT_STATUS_GRACE_MS = 1000;
  var agentPaneState = { pending: 0, capped: false, timer: null };

  function agentPaneStatusText(st) {
    if (st.pending <= 0) return null;
    var text = st.pending + (st.pending === 1 ? " new agent line" : " new agent lines");
    if (st.capped) text += " (keeping the last " + AGENT_LINE_CAP + ")";
    return text;
  }

  function flushAgentPaneStatus() {
    agentPaneState.timer = null;
    var text = agentPaneStatusText(agentPaneState);
    agentPaneState.pending = 0;
    if (text === null) return;
    var status = document.getElementById("agent-pane-status");
    if (status) status.textContent = text;
  }

  function startAgentPane(ES) {
    var pane = document.getElementById("agent-pane");
    var feed = document.getElementById("agent-feed");
    if (!pane || !feed || typeof ES !== "function") return null;

    var src = new ES("/agents/live");

    src.addEventListener("agent", function (e) {
      try {
        var evt = JSON.parse(e.data);
        var li = document.createElement("li");
        li.className = "agent-line agent-" + (evt.kind || "tool");
        var ws = document.createElement("span");
        ws.className = "text-gray-500 dark:text-gray-400";
        ws.textContent = (evt.workspace || "?") + " ";
        var line = document.createElement("span");
        line.textContent = evt.line || "";
        li.appendChild(ws);
        li.appendChild(line);
        feed.appendChild(li);
        while (feed.children.length > AGENT_LINE_CAP) {
          feed.removeChild(feed.firstChild);
          agentPaneState.capped = true;
        }
        pane.classList.remove("hidden");
        agentPaneState.pending++;
        if (!agentPaneState.timer) {
          agentPaneState.timer = setTimeout(flushAgentPaneStatus, AGENT_STATUS_GRACE_MS);
        }
      } catch (err) {
        /* malformed frame: skip, the feed is best-effort */
      }
    });

    src.onerror = function () {
      /* 503 (feed off) or transport drop: hide, let the browser retry */
      pane.classList.add("hidden");
    };

    return src;
  }

  /* Node unit-harness hook (internal/webui/jstest); undefined in browsers. */
  if (typeof module !== "undefined" && module.exports) {
    module.exports = {
      applyFragment: applyFragment,
      swapIn: swapIn,
      fragmentBusy: fragmentBusy,
      flushPendingSwap: flushPendingSwap,
      flushGraceMs: FLUSH_GRACE_MS,
      startAgentPane: startAgentPane,
      flushAgentPaneStatus: flushAgentPaneStatus,
      agentPaneState: agentPaneState,
      agentPaneStatusText: agentPaneStatusText,
      applyFeedFilter: applyFeedFilter,
      setFeedFilter: setFeedFilter,
      showFeedBurst: showFeedBurst,
      feedBurstCount: feedBurstCount,
    };
  }
  if (typeof module === "undefined") startAgentPane(EventSource);
})();
