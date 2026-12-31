package executor

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"sync/atomic"
	"time"
)

// RateLimitError signals the model provider behind an agent run (Z.ai,
// synthetic.new, …) refused with an exhaustion response — HTTP 429 with a
// usage/rate-limit message. This is never the task's fault: the identical
// retry fails identically UNTIL the provider's limit window resets, and
// while it lasts every retry is a wasted (possibly billed) process spawn.
//
// Workers must requeue the task WITHOUT burning an attempt, delayed by
// RetryAfter (the parsed reset time when the provider reports one, a
// conservative default otherwise).
type RateLimitError struct {
	Cause error
	// RetryAfter is how long to wait before the next attempt. Always
	// positive; capped by maxRateLimitWait.
	RetryAfter time.Duration
	// Provider is the provider tag parsed from the failing output
	// (crush logs "provider=synthetic"), empty when the output carries
	// none. Observability only: the worker's requeue log surfaces it so
	// operators can see WHICH provider armed the gate (16-00 f35).
	Provider string
	// ResumeCloseout marks a rate-limited CLOSE-OUT turn: the work turn
	// finished and its session is alive, so the re-claim resumes at
	// closeout instead of re-running the paid work turn. The worker
	// mirrors the flag into the requeue fact's evidence (16-00 f31).
	ResumeCloseout bool
	// FastRefused marks a refusal from the executor's OWN in-process gate
	// (a sibling's observed 429 armed it): the agent binary never spawned
	// and no run happened. The worker stamps the requeue as
	// RequeueClassRateLimitGate so the journal distinguishes gate-parked
	// siblings from genuine provider refusals (02-28 report §e2/§f4).
	FastRefused bool
}

func (e *RateLimitError) Error() string {
	return fmt.Sprintf("rate limited (retry after %s): %s", e.RetryAfter.Truncate(time.Second), e.Cause)
}

func (e *RateLimitError) Unwrap() error { return e.Cause }

// RateLimited wraps cause in a *RateLimitError; nil passes through
// unchanged. A cause that is already a *RateLimitError is returned as-is,
// so defensive double wrapping stays a single class.
func RateLimited(cause error, retryAfter time.Duration) error {
	if cause == nil {
		return nil
	}

	if _, ok := errors.AsType[*RateLimitError](cause); ok {
		return cause
	}

	return &RateLimitError{Cause: cause, RetryAfter: retryAfter}
}

const (
	// defaultRateLimitBackoff covers providers that report exhaustion
	// without a reset time — synthetic.new's OpenAI-style 429
	// (insufficient_quota) carries no timestamp in its error body. Fifteen
	// minutes re-probes at a fraction of the cost of a burned agent
	// attempt; a still-limited probe re-arms itself.
	defaultRateLimitBackoff = 15 * time.Minute
	// maxRateLimitWait caps a parsed reset time so a timezone-parsing
	// accident cannot park a task for days. Z.ai's usage windows are
	// hours; six is generous headroom.
	maxRateLimitWait = 6 * time.Hour
	// rateLimitGrace pads a parsed reset instant: the worker claims at the
	// boundary, then crush still needs seconds to reach the provider, so
	// landing exactly ON the reset risks one wasted probe.
	rateLimitGrace = 30 * time.Second
)

// rateLimitRe decides WHETHER an agent output reports provider exhaustion.
// It matches the two families observed in the wild:
//   - crush's provider log line: `WARN Provider request failed, retrying
//     retry_delay=5s status_code=429 title="too many requests"`
//     message="Usage limit reached for 5 hour. Your limit will reset at
//     2026-09-11 19:40:34"` (Z.ai)
//   - OpenAI-convention bodies relayed by agents (synthetic.new and any
//     OpenAI-compatible provider): "insufficient_quota", "rate limit",
//     "subscription limit".
var rateLimitRe = regexp.MustCompile(
	`(?i)status[ _-]?code[=: ]+["']?429|https? 429|too many requests|rate limit|usage limit|insufficient_quota|quota exceeded|subscription limit`,
)

// resetTimestamp is the shared timestamp capture for both reset shapes:
// wall-clock with optional zone (Z.ai) and RFC3339.
const resetTimestamp = `(\d{4}-\d{2}-\d{2}[T ]\d{2}:\d{2}:\d{2}(?:\.\d+)?(?:Z|[+-]\d{2}:?\d{2})?)`

// resetAtRe extracts WHEN the limit resets. Known shapes: Z.ai's
// "Your limit will reset at 2026-09-11 19:40:34" (wall-clock, no zone —
// parsed as the agent host's local time, matching what the operator's
// provider dashboard shows), RFC3339 timestamps, and the JSON body shape
// OpenAI-convention providers relay ("reset_at": "2026-09-11T19:40:34Z",
// M12: the body, not just the header, is honored).
var resetAtRe = regexp.MustCompile(
	`(?i)(?:(?:reset|renew)[a-z]*\s+at\s+|(?:reset|renew)[a-z_]*["']?\s*:\s*"?)` + resetTimestamp,
)

var resetAtLayouts = []string{
	"2006-01-02 15:04:05",
	"2006-01-02T15:04:05",
	time.RFC3339,
}

// retryAfterRe extracts a numeric retry hint ("retry_after=120",
// "Retry-After: 30", the JSON body shape "retry_after": 120 — M12). The
// separator accepts a colon, an equals sign, or bare whitespace, quoted or
// not, so prose log lines and JSON bodies match alike. Deliberately does
// NOT match crush's retry_delay= (its 5s/10s/20s ladder is the agent's own
// short game, not the provider's quota window).
var retryAfterRe = regexp.MustCompile(`(?i)retry[ _-]after(?:[ _-]seconds)?["']?(?:\s*[:=]\s*|\s+)["']?(\d{1,6})["']?`)

// providerRe extracts the provider tag crush stamps on model calls
// ("provider=synthetic") so the armed-gate log names the provider that
// is exhausted. Best-effort: no match means no tag in the output.
var providerRe = regexp.MustCompile(`(?i)\bprovider=([a-zA-Z0-9_.-]+)`)

// providerTag returns the provider= tag of the output, "" when absent.
func providerTag(output string) string {
	if m := providerRe.FindStringSubmatch(output); m != nil {
		return m[1]
	}

	return ""
}

// Reset-parse outcomes the calibration dataset records on rate-limit
// rows (CalibrationRow.ResetParse): how the detection treated the
// provider's reset time, so the wait-cap rules (maxRateLimitWait, the
// default backoff) tune from data instead of by feel.
const (
	// ResetParsed: a provider reset timestamp was found and applied.
	ResetParsed = "parsed"
	// ResetCapped: a reset timestamp was found but lies beyond
	// maxRateLimitWait — the wait was capped at the ceiling.
	ResetCapped = "capped"
	// ResetUnparsed: exhaustion with no usable reset timestamp (the
	// default backoff, or a numeric retry-after hint stood in).
	ResetUnparsed = "unparsed"
)

// DetectRateLimit scans agent output for provider exhaustion and returns
// how long to wait before the next attempt. The delay is, in order of
// trustworthiness: the provider's reset timestamp (+ grace), a numeric
// retry-after hint (+ grace), then defaultRateLimitBackoff. now is
// injectable for tests.
func DetectRateLimit(output string, now time.Time) (time.Duration, bool) {
	delay, ok, _ := DetectRateLimitOutcome(output, now)

	return delay, ok
}

// DetectRateLimitOutcome is DetectRateLimit plus the reset-parse outcome
// (ResetParsed / ResetCapped / ResetUnparsed; "" when the output is not a
// rate limit at all) the calibration dataset records on rate-limit rows.
func DetectRateLimitOutcome(output string, now time.Time) (delay time.Duration, ok bool, resetParse string) {
	if !rateLimitRe.MatchString(output) {
		return 0, false, ""
	}

	delay = defaultRateLimitBackoff
	resetParse = ResetUnparsed

	if m := resetAtRe.FindStringSubmatch(output); m != nil {
		for _, layout := range resetAtLayouts {
			if reset, err := time.ParseInLocation(layout, m[1], time.Local); err == nil {
				// Compare via now.Add (never reset.Sub) — Sub overflows
				// int64 Duration for far-future resets (fuzz finding:
				// "renew At 4000-01-01T00:00:00" wrapped to a bogus delay).
				switch {
				case reset.After(now.Add(maxRateLimitWait)):
					delay = maxRateLimitWait
					resetParse = ResetCapped
				default:
					if until := reset.Sub(now); until > 0 {
						delay = until + rateLimitGrace
					}

					resetParse = ResetParsed
				}

				break
			}
		}
	} else if m := retryAfterRe.FindStringSubmatch(output); m != nil {
		if secs, err := strconv.ParseInt(m[1], 10, 64); err == nil && secs > 0 {
			delay = time.Duration(secs)*time.Second + rateLimitGrace
		}
	}

	return min(delay, maxRateLimitWait), true, resetParse
}

// armRateLimit records the soonest the provider is expected to accept
// requests again, keeping the max of concurrent observations. The gate is
// in-process: it fast-refuses sibling agent tasks in THIS pool without
// spawning the agent binary — a 429 probe costs a process spawn and, on
// metered providers, potentially billed tokens.
func (e *AgentExecutor) armRateLimit(retryAfter time.Duration) {
	if retryAfter <= 0 {
		return
	}

	until := time.Now().Add(retryAfter).UnixNano()

	for {
		cur := e.rateLimitUntil.Load()
		if cur >= until || e.rateLimitUntil.CompareAndSwap(cur, until) {
			return
		}
	}
}

// rateLimitWait reports how much longer the provider is believed
// exhausted (false when the gate is clear or stale).
func (e *AgentExecutor) rateLimitWait() (time.Duration, bool) {
	if d := time.Until(time.Unix(0, e.rateLimitUntil.Load())); d > 0 {
		return d, true
	}

	return 0, false
}

// rateLimitGateFor returns the per-repo gate, creating it on first use.
func (e *AgentExecutor) rateLimitGateFor(repoDir string) *atomic.Int64 {
	g, _ := e.rateLimitGates.LoadOrStore(repoDir, &atomic.Int64{})

	return g.(*atomic.Int64)
}

// armRateLimitRepo records the wait for ONE repo's provider (same max-merge
// as armRateLimit). The repo is the isolation key: provider identity is
// fixed by the repo's .crushrc, so a Z.ai 429 must not park other repos'
// synthetic.new tasks in the same pool.
func (e *AgentExecutor) armRateLimitRepo(repoDir string, retryAfter time.Duration) {
	if repoDir == "" || retryAfter <= 0 {
		return
	}

	until := time.Now().Add(retryAfter).UnixNano()
	g := e.rateLimitGateFor(repoDir)

	for {
		cur := g.Load()
		if cur >= until || g.CompareAndSwap(cur, until) {
			return
		}
	}
}

// rateLimitWaitRepo reports how much longer repoDir's provider is believed
// exhausted: the repo gate first, then the shared gate (repo-less
// evidence). false when both are clear or stale.
func (e *AgentExecutor) rateLimitWaitRepo(repoDir string) (time.Duration, bool) {
	if repoDir != "" {
		if g, ok := e.rateLimitGates.Load(repoDir); ok {
			if d := time.Until(time.Unix(0, g.(*atomic.Int64).Load())); d > 0 {
				return d, true
			}
		}

		// Repo-specific evidence is authoritative — a stale shared gate
		// must not park tasks whose provider is fine.
		return 0, false
	}

	return e.rateLimitWait()
}

// rateLimitedTurn classifies one failed agent turn (work or closeout): on
// provider exhaustion it arms the executor's gate — so sibling tasks
// fast-refuse instead of probing a spent quota — and returns the
// requeue-able *RateLimitError carrying the parsed wait. The repo gates
// the arm when known (provider isolation per .crushrc); repo-less turns
// fall back to the shared gate. nil means the failure is NOT a rate limit
// and the caller's ordinary wrapping applies.
func (e *AgentExecutor) rateLimitedTurn(ctx context.Context, stage string, repoDir string, runErr error, output string) error {
	wait, ok, resetParse := DetectRateLimitOutcome(output, time.Now())
	if !ok {
		return nil
	}

	// The calibration row for this park records HOW the reset time was
	// parsed (parsed/capped/unparsed) — the wait-cap rules tune from the
	// distribution, so every real detection stamps the sink.
	SetResetParse(ctx, resetParse)

	if repoDir != "" {
		e.armRateLimitRepo(repoDir, wait)
	} else {
		e.armRateLimit(wait)
	}

	rl := RateLimited(fmt.Errorf("%s failed: %w: %s", stage, runErr, tailBytes([]byte(output), 8192)), wait)
	if rle, ok := errors.AsType[*RateLimitError](rl); ok {
		rle.Provider = providerTag(output)
	}

	return rl
}
