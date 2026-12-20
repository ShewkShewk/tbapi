package tbapi

import (
	"errors"
	"net/url"

	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"
)

type Builder struct {
	hostname       string
	username       string
	password       string
	tracerProvider trace.TracerProvider
	meterProvider  metric.MeterProvider
}

func NewBuilder() *Builder {
	return &Builder{}
}

func (b *Builder) WithHostname(hostname string) *Builder {
	b.hostname = hostname
	return b
}

func (b *Builder) WithUsername(username string) *Builder {
	b.username = username
	return b
}

func (b *Builder) WithPassword(password string) *Builder {
	b.password = password
	return b
}

// WithTracerProvider sets the OpenTelemetry TracerProvider the API records
// spans with. Without it the global provider (otel.GetTracerProvider) is used.
func (b *Builder) WithTracerProvider(tp trace.TracerProvider) *Builder {
	b.tracerProvider = tp
	return b
}

// WithMeterProvider sets the OpenTelemetry MeterProvider the API records
// metrics with. Without it the global provider (otel.GetMeterProvider) is used.
func (b *Builder) WithMeterProvider(mp metric.MeterProvider) *Builder {
	b.meterProvider = mp
	return b
}

func (b *Builder) Build() (*TabroomApi, error) {
	err := b.validate()
	if err != nil {
		return nil, err
	}
	parsed, err := url.Parse(b.hostname)
	if err != nil {
		return nil, err
	}
	return &TabroomApi{
		username:  b.username,
		password:  b.password,
		client:    newDefaultHttpClient(*parsed, b.tracerProvider, b.meterProvider),
		telemetry: newTelemetry(b.tracerProvider, b.meterProvider),
	}, nil
}

func (b *Builder) validate() error {
	if b.hostname == "" {
		return errors.New("missing API URL in builder")
	}
	if b.username == "" {
		return errors.New("missing username in builder")
	}
	if b.password == "" {
		return errors.New("missing password in builder")
	}
	return nil
}
