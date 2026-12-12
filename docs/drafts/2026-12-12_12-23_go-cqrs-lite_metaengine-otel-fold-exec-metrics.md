> [!NOTE]
> This filing was drafted by GLM-5.3-flash via Crush from an AI-run investigation (go-taskqueue's F004 waiver re-litigation, 2026-12-12), not at my request.
>
> - [ ] MANUALLY REVIEWED by `@Lars Artmann` at `[<date-time>]`

(All `file:line` cites against go-cqrs-lite `6115f036a`.)

## Problem

The engine tier has the seam but not the recorder. `metaengine.Hooks.OnFold`/`OnExecute` fire with collection, event type, fold kind, read pattern, duration and error (`metaengine/v4/observability.go:22,32`), and `metaengine.MetricsRecorder` + `WithMetrics` exist (`metaengine/v4/observability.go:110-136`) — but nothing in the library implements them over OTel. The only engine-tier instruments today are `otelobserver`'s health-transition counters (`cqrs.metaengine.quarantine.total`, `reactivate.total`, `probe.total`, `catchup.total`, `catchup.replayed` — `metaengine/otelobserver/v4/observer.go:38-42`).

So a consumer running `metaengine.Store` without an event bus that wants Prometheus series for fold/exec latency hand-rolls a hooks adapter, per consumer. The bus tier already ships the pattern: `middleware.NewOTelMetricsRecorder` creates `cqrs.operation.duration` (Float64Histogram, unit `ms`) + `cqrs.operation.count` (`middleware/v4/metrics_otel.go:32-50`), and `prometheus.Setup(prometheus.WithViews(cqrsotel.NewCQRSViews()...))` exposes OTel instruments as `/metrics` series.

## Goal

As an engine-tier consumer with no bus, I want to attach one module and get fold/exec latency histograms as Prometheus series:

```go
provider, handler, _ := prometheus.Setup(prometheus.WithViews(cqrsotel.NewCQRSViews()...))
otel.SetMeterProvider(provider.AsMeterProvider())
otelobserver.Attach(store, provider.AsMeterProvider().Meter("cqrs")) // existing health counters
// proposed: the same attach surface also records
//   cqrs.metaengine.fold    — per fold: collection, event type, kind, outcome
//   cqrs.metaengine.execute — per Execute: collection, pattern, outcome
```

First consumer: go-taskqueue's F004 waiver names exactly this as its re-open condition — engine-tier adoption without a bus and without hand-rolled hooks adapters; without it the waiver runs to 2027-06-01.

## Design

Two surfaces that land the same series — either is fine:

- **Extend `metaengine/otelobserver/v4`** (its package doc calls the module "the bridge between metaengine's typed hooks and an OTel meter"): add the two `Float64Histogram` instruments (unit `ms`, outcome attribute `ok|fail`) to `New`/`Hooks()`; `Attach` already merges via `CurrentHooks().Merge` (`metaengine/v4/hooks.go:24`), so the histograms compose with each other and with anything else on the store.
- **OR implement `metaengine.MetricsRecorder` over a `cqrsotel.Meter`** if the existing seam is the preferred home — same series, same composition.

The `cqrs.` prefix means `cqrsotel.NewCQRSViews()`'s explicit buckets (0.05–10000, i.e. 0.05 ms–10 s at the bus tier's `ms` unit — `otel/v4/views.go:21-34`, `otel/v4/types.go:125-127`) apply with no new views, and the Prometheus exporter turns the names into `cqrs_metaengine_fold_*` / `cqrs_metaengine_execute_*`.

One adjacent fix worth folding in: `metaengine.WithMetrics` REPLACES the store's hooks instead of merging — it preserves only `Logger` and `SlowQueryThreshold` (`metaengine/v4/observability.go:122-136`) — so `Attach` followed by `WithMetrics` silently drops the observer's `OnQuarantined`/`OnProbe`/`OnCatchUp`. The observer's doc promises the composition ("Attach merges with any hooks already configured on the store, so a metrics recorder (metaengine.WithMetrics) and this observer compose" — `metaengine/otelobserver/v4/observer.go:13-14`), but it only holds in one order. Merging via `CurrentHooks().Merge` there would make the promise order-independent.

## To verify

- Observer-module test: attach over a store, one fold + one Execute, assert histogram data points with the attribute sets (manual-reader pattern like `metaengine/otelobserver/v4/observer_test.go`).
- Consumer smoke: `prometheus.Setup` + `NewCQRSViews()` + Attach → scrape the handler → `cqrs_metaengine_fold_bucket` and `cqrs_metaengine_execute_bucket` series exist.

💘 Generated with Crush
