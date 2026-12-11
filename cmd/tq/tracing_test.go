package main

import (
	"context"
	"testing"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/metric/noop"
	trace_noop "go.opentelemetry.io/otel/trace/noop"
)

func TestSetupTracing(t *testing.T) {
	t.Cleanup(func() {
		otel.SetTracerProvider(trace_noop.NewTracerProvider())
		otel.SetMeterProvider(noop.NewMeterProvider())
	})

	tests := []struct {
		name    string
		mode    string
		wantErr string
	}{
		{name: "unset is off", mode: ""},
		{name: "explicit off", mode: "off"},
		{name: "console exporter", mode: "console"},
		{name: "unknown mode refused", mode: "otlp", wantErr: `invalid TQ_OTEL value "otlp" (valid: off, console; unset = off)`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("TQ_OTEL", tt.mode)

			shutdown, err := setupTracing("tq-test")
			if tt.wantErr != "" {
				if err == nil {
					t.Fatalf("setupTracing(%q) = nil error, want %q", tt.mode, tt.wantErr)
				}
				if err.Error() != tt.wantErr {
					t.Fatalf("setupTracing(%q) error = %q, want %q", tt.mode, err.Error(), tt.wantErr)
				}

				return
			}

			if err != nil {
				t.Fatalf("setupTracing(%q) unexpected error: %v", tt.mode, err)
			}
			if shutdown == nil {
				t.Fatal("setupTracing returned nil shutdown func")
			}
			if err := shutdown(context.Background()); err != nil {
				t.Fatalf("shutdown() error: %v", err)
			}
		})
	}
}

func TestSetupTracingOffKeepsNoopGlobal(t *testing.T) {
	t.Setenv("TQ_OTEL", "")

	shutdown, err := setupTracing("tq-test")
	if err != nil {
		t.Fatalf("setupTracing off: %v", err)
	}
	if err := shutdown(context.Background()); err != nil {
		t.Fatalf("shutdown() error: %v", err)
	}

	if _, isNoop := otel.GetTracerProvider().(*trace_noop.TracerProvider); !isNoop {
		t.Fatal("off mode registered a global tracer provider")
	}
}

func TestSetupTracingConsoleRegistersGlobal(t *testing.T) {
	t.Setenv("TQ_OTEL", "console")

	shutdown, err := setupTracing("tq-test")
	if err != nil {
		t.Fatalf("setupTracing console: %v", err)
	}
	defer func() { _ = shutdown(context.Background()) }()

	if _, isNoop := otel.GetTracerProvider().(*trace_noop.TracerProvider); isNoop {
		t.Fatal("console mode did not register a recording global tracer provider")
	}
}
