package tbapi

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"time"
)

type httpClient interface {
	get(path string) (*http.Response, error)
	post(path string, contentType string, body string) (*http.Response, error)
	postForm(path string, values url.Values) (*http.Response, error)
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

func newDefaultHttpClient(url url.URL) httpClient {
	jar, _ := cookiejar.New(nil)
	return &defaultHttpClient{
		url: url,
		client: http.Client{
			Timeout:       30 * time.Second,
			Jar:           jar,
			CheckRedirect: checkRedirect,
		},
	}
}

func (h *defaultHttpClient) get(path string) (*http.Response, error) {
	ref, err := url.Parse(path)
	if err != nil {
		return nil, err
	}
	target := h.url.JoinPath(ref.Path)
	target.RawQuery = ref.RawQuery
	return h.client.Get(target.String())
}

func (h *defaultHttpClient) post(path string, contentType string, body string) (*http.Response, error) {
	return h.client.Post(h.url.JoinPath(path).String(), contentType, strings.NewReader(body))
}

func (h *defaultHttpClient) postForm(path string, values url.Values) (*http.Response, error) {
	return h.client.PostForm(h.url.JoinPath(path).String(), values)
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
