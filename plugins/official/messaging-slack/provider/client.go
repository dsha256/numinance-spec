package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"time"

	pluginv1 "github.com/numinance/numinance-spec/sdk/go/gen/numinance/plugin/v1"

	"github.com/numinance/numinance-spec/plugins/official/internal/ghprovider"
)

// Limits of what the provider reads from the chat product: every answer is untrusted, so it is size-limited and time-bound
// before it is decoded.
const (
	// MaxResponseBytes bounds one HTTP answer; more is LIMIT_EXCEEDED and nothing is decoded.
	MaxResponseBytes = 4 << 20
	maxRequestBytes  = 1 << 20
	callTimeout      = 30 * time.Second
	// APIHost is the one host of the Slack Web API; every URL is built from it.
	APIHost = "slack.com"
	apiRoot = "/api/"
)

// apiError is an answer that is not a success: an HTTP status outside 200 to 299, or a 200 whose "ok" is false with the
// product's error code. Neither is ever logged or returned to the caller; failure maps them onto a reason.
type apiError struct {
	status int
	code   string
}

func (e *apiError) Error() string { return "the chat product refused the call" }

var (
	errOverLimit = errors.New("the chat product answer is over the limit")
	errBadAnswer = errors.New("the chat product answer is not what was expected")
)

// client is a client of the Slack Web API. It builds every URL itself from APIHost and a method name; it never follows a
// redirect, never fetches a URL found in an answer and sets no header that authenticates: a live call sends the credential
// handle the host gave it in ghprovider.HandleHeader and nothing else (the egress proxy injects the bot token), and a replay sends
// none.
type client struct {
	rt     http.RoundTripper
	handle string
}

// get calls a read method with its arguments in the query.
func (c client) get(ctx context.Context, method string, q url.Values, out any) error {
	return c.do(ctx, http.MethodGet, method, q, nil, out)
}

// post calls a write method with a JSON body (nil for none).
func (c client) post(ctx context.Context, method string, body, out any) error {
	return c.do(ctx, http.MethodPost, method, nil, body, out)
}

func (c client) do(ctx context.Context, httpMethod, method string, q url.Values, body, out any) error {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil || len(b) > maxRequestBytes {
			return errBadAnswer
		}
		rd = bytes.NewReader(b)
	}
	u := url.URL{Scheme: "https", Host: APIHost, Path: apiRoot + method, RawQuery: q.Encode()}
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, httpMethod, u.String(), rd)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json; charset=utf-8")
	}
	if c.handle != "" {
		req.Header.Set(ghprovider.HandleHeader, c.handle)
	}
	rt := c.rt
	if rt == nil {
		rt = http.DefaultTransport
	}
	resp, err := (&http.Client{Transport: rt, Timeout: callTimeout, CheckRedirect: noRedirect}).Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, MaxResponseBytes+1))
	if err != nil {
		return err
	}
	if len(raw) > MaxResponseBytes {
		return errOverLimit
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return &apiError{status: resp.StatusCode}
	}
	var env struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	if json.Unmarshal(raw, &env) != nil {
		return errBadAnswer
	}
	if !env.OK {
		return &apiError{status: resp.StatusCode, code: env.Error}
	}
	if out != nil && json.Unmarshal(raw, out) != nil {
		return errBadAnswer
	}
	return nil
}

// noRedirect refuses every redirect: a hop would carry the handle header to a destination the manifest never named.
func noRedirect(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

// The error codes of the Slack Web API (docs.slack.dev, reference/methods) by the reason they map to. A channel the bot is not
// in and one that does not exist read the same, so a caller cannot tell which channels exist.
var (
	codesNotFound = map[string]bool{ //nolint:gochecknoglobals // read-only table
		"channel_not_found": true, "not_in_channel": true, "thread_not_found": true, "message_not_found": true, "cant_update_message": true,
	}
	codesDenied = map[string]bool{ //nolint:gochecknoglobals // read-only table
		"not_authed": true, "invalid_auth": true, "account_inactive": true, "token_revoked": true, "token_expired": true,
		"no_permission": true, "missing_scope": true, "access_denied": true, "not_allowed_token_type": true, "is_archived": true,
		"ekm_access_denied": true, "team_access_not_granted": true, "restricted_action": true, "app_access_restricted": true,
		"enterprise_is_restricted": true, "accesslimited": true, "edit_window_closed": true,
	}
	codesUnavailable = map[string]bool{ //nolint:gochecknoglobals // read-only table
		"fatal_error": true, "internal_error": true, "service_unavailable": true, "request_timeout": true, "team_added_to_org": true,
		"org_login_required": true, "update_failed": true,
	}
)

// failure maps an error of the client onto the reason the call ends FAILED with and one fixed message.
func failure(ctx context.Context, err error) error {
	var ae *apiError
	switch {
	case errors.As(err, &ae):
		switch {
		case ae.status == http.StatusTooManyRequests || ae.code == "ratelimited" || ae.code == "message_limit_exceeded":
			return fail(pluginv1.Reason_REASON_RATE_LIMITED, msgRateLimited)
		case ae.status >= 500 || codesUnavailable[ae.code]:
			return fail(pluginv1.Reason_REASON_UPSTREAM_UNAVAILABLE, msgUnavailable)
		case codesNotFound[ae.code] || ae.status == http.StatusNotFound:
			return notFound()
		case codesDenied[ae.code] || ae.status == http.StatusUnauthorized || ae.status == http.StatusForbidden:
			return fail(pluginv1.Reason_REASON_PERMISSION_DENIED, msgDenied)
		}
		return fail(pluginv1.Reason_REASON_UPSTREAM_ERROR, msgUpstream)
	case errors.Is(err, errOverLimit):
		return fail(pluginv1.Reason_REASON_LIMIT_EXCEEDED, msgOverLimit)
	case errors.Is(err, errBadAnswer):
		return fail(pluginv1.Reason_REASON_UPSTREAM_ERROR, msgUpstream)
	case errors.Is(err, context.DeadlineExceeded) || ctx.Err() != nil:
		return fail(pluginv1.Reason_REASON_TIMEOUT, msgTimeout)
	}
	return fail(pluginv1.Reason_REASON_UPSTREAM_UNAVAILABLE, msgUnavailable)
}
