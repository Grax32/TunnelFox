package tracing

import (
	"context"
	"log"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.24.0"
)

// InitTracing initializes OpenTelemetry tracing with OTLP HTTP exporter
func InitTracing(serviceName string) (func(context.Context) error, error) {
	ctx := context.Background()

	// Create resource with service name
	res, err := resource.New(ctx,
		resource.WithAttributes(
			semconv.ServiceNameKey.String(serviceName),
		),
	)
	if err != nil {
		return nil, err
	}

	// Create OTLP HTTP exporter (AI Toolkit listens on http://localhost:4318)
	exporter, err := otlptracehttp.New(ctx,
		otlptracehttp.WithEndpoint("localhost:4318"),
		otlptracehttp.WithInsecure(),
	)
	if err != nil {
		return nil, err
	}

	// Create trace provider
	tp := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(exporter),
		sdktrace.WithResource(res),
	)

	// Set global trace provider
	otel.SetTracerProvider(tp)

	log.Printf("Tracing initialized for service: %s (OTLP endpoint: http://localhost:4318)", serviceName)

	// Return shutdown function
	return tp.Shutdown, nil
}

// Tracer returns a tracer for the given name
func Tracer(name string) func() {
	tracer := otel.Tracer(name)
	_, span := tracer.Start(context.Background(), name)
	return func() {
		span.End()
	}
}
