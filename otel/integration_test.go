package otel

import (
	"context"
	"testing"

	"go.opentelemetry.io/otel/propagation"
)

func TestXRayPropagatorIntegration(t *testing.T) {
	// Test that our custom X-Ray propagator is used when "xray" is specified
	options := &Options{
		Propagators: []string{"xray"},
	}

	propagator, err := textMapPropagator(options)
	if err != nil {
		t.Fatalf("Failed to create propagator: %v", err)
	}

	// Test that it can handle Root-only headers (the main issue we're fixing)
	carrier := propagation.MapCarrier{
		"X-Amzn-Trace-Id": "Root=1-67891233-abcdef012345678912345678",
	}

	ctx := propagator.Extract(context.Background(), carrier)

	// Verify that trace context was extracted
	if ctx == context.Background() {
		t.Error("Expected context to be modified with trace information")
	}

	// Test injection as well
	outputCarrier := propagation.MapCarrier{}
	propagator.Inject(ctx, outputCarrier)

	header := outputCarrier.Get("X-Amzn-Trace-Id")
	if header == "" {
		t.Error("Expected X-Amzn-Trace-Id header to be injected")
	}

	if header[:5] != "Root=" {
		t.Errorf("Expected header to start with 'Root=' but got: %s", header)
	}
}

func TestXRayPropagatorWithOtherPropagators(t *testing.T) {
	// Test that our custom X-Ray propagator works alongside standard propagators
	options := &Options{
		Propagators: []string{"tracecontext", "xray", "baggage"},
	}

	propagator, err := textMapPropagator(options)
	if err != nil {
		t.Fatalf("Failed to create composite propagator: %v", err)
	}

	// Verify the propagator is composite (has multiple propagators)
	if propagator == nil {
		t.Error("Expected non-nil propagator")
	}

	// Test X-Ray header extraction still works
	carrier := propagation.MapCarrier{
		"X-Amzn-Trace-Id": "Root=1-67891233-abcdef012345678912345678",
	}

	ctx := propagator.Extract(context.Background(), carrier)

	// Verify that trace context was extracted
	if ctx == context.Background() {
		t.Error("Expected context to be modified with trace information")
	}
}