package tbapi

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"
)

type httpClient interface {
	get(ctx context.Context, path string) (*http.Response, error)
	post(ctx context.Context, path string, contentType string, body string) (*http.Response, error)
	postForm(ctx context.Context, path string, values url.Values) (*http.Response, error)
	cookies() map[string]string
	clearCookie(name string)
}

type defaultHttpClient struct {
	url    url.URL
	client http.Client
}

// RedirectError is returned when Tabroom redirects with an ?err= message
// (e.g. "You do not have access to that chapter").
type RedirectError struct {
	Location string
	Message  string
}

func (e *RedirectError) Error() string {
	return "tabroom: " + e.Message
}

// Is lets errors.Is match a RedirectError against ErrNotAuthenticated or
// ErrAccessDenied based on Tabroom's message.
func (e *RedirectError) Is(target error) bool {
	msg := strings.ToLower(e.Message)
	switch target {
	case ErrNotAuthenticated:
		return strings.Contains(msg, "not logged in")
	case ErrAccessDenied:
		return strings.Contains(msg, "do not have access")
	}
	return false
}

// checkRedirect stops on redirects carrying an ?err= message instead of
// following them, so callers fail fast rather than waiting on the target page.
func checkRedirect(req *http.Request, via []*http.Request) error {
	if msg := req.URL.Query().Get("err"); msg != "" {
		return &RedirectError{Location: req.URL.String(), Message: msg}
	}
	if len(via) >= 10 {
		return errors.New("stopped after 10 redirects")
	}
	return nil
}

// newDefaultHttpClient creates the client used to talk to Tabroom. Its
// transport records an OpenTelemetry client span and the standard http.client
// metrics for every request (redirects included) and propagates the trace
// context; a nil provider means the global one.
func newDefaultHttpClient(url url.URL, tp trace.TracerProvider, mp metric.MeterProvider) httpClient {
	jar, _ := cookiejar.New(nil)
	opts := []otelhttp.Option{
		// Tabroom paths are fixed .mhtml pages, so they are safe to put in
		// span names without blowing up cardinality.
		otelhttp.WithSpanNameFormatter(func(_ string, r *http.Request) string {
			return r.Method + " " + r.URL.Path
		}),
	}
	if tp != nil {
		opts = append(opts, otelhttp.WithTracerProvider(tp))
	}
	if mp != nil {
		opts = append(opts, otelhttp.WithMeterProvider(mp))
	}
	return &defaultHttpClient{
		url: url,
		client: http.Client{
			Transport:     otelhttp.NewTransport(http.DefaultTransport, opts...),
			Timeout:       30 * time.Second,
			Jar:           jar,
			CheckRedirect: checkRedirect,
		},
	}
}

func (h *defaultHttpClient) get(ctx context.Context, path string) (*http.Response, error) {
	ref, err := url.Parse(path)
	if err != nil {
		return nil, err
	}
	target := h.url.JoinPath(ref.Path)
	target.RawQuery = ref.RawQuery
	return h.do(ctx, http.MethodGet, target.String(), "", nil)
}

func (h *defaultHttpClient) post(ctx context.Context, path string, contentType string, body string) (*http.Response, error) {
	return h.do(ctx, http.MethodPost, h.url.JoinPath(path).String(), contentType, strings.NewReader(body))
}

func (h *defaultHttpClient) postForm(ctx context.Context, path string, values url.Values) (*http.Response, error) {
	return h.post(ctx, path, "application/x-www-form-urlencoded", values.Encode())
}

func (h *defaultHttpClient) do(ctx context.Context, method, target, contentType string, body io.Reader) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, target, body)
	if err != nil {
		return nil, err
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	return h.client.Do(req)
}

func (h *defaultHttpClient) cookieUrl() *url.URL {
	parsed, _ := url.Parse(fmt.Sprintf("%s://%s", h.url.Scheme, h.url.Hostname()))
	return parsed
}

func (h *defaultHttpClient) cookies() map[string]string {
	toReturn := make(map[string]string)
	for _, cookie := range h.client.Jar.Cookies(h.cookieUrl()) {
		toReturn[cookie.Name] = cookie.Value
	}
	return toReturn
}

// clearCookie expires the named cookie (set with Path "/") in the jar.
func (h *defaultHttpClient) clearCookie(name string) {
	h.client.Jar.SetCookies(h.cookieUrl(), []*http.Cookie{{Name: name, Path: "/", MaxAge: -1}})
}
