package main

import (
	"context"
	"testing"

	"go.opentelemetry.io/otel"
)

func TestSetupTracing(t *testing.T) {
	tests := []struct {
		name    string
		mode    string
		wantErr string
	}{
		{name: "unset is off", mode: ""},
		{name: "explicit off", mode: "off"},
		{name: "console exporter", mode: "console"},
		{
			name:    "unknown mode refused",
			mode:    "otlp",
			wantErr: `invalid TQ_OTEL value "otlp" (valid: off, console; unset = off)`,
		},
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

func TestSetupTracingOffKeepsGlobalsUntouched(t *testing.T) {
	t.Setenv("TQ_OTEL", "")

	tracerBefore := otel.GetTracerProvider()
	meterBefore := otel.GetMeterProvider()

	shutdown, err := setupTracing("tq-test")
	if err != nil {
		t.Fatalf("setupTracing off: %v", err)
	}

	if err := shutdown(context.Background()); err != nil {
		t.Fatalf("shutdown() error: %v", err)
	}

	if otel.GetTracerProvider() != tracerBefore {
		t.Fatal("off mode registered a global tracer provider")
	}

	if otel.GetMeterProvider() != meterBefore {
		t.Fatal("off mode registered a global meter provider")
	}
}

func TestSetupTracingConsoleRegistersGlobals(t *testing.T) {
	t.Setenv("TQ_OTEL", "console")

	tracerBefore := otel.GetTracerProvider()
	meterBefore := otel.GetMeterProvider()

	shutdown, err := setupTracing("tq-test")
	if err != nil {
		t.Fatalf("setupTracing console: %v", err)
	}
	defer func() { _ = shutdown(context.Background()) }()

	if otel.GetTracerProvider() == tracerBefore {
		t.Fatal("console mode did not register a recording global tracer provider")
	}

	if otel.GetMeterProvider() == meterBefore {
		t.Fatal("console mode did not register a recording global meter provider")
	}
}
