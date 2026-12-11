package ghprovider_test

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	pluginv1 "github.com/numinance/numinance-spec/sdk/go/gen/numinance/plugin/v1"

	"github.com/numinance/numinance-spec/plugins/official/internal/ghprovider"
)

func reply(status int, body string, h http.Header) rtFunc {
	return func(*http.Request) (*http.Response, error) {
		if h == nil {
			h = http.Header{}
		}
		return &http.Response{StatusCode: status, Header: h, Body: io.NopCloser(strings.NewReader(body))}, nil
	}
}

// A redirect is never followed (noRedirect returns http.ErrUseLastResponse), so the 3xx answer itself reaches the status
// handling. It must be an upstream error: read as a success, a redirect with an empty body decodes to an empty list, and a
// read of comments, checks or reviews would answer "none" for a pull request that has them.
func TestClient_Do_ARedirectIsAnUpstreamErrorAndNeverAnEmptyAnswer(t *testing.T) {
	t.Parallel()
	statuses := []int{
		http.StatusMultipleChoices, http.StatusMovedPermanently, http.StatusFound, http.StatusSeeOther,
		http.StatusNotModified, http.StatusUseProxy, http.StatusTemporaryRedirect, http.StatusPermanentRedirect,
	}
	for _, status := range statuses {
		for _, body := range []string{"", "[]", `{"message":"Moved Permanently"}`} {
			t.Run(http.StatusText(status)+" "+body, func(t *testing.T) {
				t.Parallel()
				var sent int
				rt := reply(status, body, http.Header{"Location": {"https://api.github.com/repositories/1/pulls/7/comments"}})
				counted := rtFunc(func(r *http.Request) (*http.Response, error) { sent++; return rt(r) })
				var out []struct{ ID int64 }
				got, err := ghprovider.Client{Transport: counted}.Do(t.Context(), http.MethodGet, "/repos/acme/shop/pulls/7/comments", nil, &out)
				var ae *ghprovider.APIError
				if !errors.As(err, &ae) || ae.Status != status || got != status {
					t.Fatalf("Do over a %d = (%d, %v), want (%d, an *APIError of %d)", status, got, err, status, status)
				}
				if out != nil {
					t.Errorf("Do over a %d decoded %v, want nothing decoded", status, out)
				}
				if sent != 1 {
					t.Errorf("Do over a %d sent %d requests, want 1: the redirect was followed", status, sent)
				}
				var ce *ghprovider.CallError
				if !errors.As(ghprovider.Failure(t.Context(), err), &ce) || ce.Reason != pluginv1.Reason_REASON_UPSTREAM_ERROR {
					t.Errorf("Failure(a %d) = %v, want UPSTREAM_ERROR", status, ce)
				}
			})
		}
	}
}

// An informational status is not a final answer the provider asked for; it is never read as a success either.
func TestClient_Do_AnInformationalStatusIsAnUpstreamError(t *testing.T) {
	t.Parallel()
	var out []struct{ ID int64 }
	_, err := ghprovider.Client{Transport: reply(http.StatusEarlyHints, "", nil)}.Do(t.Context(), http.MethodGet, "/x", nil, &out)
	var ae *ghprovider.APIError
	if !errors.As(err, &ae) || ae.Status != http.StatusEarlyHints || out != nil {
		t.Errorf("Do over a 103 = %v with %v decoded, want an *APIError of 103 and nothing decoded", err, out)
	}
}

func TestClient_Do_ASuccessDecodes(t *testing.T) {
	t.Parallel()
	for _, status := range []int{http.StatusOK, http.StatusCreated, http.StatusAccepted, http.StatusNoContent} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			t.Parallel()
			body := `[{"ID":7}]`
			if status == http.StatusNoContent {
				body = ""
			}
			var out []struct{ ID int64 }
			got, err := ghprovider.Client{Transport: reply(status, body, nil)}.Do(t.Context(), http.MethodGet, "/x", nil, &out)
			if err != nil || got != status {
				t.Fatalf("Do over a %d = (%d, %v), want (%d, nil)", status, got, err, status)
			}
			if status != http.StatusNoContent && (len(out) != 1 || out[0].ID != 7) {
				t.Errorf("Do over a %d decoded %v, want one item of id 7", status, out)
			}
		})
	}
}
