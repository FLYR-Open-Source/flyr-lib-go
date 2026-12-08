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

package meter

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/FLYR-Open-Source/flyr-lib-go/internal/config"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/metric/noop"
	"go.opentelemetry.io/otel/sdk/instrumentation"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	"go.opentelemetry.io/otel/sdk/resource"
)

// capturingExporter records the scope and metric names it exports. The reader reuses and
// clears the exported data after Export returns, so the names are copied here.
type capturingExporter struct {
	mu      sync.Mutex
	scopes  map[string]bool
	metrics map[string]bool
}

func (e *capturingExporter) Temporality(sdkmetric.InstrumentKind) metricdata.Temporality {
	return metricdata.CumulativeTemporality
}

func (e *capturingExporter) Aggregation(k sdkmetric.InstrumentKind) sdkmetric.Aggregation {
	return sdkmetric.DefaultAggregationSelector(k)
}

func (e *capturingExporter) Export(_ context.Context, rm *metricdata.ResourceMetrics) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	if e.scopes == nil {
		e.scopes, e.metrics = map[string]bool{}, map[string]bool{}
	}

	for _, sm := range rm.ScopeMetrics {
		e.scopes[sm.Scope.Name] = true
		for _, m := range sm.Metrics {
			e.metrics[m.Name] = true
		}
	}

	return nil
}

func (e *capturingExporter) ForceFlush(context.Context) error { return nil }
func (e *capturingExporter) Shutdown(context.Context) error   { return nil }

func (e *capturingExporter) scopeNames() map[string]bool {
	e.mu.Lock()
	defer e.mu.Unlock()

	return e.scopes
}

func (e *capturingExporter) metricNames() map[string]bool {
	e.mu.Lock()
	defer e.mu.Unlock()

	return e.metrics
}

type fakeProducer struct {
	scope string
	calls *atomic.Int64
}

func (p fakeProducer) Produce(context.Context) ([]metricdata.ScopeMetrics, error) {
	if p.calls != nil {
		p.calls.Add(1)
	}

	return []metricdata.ScopeMetrics{{
		Scope: instrumentationScope(p.scope),
		Metrics: []metricdata.Metrics{{
			Name: p.scope + ".metric",
			Data: metricdata.Gauge[int64]{DataPoints: []metricdata.DataPoint[int64]{{Value: 1}}},
		}},
	}}, nil
}

func TestNewMeterProviderOptions(t *testing.T) {
	ctx := context.Background()

	build := func(opts ...Option) (*sdkmetric.MeterProvider, *capturingExporter) {
		exp := &capturingExporter{}
		mp := newMeterProvider(exp, resource.Empty(), time.Hour, newOptions(opts))
		t.Cleanup(func() { _ = mp.Shutdown(ctx) })

		return mp, exp
	}

	t.Run("WithProducersMetricsReachExporter", func(t *testing.T) {
		mp, exp := build(WithProducers(fakeProducer{scope: "one"}, fakeProducer{scope: "two"}))
		require.NoError(t, mp.ForceFlush(ctx))
		require.Equal(t, map[string]bool{"one": true, "two": true}, exp.scopeNames())
	})

	t.Run("WithReaderOptionsMetricsReachExporter", func(t *testing.T) {
		mp, exp := build(WithReaderOptions(sdkmetric.WithProducer(fakeProducer{scope: "reader"})))
		require.NoError(t, mp.ForceFlush(ctx))
		require.True(t, exp.scopeNames()["reader"])
	})

	t.Run("WithMeterProviderOptionsAreApplied", func(t *testing.T) {
		rename := sdkmetric.NewView(
			sdkmetric.Instrument{Name: "orig"},
			sdkmetric.Stream{Name: "renamed"},
		)
		mp, exp := build(WithMeterProviderOptions(sdkmetric.WithView(rename)))
		c, err := mp.Meter("test").Int64Counter("orig")
		require.NoError(t, err)
		c.Add(ctx, 1)
		require.NoError(t, mp.ForceFlush(ctx))
		require.True(t, exp.metricNames()["renamed"])
		require.False(t, exp.metricNames()["orig"])
	})

	t.Run("NoOptionsKeepsDefaults", func(t *testing.T) {
		mp, exp := build()
		c, err := mp.Meter("test").Int64Counter("plain")
		require.NoError(t, err)
		c.Add(ctx, 1)
		require.NoError(t, mp.ForceFlush(ctx))
		require.Equal(t, map[string]bool{"test": true}, exp.scopeNames())
	})

	t.Run("NilOptionIsIgnored", func(t *testing.T) {
		require.NotPanics(t, func() { newOptions([]Option{nil}) })
	})
}

func TestStartDefaultMeterWithOptions(t *testing.T) {
	ctx := context.Background()

	t.Run("OptionsReachProvider", func(t *testing.T) {
		cfg := config.NewMonitoringConfig()
		cfg.ServiceCfg = "test-service"
		cfg.TestExporterCfg = true

		var calls atomic.Int64
		require.NoError(t, initializeMeterProvider(ctx, cfg, WithProducers(fakeProducer{scope: "x", calls: &calls})))
		require.NoError(t, ShutdownMeterProvider(ctx))
		require.Positive(t, calls.Load())
	})

	t.Run("StartDefaultMeterOptionsReachProvider", func(t *testing.T) {
		config.ResetMonitoringConfig()
		t.Cleanup(config.ResetMonitoringConfig)
		t.Setenv("OTEL_SERVICE_NAME", "test-service")
		t.Setenv("OTEL_EXPORTER_OTLP_TEST", "true")

		var calls atomic.Int64
		_, err := StartDefaultMeter(ctx, WithProducers(fakeProducer{scope: "x", calls: &calls}))
		require.NoError(t, err)
		require.NoError(t, ShutdownMeterProvider(ctx))
		require.Positive(t, calls.Load())
	})

	t.Run("EmptyServiceNameStaysNoop", func(t *testing.T) {
		cfg := config.NewMonitoringConfig()
		cfg.ServiceCfg = ""

		require.NoError(t, initializeMeterProvider(ctx, cfg, WithProducers(fakeProducer{scope: "x"})))
		require.IsType(t, noop.NewMeterProvider(), otel.GetMeterProvider())
	})
}

func instrumentationScope(name string) instrumentation.Scope {
	return instrumentation.Scope{Name: name}
}
