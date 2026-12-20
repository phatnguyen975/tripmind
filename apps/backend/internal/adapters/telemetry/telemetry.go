// Package telemetry builds the process logger, tracer and meter providers and
// exports them through OTLP/HTTP when an endpoint is configured.
package telemetry

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"sync"

	"go.opentelemetry.io/contrib/bridges/otelslog"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploghttp"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetrichttp"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/metric"
	sdklog "go.opentelemetry.io/otel/sdk/log"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

// ServiceName identifies the backend in logs and telemetry resources.
const ServiceName = "tripmind-backend"

const instrumentationName = "github.com/phatnguyen975/tripmind/backend"

// Options configures New. An empty Endpoint disables export.
type Options struct {
	Endpoint string
	Headers  map[string]string
	// Version is the build revision recorded as service.version.
	Version string
	// Stdout receives the local JSON log lines.
	Stdout io.Writer
	// HTTPClient optionally replaces the exporters' client, for example to
	// trust a test receiver's certificate.
	HTTPClient *http.Client
}

// Telemetry owns the process providers.
type Telemetry struct {
	Logger         *slog.Logger
	TracerProvider trace.TracerProvider
	MeterProvider  metric.MeterProvider

	local    *slog.Logger
	logs     *sdklog.LoggerProvider
	shutdown []func(context.Context) error
}

// New builds the providers without installing them globally. Without an
// endpoint no exporter is created, so nothing leaves the process and only
// local JSON logs are written.
func New(opts Options) (*Telemetry, error) {
	if opts.Endpoint == "" {
		return build(opts.Stdout, opts.Version, nil, nil, nil), nil
	}
	ctx := context.Background()
	traceOptions := []otlptracehttp.Option{
		otlptracehttp.WithEndpointURL(opts.Endpoint + "/v1/traces"), otlptracehttp.WithHeaders(opts.Headers),
	}
	metricOptions := []otlpmetrichttp.Option{
		otlpmetrichttp.WithEndpointURL(opts.Endpoint + "/v1/metrics"), otlpmetrichttp.WithHeaders(opts.Headers),
	}
	logOptions := []otlploghttp.Option{
		otlploghttp.WithEndpointURL(opts.Endpoint + "/v1/logs"), otlploghttp.WithHeaders(opts.Headers),
	}
	if opts.HTTPClient != nil {
		traceOptions = append(traceOptions, otlptracehttp.WithHTTPClient(opts.HTTPClient))
		metricOptions = append(metricOptions, otlpmetrichttp.WithHTTPClient(opts.HTTPClient))
		logOptions = append(logOptions, otlploghttp.WithHTTPClient(opts.HTTPClient))
	}
	// Exporter errors can echo the endpoint, so callers only see the setting.
	spans, err := otlptracehttp.New(ctx, traceOptions...)
	if err != nil {
		return nil, errors.New("cannot configure OTLP trace export from OTEL_EXPORTER_OTLP_ENDPOINT")
	}
	metrics, err := otlpmetrichttp.New(ctx, metricOptions...)
	if err != nil {
		return nil, errors.New("cannot configure OTLP metric export from OTEL_EXPORTER_OTLP_ENDPOINT")
	}
	logs, err := otlploghttp.New(ctx, logOptions...)
	if err != nil {
		return nil, errors.New("cannot configure OTLP log export from OTEL_EXPORTER_OTLP_ENDPOINT")
	}
	return build(opts.Stdout, opts.Version, sdktrace.NewBatchSpanProcessor(spans),
		sdkmetric.NewPeriodicReader(metrics), sdklog.NewBatchProcessor(logs)), nil
}

func build(stdout io.Writer, version string, spans sdktrace.SpanProcessor, reader sdkmetric.Reader, logs sdklog.Processor) *Telemetry {
	if stdout == nil {
		stdout = io.Discard
	}
	res := resource.NewSchemaless(
		attribute.String("service.name", ServiceName),
		attribute.String("service.version", version),
	)
	traceOptions := []sdktrace.TracerProviderOption{sdktrace.WithResource(res), sdktrace.WithIDGenerator(newRunTraceIDs())}
	if spans != nil {
		traceOptions = append(traceOptions, sdktrace.WithSpanProcessor(spans))
	}
	metricOptions := []sdkmetric.Option{sdkmetric.WithResource(res)}
	if reader != nil {
		metricOptions = append(metricOptions, sdkmetric.WithReader(reader))
	}
	tracerProvider := sdktrace.NewTracerProvider(traceOptions...)
	meterProvider := sdkmetric.NewMeterProvider(metricOptions...)
	local := slog.New(slog.NewJSONHandler(stdout, &slog.HandlerOptions{Level: slog.LevelInfo}).
		WithAttrs([]slog.Attr{slog.String("service", ServiceName)}))
	tel := &Telemetry{
		Logger: local, TracerProvider: tracerProvider, MeterProvider: meterProvider, local: local,
		shutdown: []func(context.Context) error{tracerProvider.Shutdown, meterProvider.Shutdown},
	}
	if logs != nil {
		tel.logs = sdklog.NewLoggerProvider(sdklog.WithResource(res), sdklog.WithProcessor(logs))
		tel.Logger = slog.New(slog.NewMultiHandler(local.Handler(),
			otelslog.NewHandler(instrumentationName, otelslog.WithLoggerProvider(tel.logs))))
		tel.shutdown = append(tel.shutdown, tel.logs.Shutdown)
	}
	return tel
}

// Install makes the providers the process defaults for slog and OpenTelemetry.
func (t *Telemetry) Install() {
	otel.SetTracerProvider(t.TracerProvider)
	otel.SetMeterProvider(t.MeterProvider)
	if t.logs != nil {
		otel.SetLoggerProvider(t.logs)
	}
	// Export errors go to stdout only: sending them through the OTLP logger
	// would loop while the receiver is down, and their text can carry the
	// endpoint or a response body.
	local := t.local
	otel.SetErrorHandler(otel.ErrorHandlerFunc(func(error) {
		local.Warn("telemetry export failed")
	}))
	slog.SetDefault(t.Logger)
}

// Shutdown flushes buffered telemetry until ctx ends. The providers flush in
// parallel so one unreachable signal path does not use up the others' time.
func (t *Telemetry) Shutdown(ctx context.Context) error {
	var (
		wait   sync.WaitGroup
		failed sync.Once
		result error
	)
	for _, shutdown := range t.shutdown {
		wait.Go(func() {
			if shutdown(ctx) != nil {
				failed.Do(func() { result = errors.New("telemetry was not fully flushed before shutdown ended") })
			}
		})
	}
	wait.Wait()
	return result
}
