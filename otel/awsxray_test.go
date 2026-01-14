package otel

import (
	"context"
	"testing"

	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

func TestAWSXRayPropagator_Extract(t *testing.T) {
	propagator := NewAWSXRayPropagator()

	tests := []struct {
		name        string
		header      string
		expectValid bool
		description string
	}{
		{
			name:        "Root only (ALB format)",
			header:      "Root=1-67891233-abcdef012345678912345678",
			expectValid: true,
			description: "Should extract trace from Root-only header (ALB initial format)",
		},
		{
			name:        "Root and Self (ALB with Self added)",
			header:      "Self=1-67891233-12456789abcdef012345678;Root=1-67891233-abcdef012345678912345678",
			expectValid: true,
			description: "Should extract trace from header with Root and Self fields",
		},
		{
			name:        "Root, Self and custom field",
			header:      "Self=1-67891233-12456789abcdef012345678;Root=1-67891233-abcdef012345678912345678;CalledFrom=app",
			expectValid: true,
			description: "Should extract trace from header with Root, Self and custom fields",
		},
		{
			name:        "Invalid Root format",
			header:      "Root=invalid-trace-id",
			expectValid: false,
			description: "Should not extract trace from invalid Root format",
		},
		{
			name:        "Missing Root field",
			header:      "Self=1-67891233-12456789abcdef012345678",
			expectValid: false,
			description: "Should not extract trace when Root field is missing",
		},
		{
			name:        "Empty header",
			header:      "",
			expectValid: false,
			description: "Should not extract trace from empty header",
		},
		{
			name:        "Root with wrong version",
			header:      "Root=2-67891233-abcdef012345678912345678",
			expectValid: false,
			description: "Should not extract trace from Root with wrong version",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			carrier := propagation.MapCarrier{
				xrayTraceIDHeader: tt.header,
			}

			ctx := propagator.Extract(context.Background(), carrier)
			spanCtx := trace.SpanContextFromContext(ctx)

			if tt.expectValid {
				if !spanCtx.IsValid() {
					t.Errorf("Expected valid span context but got invalid. %s", tt.description)
				}
				if !spanCtx.IsRemote() {
					t.Errorf("Expected remote span context but got local. %s", tt.description)
				}
			} else {
				if spanCtx.IsValid() {
					t.Errorf("Expected invalid span context but got valid. %s", tt.description)
				}
			}
		})
	}
}

func TestAWSXRayPropagator_Inject(t *testing.T) {
	propagator := NewAWSXRayPropagator()

	// Create a test trace ID
	testTraceID := trace.TraceID([16]byte{
		0x67, 0x89, 0x12, 0x33, // timestamp part (first 4 bytes)
		0xab, 0xcd, 0xef, 0x01, 0x23, 0x45, 0x67, 0x89, // id part (remaining 12 bytes)
		0x12, 0x34, 0x56, 0x78,
	})
	testSpanID := trace.SpanID([8]byte{0x12, 0x34, 0x56, 0x78, 0x9a, 0xbc, 0xde, 0xf0})

	spanCtx := trace.NewSpanContext(trace.SpanContextConfig{
		TraceID:    testTraceID,
		SpanID:     testSpanID,
		TraceFlags: trace.FlagsSampled,
	})

	ctx := trace.ContextWithSpanContext(context.Background(), spanCtx)
	carrier := propagation.MapCarrier{}

	propagator.Inject(ctx, carrier)

	header := carrier.Get(xrayTraceIDHeader)
	if header == "" {
		t.Error("Expected X-Amzn-Trace-Id header to be set but it was empty")
	}

	// Verify the header format
	expectedHeader := "Root=1-67891233-abcdef012345678912345678"
	if header != expectedHeader {
		t.Errorf("Expected header %q but got %q", expectedHeader, header)
	}
}

func TestAWSXRayPropagator_RoundTrip(t *testing.T) {
	propagator := NewAWSXRayPropagator()

	// Create original trace context
	originalTraceID := trace.TraceID([16]byte{
		0x67, 0x89, 0x12, 0x33,
		0xab, 0xcd, 0xef, 0x01, 0x23, 0x45, 0x67, 0x89,
		0x12, 0x34, 0x56, 0x78,
	})
	originalSpanID := trace.SpanID([8]byte{0x12, 0x34, 0x56, 0x78, 0x9a, 0xbc, 0xde, 0xf0})

	originalSpanCtx := trace.NewSpanContext(trace.SpanContextConfig{
		TraceID:    originalTraceID,
		SpanID:     originalSpanID,
		TraceFlags: trace.FlagsSampled,
	})

	originalCtx := trace.ContextWithSpanContext(context.Background(), originalSpanCtx)

	// Inject into carrier
	carrier := propagation.MapCarrier{}
	propagator.Inject(originalCtx, carrier)

	// Extract from carrier
	extractedCtx := propagator.Extract(context.Background(), carrier)
	extractedSpanCtx := trace.SpanContextFromContext(extractedCtx)

	// Verify trace ID is preserved
	if !extractedSpanCtx.IsValid() {
		t.Error("Expected valid extracted span context")
	}

	if extractedSpanCtx.TraceID() != originalTraceID {
		t.Errorf("Expected trace ID %s but got %s", originalTraceID, extractedSpanCtx.TraceID())
	}

	if !extractedSpanCtx.IsRemote() {
		t.Error("Expected extracted span context to be remote")
	}
}

func TestParseXRayHeader(t *testing.T) {
	tests := []struct {
		name     string
		header   string
		expected map[string]string
	}{
		{
			name:   "Root only",
			header: "Root=1-67891233-abcdef012345678912345678",
			expected: map[string]string{
				"Root": "1-67891233-abcdef012345678912345678",
			},
		},
		{
			name:   "Root and Self",
			header: "Self=1-67891233-12456789abcdef012345678;Root=1-67891233-abcdef012345678912345678",
			expected: map[string]string{
				"Self": "1-67891233-12456789abcdef012345678",
				"Root": "1-67891233-abcdef012345678912345678",
			},
		},
		{
			name:   "Root, Self and custom field",
			header: "Self=1-67891233-12456789abcdef012345678;Root=1-67891233-abcdef012345678912345678;CalledFrom=app",
			expected: map[string]string{
				"Self":       "1-67891233-12456789abcdef012345678",
				"Root":       "1-67891233-abcdef012345678912345678",
				"CalledFrom": "app",
			},
		},
		{
			name:     "Empty header",
			header:   "",
			expected: map[string]string{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := parseXRayHeader(tt.header)

			if len(result) != len(tt.expected) {
				t.Errorf("Expected %d fields but got %d", len(tt.expected), len(result))
			}

			for key, expectedValue := range tt.expected {
				if actualValue, exists := result[key]; !exists {
					t.Errorf("Expected field %q to exist", key)
				} else if actualValue != expectedValue {
					t.Errorf("Expected field %q to have value %q but got %q", key, expectedValue, actualValue)
				}
			}
		})
	}
}

func TestConvertFromXRayTraceID(t *testing.T) {
	tests := []struct {
		name        string
		xrayID      string
		expectValid bool
	}{
		{
			name:        "Valid X-Ray ID",
			xrayID:      "1-67891233-abcdef012345678912345678",
			expectValid: true,
		},
		{
			name:        "Invalid version",
			xrayID:      "2-67891233-abcdef012345678912345678",
			expectValid: false,
		},
		{
			name:        "Invalid timestamp length",
			xrayID:      "1-6789123-abcdef012345678912345678",
			expectValid: false,
		},
		{
			name:        "Invalid ID length",
			xrayID:      "1-67891233-abcdef01234567891234567",
			expectValid: false,
		},
		{
			name:        "Invalid format",
			xrayID:      "invalid-trace-id",
			expectValid: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := convertFromXRayTraceID(tt.xrayID)

			if tt.expectValid {
				if !result.IsValid() {
					t.Error("Expected valid trace ID but got invalid")
				}
			} else {
				if result.IsValid() {
					t.Error("Expected invalid trace ID but got valid")
				}
			}
		})
	}
}

func TestConvertToXRayTraceID(t *testing.T) {
	// Test valid trace ID conversion
	testTraceID := trace.TraceID([16]byte{
		0x67, 0x89, 0x12, 0x33,
		0xab, 0xcd, 0xef, 0x01, 0x23, 0x45, 0x67, 0x89,
		0x12, 0x34, 0x56, 0x78,
	})

	result := convertToXRayTraceID(testTraceID)
	expected := "1-67891233-abcdef012345678912345678"

	if result != expected {
		t.Errorf("Expected %q but got %q", expected, result)
	}

	// Test invalid (zero) trace ID
	invalidTraceID := trace.TraceID{}
	result = convertToXRayTraceID(invalidTraceID)

	if result != "" {
		t.Errorf("Expected empty string for invalid trace ID but got %q", result)
	}
}