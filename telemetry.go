package tbapi

import (
	"context"
	"errors"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	semconv "go.opentelemetry.io/otel/semconv/v1.45.0"
	"go.opentelemetry.io/otel/trace"
)

// instrumentationName identifies this library as the OpenTelemetry
// instrumentation scope of the spans and metrics it records.
const instrumentationName = "github.com/ShewkShewk/tbapi"

// Attribute keys recorded on tbapi spans and metrics.
const (
	attrTournamentID = attribute.Key("tbapi.tournament.id")
	attrStudentID    = attribute.Key("tbapi.student.id")
	attrLoginReason  = attribute.Key("tbapi.login.reason")
)

// Reasons for logging in, recorded as tbapi.login.reason.
const (
	loginReasonInitial        = "initial"
	loginReasonSessionExpired = "session_expired"
)

// telemetry holds the tracer and instruments a TabroomApi records with. Its
// zero value is usable: it falls back to the global OpenTelemetry providers.
type telemetry struct {
	tracer trace.Tracer
	logins metric.Int64Counter
}

// newTelemetry builds the telemetry for the given providers; a nil provider
// means the global one registered with otel.SetTracerProvider or
// otel.SetMeterProvider, which is a no-op until the application sets one.
func newTelemetry(tp trace.TracerProvider, mp metric.MeterProvider) telemetry {
	if tp == nil {
		tp = otel.GetTracerProvider()
	}
	if mp == nil {
		mp = otel.GetMeterProvider()
	}
	logins, err := mp.Meter(instrumentationName).Int64Counter(
		"tbapi.logins",
		metric.WithDescription("Number of logins to Tabroom, by reason and outcome."),
		metric.WithUnit("{login}"),
	)
	if err != nil {
		otel.Handle(err)
	}
	return telemetry{
		tracer: tp.Tracer(instrumentationName),
		logins: logins,
	}
}

func (t telemetry) startSpan(ctx context.Context, name string, attrs ...attribute.KeyValue) (context.Context, trace.Span) {
	tracer := t.tracer
	if tracer == nil {
		tracer = otel.Tracer(instrumentationName)
	}
	return tracer.Start(ctx, name, trace.WithSpanKind(trace.SpanKindInternal), trace.WithAttributes(attrs...))
}

// recordLogin counts a login attempt; a failed one carries error.type.
func (t telemetry) recordLogin(ctx context.Context, reason string, err error) {
	if t.logins == nil {
		return
	}
	attrs := []attribute.KeyValue{attrLoginReason.String(reason)}
	if err != nil {
		attrs = append(attrs, semconv.ErrorTypeKey.String(errorType(err)))
	}
	t.logins.Add(ctx, 1, metric.WithAttributes(attrs...))
}

// endSpan records err, if any, on span and ends it.
func endSpan(span trace.Span, err error) {
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		span.SetAttributes(semconv.ErrorTypeKey.String(errorType(err)))
	}
	span.End()
}

// errorType is a low-cardinality description of err for the error.type
// attribute: the library's sentinel errors by name, anything else as _OTHER.
func errorType(err error) string {
	switch {
	case errors.Is(err, ErrNotAuthenticated):
		return "not_authenticated"
	case errors.Is(err, ErrAccessDenied):
		return "access_denied"
	case errors.Is(err, context.Canceled):
		return "canceled"
	case errors.Is(err, context.DeadlineExceeded):
		return "deadline_exceeded"
	}
	return "_OTHER"
}
