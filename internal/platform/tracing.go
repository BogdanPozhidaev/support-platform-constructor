package platform

import (
	"context"
	"errors"
	"net/url"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/sdk/resource"
	sdk "go.opentelemetry.io/otel/sdk/trace"
)

func tracing(ctx context.Context, service, endpoint string, local bool) (func(), error) {
	if endpoint == "" {
		return func() {}, nil
	}
	u, e := url.Parse(endpoint)
	if e != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Scheme != "https" && !(local && u.Scheme == "http") {
		return nil, errors.New("invalid telemetry endpoint")
	}
	exporter, e := otlptracehttp.New(ctx, otlptracehttp.WithEndpointURL(endpoint))
	if e != nil {
		return nil, errors.New("telemetry initialization failed")
	}
	provider := sdk.NewTracerProvider(sdk.WithBatcher(exporter), sdk.WithSampler(sdk.TraceIDRatioBased(0.1)), sdk.WithResource(resource.NewSchemaless(attribute.String("service.name", "support-"+service))))
	otel.SetTracerProvider(provider)
	return func() {
		stop, end := context.WithTimeout(context.Background(), 3*time.Second)
		defer end()
		provider.Shutdown(stop)
	}, nil
}
