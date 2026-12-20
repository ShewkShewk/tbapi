package tbapi

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"go.opentelemetry.io/otel/trace"
)

const (
	SALT          = "salt"
	SHA           = "sha"
	TABROOM_TOKEN = "TabroomToken"
)

// ensureAuthenticated logs in only when no TabroomToken is held yet. An
// existing token is trusted; expiry is detected on use by authenticatedDo.
func (t *TabroomApi) ensureAuthenticated(ctx context.Context) error {
	if t.currentToken() != "" {
		return nil
	}
	t.loginMu.Lock()
	defer t.loginMu.Unlock()
	if t.currentToken() != "" {
		return nil
	}
	_, err := t.login(ctx, loginReasonInitial)
	return err
}

// reauthenticate logs in again after staleToken was rejected by Tabroom,
// unless another caller already replaced it while we waited for the lock.
func (t *TabroomApi) reauthenticate(ctx context.Context, staleToken string) error {
	t.loginMu.Lock()
	defer t.loginMu.Unlock()
	if token := t.currentToken(); token != "" && token != staleToken {
		return nil
	}
	_, err := t.login(ctx, loginReasonSessionExpired)
	return err
}

// authenticatedDo runs request with a session, logging in again and retrying
// once if Tabroom reports that the session is no longer valid. If the retry is
// rejected too, it returns an error matching ErrNotAuthenticated.
func (t *TabroomApi) authenticatedDo(ctx context.Context, request func(context.Context) (*http.Response, error)) (*http.Response, error) {
	if err := t.ensureAuthenticated(ctx); err != nil {
		return nil, err
	}
	token := t.currentToken()
	resp, err := request(ctx)
	if !isSessionExpired(resp, err) {
		return resp, err
	}
	if resp != nil {
		resp.Body.Close()
	}
	trace.SpanFromContext(ctx).AddEvent("tbapi.session_expired")
	if err := t.reauthenticate(ctx, token); err != nil {
		return nil, err
	}
	resp, err = request(ctx)
	if !isSessionExpired(resp, err) {
		return resp, err
	}
	// Tabroom still rejects the session after a fresh login: report it rather
	// than handing the login page back to the caller as if it were data.
	if resp != nil {
		resp.Body.Close()
	}
	if err == nil {
		err = fmt.Errorf("%w: session rejected after logging in again", ErrNotAuthenticated)
	}
	return nil, err
}

// isSessionExpired reports whether a response shows that Tabroom no longer
// accepts the session: an ?err= redirect saying the user is not logged in, or
// a redirect that lands on the login page.
func isSessionExpired(resp *http.Response, err error) bool {
	if err != nil {
		return errors.Is(err, ErrNotAuthenticated)
	}
	if resp == nil || resp.Request == nil || resp.Request.URL == nil {
		return false
	}
	path := resp.Request.URL.Path
	return path == "/index/index.mhtml" || strings.HasPrefix(path, "/user/login/")
}

func (t *TabroomApi) currentToken() string {
	return t.client.cookies()[TABROOM_TOKEN]
}

// login always performs a fresh login, replacing any TabroomToken in the jar.
// reason says why, for the tbapi.login span and the tbapi.logins metric.
func (t *TabroomApi) login(ctx context.Context, reason string) (token string, err error) {
	ctx, span := t.telemetry.startSpan(ctx, "tbapi.login", attrLoginReason.String(reason))
	defer func() {
		t.telemetry.recordLogin(ctx, reason, err)
		endSpan(span, err)
	}()

	// Drop any stale token so a rejected login can't be mistaken for success.
	t.client.clearCookie(TABROOM_TOKEN)
	loginParameters, err := t.getLoginParameters(ctx)
	if err != nil {
		return "", err
	}
	if loginParameters[SALT] == "" {
		return "", errors.New("unable to find salt in login parameters")
	}
	if loginParameters[SHA] == "" {
		return "", errors.New("unable to find sha in login parameters")
	}
	loginForm, err := t.getLoginForm(loginParameters[SALT], loginParameters[SHA])
	if err != nil {
		return "", err
	}
	return t.getTabroomToken(ctx, loginForm)
}

func (t *TabroomApi) getLoginParameters(ctx context.Context) (map[string]string, error) {
	result, err := t.client.get(ctx, "/index/index.mhtml")
	if err != nil {
		return nil, err
	}
	defer result.Body.Close()
	body, err := io.ReadAll(result.Body)
	if err != nil {
		return nil, err
	}
	toReturn := make(map[string]string)
	re := regexp.MustCompile(`<input[^>]*name\s*=\s*"([^"]+)"[^>]*value\s*=\s*"([^"]+)"`)
	matches := re.FindAllStringSubmatch(string(body), -1)
	for _, match := range matches {
		toReturn[match[1]] = match[2]
	}
	return toReturn, nil
}

func (t *TabroomApi) getLoginForm(salt string, sha string) (url.Values, error) {
	loginForm := url.Values{}
	loginForm.Add("salt", salt)
	loginForm.Add("sha", sha)
	loginForm.Add("username", t.username)
	loginForm.Add("password", t.password)
	return loginForm, nil
}

func (t *TabroomApi) getTabroomToken(ctx context.Context, loginForm url.Values) (string, error) {
	resp, err := t.client.postForm(ctx, "/user/login/login_save.mhtml", loginForm)
	if err != nil {
		return "", err
	}
	resp.Body.Close()
	val, ok := t.client.cookies()[TABROOM_TOKEN]
	if !ok {
		return "", fmt.Errorf("%w: unable to find TabroomToken within cookies after login", ErrNotAuthenticated)
	}
	return val, nil
}
