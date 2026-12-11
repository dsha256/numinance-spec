package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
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
	// APIHost is the one host of Microsoft Graph; every URL is built from it.
	APIHost = "graph.microsoft.com"
	apiRoot = "/v1.0"
)

// apiError is an answer that is not a success: an HTTP status outside 200 to 299, with the product's error code when the body
// names one. Neither is ever logged or returned to the caller; failure maps them onto a reason.
type apiError struct {
	status int
	code   string
}

func (e *apiError) Error() string { return "the chat product refused the call" }

var (
	errOverLimit = errors.New("the chat product answer is over the limit")
	errBadAnswer = errors.New("the chat product answer is not what was expected")
)

// client is a client of Microsoft Graph. It builds every URL itself from APIHost and escaped path segments; it never follows a
// redirect, never fetches a URL found in an answer (an @odata.nextLink is ignored) and sets no header that authenticates: a live
// call sends the credential handle the host gave it in ghprovider.HandleHeader and nothing else (the egress proxy injects the
// token), and a replay sends none.
type client struct {
	rt     http.RoundTripper
	handle string
}

// path builds the escaped request path of segments under apiRoot, each segment escaped on its own so a value can never add a
// segment or a query.
func path(segments ...string) (plain, raw string) {
	var p, r strings.Builder
	p.WriteString(apiRoot)
	r.WriteString(apiRoot)
	for _, s := range segments {
		p.WriteString("/" + s)
		r.WriteString("/" + url.PathEscape(s))
	}
	return p.String(), r.String()
}

// do sends one request with a JSON body (nil for none) and decodes a JSON answer into out (nil to discard it). query is a fixed
// query string of the provider, never a value of a request.
func (c client) do(ctx context.Context, method, query string, body, out any, segments ...string) error {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil || len(b) > maxRequestBytes {
			return errBadAnswer
		}
		rd = bytes.NewReader(b)
	}
	plain, raw := path(segments...)
	u := url.URL{Scheme: "https", Host: APIHost, Path: plain, RawPath: raw, RawQuery: query}
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, u.String(), rd)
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
	answer, err := io.ReadAll(io.LimitReader(resp.Body, MaxResponseBytes+1))
	if err != nil {
		return err
	}
	if len(answer) > MaxResponseBytes {
		return errOverLimit
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		var env struct {
			Error struct {
				Code string `json:"code"`
			} `json:"error"`
		}
		_ = json.Unmarshal(answer, &env)
		return &apiError{status: resp.StatusCode, code: env.Error.Code}
	}
	if out != nil && json.Unmarshal(answer, out) != nil {
		return errBadAnswer
	}
	return nil
}

// noRedirect refuses every redirect: a hop would carry the handle header to a destination the manifest never named.
func noRedirect(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

// failure maps an error of the client onto the reason the call ends FAILED with and one fixed message. Graph answers 403 for a
// channel the account is not a member of and 404 for one that does not exist; both are one NOT_FOUND, so a caller cannot tell
// which channels exist. An expired or refused token is 401.
func failure(ctx context.Context, err error) error {
	var ae *apiError
	switch {
	case errors.As(err, &ae):
		switch {
		case ae.status == http.StatusTooManyRequests || ae.code == "TooManyRequests":
			return fail(pluginv1.Reason_REASON_RATE_LIMITED, msgRateLimited)
		case ae.status >= 500:
			return fail(pluginv1.Reason_REASON_UPSTREAM_UNAVAILABLE, msgUnavailable)
		case ae.status == http.StatusNotFound || ae.status == http.StatusForbidden:
			return notFound()
		case ae.status == http.StatusUnauthorized:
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
