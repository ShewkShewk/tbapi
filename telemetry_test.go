package tbapi

import (
	"context"
	"strings"
	"testing"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

type telemetryHarness struct {
	spans  *tracetest.SpanRecorder
	reader *sdkmetric.ManualReader
	tp     *sdktrace.TracerProvider
	api    *TabroomApi
}

func newTelemetryHarness(t *testing.T, scenario, username, password string) *telemetryHarness {
	t.Helper()
	server, _, err := getTestServer(scenario)
	if err != nil {
		t.Fatalf("unable to start up test server %v", err)
	}
	t.Cleanup(server.Close)

	spans := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(spans))
	reader := sdkmetric.NewManualReader()
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))

	api, err := NewBuilder().
		WithHostname(server.URL).
		WithUsername(username).
		WithPassword(password).
		WithTracerProvider(tp).
		WithMeterProvider(mp).
		Build()
	if err != nil {
		t.Fatalf("unable to build api: %v", err)
	}
	return &telemetryHarness{spans: spans, reader: reader, tp: tp, api: api}
}

func TestTelemetryRelogin(t *testing.T) {
	h := newTelemetryHarness(t, "test_scenarios/end_to_end/get_student_data_relogin.json", "right_username", "right_password")

	// The caller's own span: everything tbapi records must join its trace.
	ctx, parent := h.tp.Tracer("test").Start(t.Context(), "caller")
	if _, err := h.api.GetStudentData(ctx, 4166886); err != nil {
		t.Fatalf("GetStudentData: %v", err)
	}
	parent.End()

	ended := h.spans.Ended()
	for _, s := range ended {
		if s.SpanContext().TraceID() != parent.SpanContext().TraceID() {
			t.Errorf("span %q is not in the caller's trace", s.Name())
		}
		for _, kv := range s.Attributes() {
			if strings.Contains(kv.Value.Emit(), "right_password") {
				t.Errorf("span %q leaks the password in %s", s.Name(), kv.Key)
			}
		}
	}

	root := findSpan(t, ended, "tbapi.GetStudentData")
	if root.Parent().SpanID() != parent.SpanContext().SpanID() {
		t.Errorf("tbapi.GetStudentData is not a child of the caller's span")
	}
	if got := attr(root.Attributes(), attrStudentID); got != "4166886" {
		t.Errorf("tbapi.student.id = %q, want 4166886", got)
	}
	if root.Status().Code == codes.Error {
		t.Errorf("tbapi.GetStudentData status = error, want unset")
	}
	if !hasEvent(root, "tbapi.session_expired") {
		t.Errorf("tbapi.GetStudentData has no tbapi.session_expired event")
	}

	var reasons []string
	for _, s := range ended {
		if s.Name() != "tbapi.login" {
			continue
		}
		if s.Parent().SpanID() != root.SpanContext().SpanID() {
			t.Errorf("tbapi.login is not a child of tbapi.GetStudentData")
		}
		reasons = append(reasons, attr(s.Attributes(), attrLoginReason))
	}
	if strings.Join(reasons, ",") != "initial,session_expired" {
		t.Errorf("login reasons = %v, want [initial session_expired]", reasons)
	}

	findSpan(t, ended, "GET /user/chapter/student_edit.mhtml")
	findSpan(t, ended, "POST /user/login/login_save.mhtml")

	logins := loginCounts(t, h.reader)
	if logins["initial|"] != 1 || logins["session_expired|"] != 1 || len(logins) != 2 {
		t.Errorf("tbapi.logins = %v, want one initial and one session_expired", logins)
	}
}

func TestTelemetryRecordsErrors(t *testing.T) {
	h := newTelemetryHarness(t, "test_scenarios/end_to_end/get_student_data_no_access.json", "right_username", "right_password")

	if _, err := h.api.GetStudentData(t.Context(), 4166886); err == nil {
		t.Fatalf("GetStudentData: expected an error")
	}

	root := findSpan(t, h.spans.Ended(), "tbapi.GetStudentData")
	if root.Status().Code != codes.Error {
		t.Errorf("status = %v, want error", root.Status().Code)
	}
	if got := attr(root.Attributes(), "error.type"); got != "access_denied" {
		t.Errorf("error.type = %q, want access_denied", got)
	}
}

func TestTelemetryCountsFailedLogin(t *testing.T) {
	h := newTelemetryHarness(t, "test_scenarios/auth/wrong_login.json", "wrong_username", "wrong_password")

	if _, err := h.api.login(t.Context(), loginReasonInitial); err == nil {
		t.Fatalf("login: expected an error")
	}

	logins := loginCounts(t, h.reader)
	if logins["initial|not_authenticated"] != 1 || len(logins) != 1 {
		t.Errorf("tbapi.logins = %v, want one failed initial login", logins)
	}
}

func TestZeroValueTelemetryIsUsable(t *testing.T) {
	var tel telemetry
	_, span := tel.startSpan(context.Background(), "noop")
	endSpan(span, ErrAccessDenied)
	tel.recordLogin(context.Background(), loginReasonInitial, nil)
}

func findSpan(t *testing.T, spans []sdktrace.ReadOnlySpan, name string) sdktrace.ReadOnlySpan {
	t.Helper()
	for _, s := range spans {
		if s.Name() == name {
			return s
		}
	}
	var names []string
	for _, s := range spans {
		names = append(names, s.Name())
	}
	t.Fatalf("no span named %q among %v", name, names)
	return nil
}

func attr(attrs []attribute.KeyValue, key attribute.Key) string {
	for _, kv := range attrs {
		if kv.Key == key {
			return kv.Value.Emit()
		}
	}
	return ""
}

func hasEvent(s sdktrace.ReadOnlySpan, name string) bool {
	for _, e := range s.Events() {
		if e.Name == name {
			return true
		}
	}
	return false
}

// loginCounts returns the tbapi.logins sums keyed by "reason|error.type".
func loginCounts(t *testing.T, reader *sdkmetric.ManualReader) map[string]int64 {
	t.Helper()
	var rm metricdata.ResourceMetrics
	if err := reader.Collect(t.Context(), &rm); err != nil {
		t.Fatalf("collect metrics: %v", err)
	}
	counts := map[string]int64{}
	for _, sm := range rm.ScopeMetrics {
		if sm.Scope.Name != instrumentationName {
			continue
		}
		for _, m := range sm.Metrics {
			if m.Name != "tbapi.logins" {
				continue
			}
			for _, dp := range m.Data.(metricdata.Sum[int64]).DataPoints {
				reason, _ := dp.Attributes.Value(attrLoginReason)
				errType, _ := dp.Attributes.Value("error.type")
				counts[reason.Emit()+"|"+errType.Emit()] += dp.Value
			}
		}
	}
	return counts
}
