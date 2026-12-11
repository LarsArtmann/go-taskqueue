package main

import (
	"context"
	"fmt"
	"os"
	"time"

	cqrsotel "github.com/larsartmann/go-cqrs-lite/otel/v4"
)

// Tracing is off unless the operator opts in: the otel globals stay no-op
// (cqrsotel's contract — zero overhead when unset) and the queue engines
// never touch tracing, so an unconfigured process behaves exactly as
// before. Opting in lights the surfaces that instrument themselves against
// the global tracer — today the readmodel's projectionhost fold worker
// (`cqrs.projection.*` consumer spans per folded fact).
const (
	otelModeOff     = "off"
	otelModeConsole = "console"

	// otelFlushTimeout bounds the shutdown flush so a wedged exporter
	// cannot stall pool teardown.
	otelFlushTimeout = 5 * time.Second
)

// setupTracing reads the TQ_OTEL exporter knob and, when enabled, registers
// global otel providers for the named service. The returned shutdown flushes
// pending spans and releases the providers — always join it into teardown.
// Modes: off|"" (default, no-op), console (pretty spans on stderr).
func setupTracing(service string) (func(context.Context) error, error) {
	mode := os.Getenv("TQ_OTEL")
	if mode == "" || mode == otelModeOff {
		return func(context.Context) error { return nil }, nil
	}

	if mode != otelModeConsole {
		return nil, fmt.Errorf(
			"invalid TQ_OTEL value %q (valid: %s, %s; unset = off)",
			mode, otelModeOff, otelModeConsole,
		)
	}

	provider, err := cqrsotel.Setup(
		cqrsotel.WithService(service, version, ""),
		cqrsotel.WithStdoutExporter(os.Stderr),
	)
	if err != nil {
		return nil, fmt.Errorf("otel setup: %w", err)
	}

	return provider.Shutdown, nil
}

// flushTracing bounds a tracing shutdown with otelFlushTimeout.
func flushTracing(shutdown func(context.Context) error) error {
	ctx, cancel := context.WithTimeout(context.Background(), otelFlushTimeout)
	defer cancel()

	return shutdown(ctx)
}
