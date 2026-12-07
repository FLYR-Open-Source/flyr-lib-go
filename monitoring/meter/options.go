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
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
)

// Option is a functional option for customising the MeterProvider created by
// [StartDefaultMeter].
//
// Options are applied after the library defaults, so they take precedence on a conflict.
// They have no effect when OTEL_SERVICE_NAME is empty, because a noop MeterProvider is
// installed in that case.
type Option func(*options)

type options struct {
	readerOpts   []sdkmetric.PeriodicReaderOption
	providerOpts []sdkmetric.Option
}

func newOptions(opts []Option) *options {
	o := &options{}
	for _, opt := range opts {
		if opt != nil {
			opt(o)
		}
	}

	return o
}

// WithReaderOptions adds options to the periodic reader that exports the metrics.
// Multiple calls accumulate.
func WithReaderOptions(opts ...sdkmetric.PeriodicReaderOption) Option {
	return func(o *options) {
		o.readerOpts = append(o.readerOpts, opts...)
	}
}

// WithProducers attaches external metric producers to the periodic reader, so their
// metrics are exported together with the ones of the MeterProvider. It is a shorthand for
// [WithReaderOptions] with [sdkmetric.WithProducer].
//
// For example, the OpenTelemetry Go runtime instrumentation needs a producer to emit
// go.schedule.duration and go.memory.gc.pause.duration:
//
//	meter.StartDefaultMeter(ctx, meter.WithProducers(runtime.NewProducer()))
func WithProducers(producers ...sdkmetric.Producer) Option {
	return func(o *options) {
		for _, p := range producers {
			o.readerOpts = append(o.readerOpts, sdkmetric.WithProducer(p))
		}
	}
}

// WithMeterProviderOptions adds options to the MeterProvider, for example views, additional
// readers or an exemplar filter. Multiple calls accumulate.
func WithMeterProviderOptions(opts ...sdkmetric.Option) Option {
	return func(o *options) {
		o.providerOpts = append(o.providerOpts, opts...)
	}
}
