package otel_test

import (
	"context"
	"fmt"
	"log"

	"go.opentelemetry.io/otel/propagation"

	"github.com/zalando/skipper/otel"
)

func ExampleAWSXRayPropagator() {
	// Create a custom X-Ray propagator
	propagator := otel.NewAWSXRayPropagator()

	// Example 1: Extract trace from Root-only header (ALB format)
	carrier := propagation.MapCarrier{
		"X-Amzn-Trace-Id": "Root=1-67891233-abcdef012345678912345678",
	}

	ctx := propagator.Extract(context.Background(), carrier)
	fmt.Printf("Context extracted from Root-only header: %t\n", ctx != context.Background())

	// Example 2: Extract from complete header with Self field
	carrier2 := propagation.MapCarrier{
		"X-Amzn-Trace-Id": "Self=1-67891233-12456789abcdef012345678;Root=1-67891233-abcdef012345678912345678",
	}

	ctx2 := propagator.Extract(context.Background(), carrier2)
	fmt.Printf("Context extracted from complete header: %t\n", ctx2 != context.Background())

	// Example 3: Inject trace back into header
	outputCarrier := propagation.MapCarrier{}
	propagator.Inject(ctx, outputCarrier)
	fmt.Printf("Header injected successfully: %t\n", outputCarrier.Get("X-Amzn-Trace-Id") != "")

	// Output:
	// Context extracted from Root-only header: true
	// Context extracted from complete header: true
	// Header injected successfully: true
}

func ExampleOptions_xray_propagator() {
	// Example showing how to configure OTEL with X-Ray propagator
	options := &otel.Options{
		TracesExporter: "console",
		Propagators:    []string{"xray"},
	}

	// This would be used in your main application startup
	shutdown, err := otel.Init(context.Background(), options)
	if err != nil {
		log.Fatalf("Failed to initialize OTEL: %v", err)
	}
	defer func() {
		if err := shutdown(context.Background()); err != nil {
			log.Printf("Failed to shutdown OTEL: %v", err)
		}
	}()

	fmt.Println("OpenTelemetry initialized with X-Ray propagator")

	// Output:
	// OpenTelemetry initialized with X-Ray propagator
}