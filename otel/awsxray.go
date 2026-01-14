package otel

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

const (
	xrayTraceIDHeader = "X-Amzn-Trace-Id"
	rootFieldKey      = "Root"
	selfFieldKey      = "Self"
)

// xrayTraceIDRegex matches the X-Ray trace ID format: version-time-id
var xrayTraceIDRegex = regexp.MustCompile(`^1-[0-9a-f]{8}-[0-9a-f]{24}$`)

// AWSXRayPropagator implements the AWS X-Ray trace propagation format.
// It can handle both Root-only headers (from ALB) and complete headers with Self field.
type AWSXRayPropagator struct{}

// NewAWSXRayPropagator returns a new AWSXRayPropagator.
func NewAWSXRayPropagator() *AWSXRayPropagator {
	return &AWSXRayPropagator{}
}

// Inject sets the AWS X-Ray trace header into the carrier.
func (x *AWSXRayPropagator) Inject(ctx context.Context, carrier propagation.TextMapCarrier) {
	sc := trace.SpanContextFromContext(ctx)
	if !sc.IsValid() {
		return
	}

	// Convert OpenTelemetry trace ID to X-Ray format
	xrayTraceID := convertToXRayTraceID(sc.TraceID())
	if xrayTraceID == "" {
		return
	}

	// Create X-Ray header with Root field
	header := fmt.Sprintf("Root=%s", xrayTraceID)
	carrier.Set(xrayTraceIDHeader, header)
}

// Extract reads the AWS X-Ray trace header from the carrier and returns a context.
func (x *AWSXRayPropagator) Extract(ctx context.Context, carrier propagation.TextMapCarrier) context.Context {
	header := carrier.Get(xrayTraceIDHeader)
	if header == "" {
		return ctx
	}

	// Parse the header to extract trace information
	fields := parseXRayHeader(header)
	rootField, exists := fields[rootFieldKey]
	if !exists {
		return ctx
	}

	// Validate and convert X-Ray trace ID to OpenTelemetry format
	if !xrayTraceIDRegex.MatchString(rootField) {
		return ctx
	}

	traceID := convertFromXRayTraceID(rootField)
	if !traceID.IsValid() {
		return ctx
	}

	// Create a new span context with the extracted trace ID
	// Use a non-zero span ID since zero span ID makes the context invalid
	spanID := trace.SpanID([8]byte{0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x01})
	spanCtx := trace.NewSpanContext(trace.SpanContextConfig{
		TraceID:    traceID,
		SpanID:     spanID,
		TraceFlags: trace.FlagsSampled,
		Remote:     true,
	})

	return trace.ContextWithRemoteSpanContext(ctx, spanCtx)
}

// Fields returns the keys whose values are set with Inject.
func (x *AWSXRayPropagator) Fields() []string {
	return []string{xrayTraceIDHeader}
}

// parseXRayHeader parses the X-Amzn-Trace-Id header and returns a map of fields.
// Supports formats like:
//   - Root=1-67891233-abcdef012345678912345678
//   - Self=1-67891233-12456789abcdef012345678;Root=1-67891233-abcdef012345678912345678
//   - Self=1-67891233-12456789abcdef012345678;Root=1-67891233-abcdef012345678912345678;CalledFrom=app
func parseXRayHeader(header string) map[string]string {
	fields := make(map[string]string)

	// Split by semicolon to get individual fields
	parts := strings.Split(header, ";")

	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}

		// Split by equals sign to get key-value pairs
		kv := strings.SplitN(part, "=", 2)
		if len(kv) == 2 {
			key := strings.TrimSpace(kv[0])
			value := strings.TrimSpace(kv[1])
			fields[key] = value
		}
	}

	return fields
}

// convertFromXRayTraceID converts an X-Ray trace ID to OpenTelemetry trace ID.
// X-Ray format: 1-{8-hex-timestamp}-{24-hex-id}
// OpenTelemetry format: 32 hex characters (16 bytes)
func convertFromXRayTraceID(xrayID string) trace.TraceID {
	parts := strings.Split(xrayID, "-")
	if len(parts) != 3 || parts[0] != "1" {
		return trace.TraceID{}
	}

	timestamp := parts[1]
	id := parts[2]

	if len(timestamp) != 8 || len(id) != 24 {
		return trace.TraceID{}
	}

	// Combine timestamp and id to create 32-character hex string
	otelTraceIDStr := timestamp + id

	// Convert hex string to TraceID
	traceIDBytes, err := parseHexToBytes(otelTraceIDStr)
	if err != nil || len(traceIDBytes) != 16 {
		return trace.TraceID{}
	}

	var traceID trace.TraceID
	copy(traceID[:], traceIDBytes)
	return traceID
}

// parseHexToBytes converts a hex string to bytes
func parseHexToBytes(hexStr string) ([]byte, error) {
	if len(hexStr)%2 != 0 {
		return nil, fmt.Errorf("hex string must have even length")
	}

	bytes := make([]byte, len(hexStr)/2)
	for i := 0; i < len(bytes); i++ {
		b, err := strconv.ParseUint(hexStr[i*2:i*2+2], 16, 8)
		if err != nil {
			return nil, err
		}
		bytes[i] = byte(b)
	}
	return bytes, nil
}

// convertToXRayTraceID converts an OpenTelemetry trace ID to X-Ray format.
// OpenTelemetry format: 32 hex characters (16 bytes)
// X-Ray format: 1-{8-hex-timestamp}-{24-hex-id}
func convertToXRayTraceID(traceID trace.TraceID) string {
	if !traceID.IsValid() {
		return ""
	}

	// Convert trace ID to hex string
	hexStr := traceID.String()
	if len(hexStr) != 32 {
		return ""
	}

	// Extract timestamp (first 8 chars) and id (remaining 24 chars)
	timestamp := hexStr[:8]
	id := hexStr[8:]

	return fmt.Sprintf("1-%s-%s", timestamp, id)
}