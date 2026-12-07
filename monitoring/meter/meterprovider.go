// MIT License
//
// Copyright (c) 2025 FLYR, Inc.
//
// Permission is hereby granted, free of charge, to any person obtaining a copy
// of this software and associated documentation files (the "Software"), to deal
// in the Software without restriction, including without limitation the rights
// to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
// copies of the Software, and to permit persons to whom the Software is
// furnished to do so, subject to the following conditions:
//
// The above copyright notice and this permission notice shall be included in all
// copies or substantial portions of the Software.
//
// THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
// IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
// FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
// AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
// LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
// OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
// SOFTWARE.

package meter // import "github.com/FLYR-Open-Source/flyr-lib-go/monitoring/meter"

import (
	"context"
	"errors"
	"time"

	"github.com/FLYR-Open-Source/flyr-lib-go/internal/config"
	"go.opentelemetry.io/otel"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetricgrpc"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetrichttp"
	"go.opentelemetry.io/otel/exporters/stdout/stdoutmetric"
	"go.opentelemetry.io/otel/metric/noop"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
)

// ErrMetricsProviderNotInitialized is returned when the metrics provider is not initialized
var ErrMetricsProviderNotInitialized = errors.New("metrics provider not initialized")

// ErrExporterProtocolNotSupported is returned when the exporter protocol is not supported
var ErrExporterProtocolNotSupported = errors.New("exporter protocol not supported")

// getExporter returns an OTLP exporter based on the exporter protocol.
// If the exporter protocol is not supported, it returns nil.
//
// Valid values are:
//
// - grpc to use OTLP/gRPC
//
// - http/protobuf to use OTLP/HTTP + protobuf
func getExporter(ctx context.Context, cfg config.MonitoringConfig) (sdkmetric.Exporter, error) {
	// If the the test flag is enabled, return a new stdout exporter
	if cfg.IsTestExporter() {
		return stdoutmetric.New(stdoutmetric.WithPrettyPrint())
	}

	switch cfg.ExporterMetricsProtocol() {
	case "grpc":
		return otlpmetricgrpc.New(ctx)
	case "http/protobuf":
		return otlpmetrichttp.New(ctx)
	default:
		return nil, ErrExporterProtocolNotSupported
	}
}

// initializeMeterProvider creates and configures a new OpenTelemetry MeterProvider.
//
// This function initializes a MeterProvider with the specified configuration,
// including a resource that describes the service, version, environment, and tenant.
// This MeterProvider is also set as the global meter provider for OpenTelemetry.
//
// Caller supplied options are applied after the defaults. It returns an error if any occurred.
func initializeMeterProvider(ctx context.Context, cfg config.Monitoring, opts ...Option) error {
	if cfg.Service() == "" {
		otel.SetMeterProvider(noop.NewMeterProvider())
		return nil
	}

	exporter, err := getExporter(ctx, cfg)
	if err != nil {
		otel.SetMeterProvider(noop.NewMeterProvider())
		return err
	}

	resourceInfo, err := resource.New(
		ctx,
		resource.WithFromEnv(),
		resource.WithTelemetrySDK(),
		resource.WithContainer(),
		resource.WithHost(),
		resource.WithAttributes(
			attribute.String(config.EXPORTER_PROTOCOL, cfg.ExporterMetricsProtocol()),
		),
	)
	if err != nil {
		otel.SetMeterProvider(noop.NewMeterProvider())
		return err
	}

	otel.SetMeterProvider(newMeterProvider(exporter, resourceInfo, cfg.MetricsInterval(), newOptions(opts)))

	return nil
}

// newMeterProvider builds the MeterProvider with a periodic reader around the exporter.
// The caller options come after the defaults, so they win on a conflict.
func newMeterProvider(exporter sdkmetric.Exporter, res *resource.Resource, interval time.Duration, o *options) *sdkmetric.MeterProvider {
	readerOpts := append([]sdkmetric.PeriodicReaderOption{sdkmetric.WithInterval(interval)}, o.readerOpts...)

	providerOpts := append([]sdkmetric.Option{
		sdkmetric.WithReader(sdkmetric.NewPeriodicReader(exporter, readerOpts...)),
		sdkmetric.WithResource(res),
	}, o.providerOpts...)

	return sdkmetric.NewMeterProvider(providerOpts...)
}

// ShutdownMeterProvider gracefully shuts down the global MeterProvider.
func ShutdownMeterProvider(ctx context.Context) error {
	mt := otel.GetMeterProvider()

	if mt == nil {
		return ErrMetricsProviderNotInitialized
	}

	mp, ok := mt.(*sdkmetric.MeterProvider)
	if !ok {
		return nil
	}

	return mp.Shutdown(ctx)
}
