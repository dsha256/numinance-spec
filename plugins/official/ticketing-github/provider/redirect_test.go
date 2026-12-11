package provider_test

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	pluginv1 "github.com/numinance/numinance-spec/sdk/go/gen/numinance/plugin/v1"
	ticketingv1 "github.com/numinance/numinance-spec/sdk/go/gen/numinance/ports/ticketing/v1"

	"github.com/numinance/numinance-spec/plugins/official/ticketing-github/provider"
)

// redirecting answers a GET of the path redirect with status and an empty body, and passes every other request to the
// world.
type redirecting struct {
	w        *world
	redirect string
	status   int
}

func (r redirecting) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Method == http.MethodGet && req.URL.Path == r.redirect {
		return &http.Response{
			StatusCode: r.status,
			Header:     http.Header{"Location": {"https://api.github.com/repositories/1" + req.URL.Path}},
			Body:       io.NopCloser(strings.NewReader("")),
		}, nil
	}
	return r.w.RoundTrip(req)
}

// A read answered by a redirect is an upstream error. The redirect is never followed, and before this rule its empty body
// decoded to an empty list: a search found no issue, and the marker lookup of a comment found none, so a retry posted the
// comment a second time.
func TestProvider_ARedirectedReadIsAnUpstreamErrorAndNeverAnEmptyAnswer(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name     string
		method   string
		req      proto.Message
		redirect string
	}{
		{name: "a search", method: "SearchIssues", redirect: "/repos/acme/web/issues",
			req: &ticketingv1.SearchIssuesRequest{Project: "acme/web", Text: "cart", MaxResults: 5}},
		{name: "the marker lookup of a comment", method: "CommentOnIssue", redirect: "/repos/acme/web/issues/7/comments",
			req: &ticketingv1.CommentOnIssueRequest{Project: "acme/web", IssueKey: "7", Body: "x"}},
		{name: "an issue behind a temporary redirect", method: "GetIssue", redirect: "/repos/acme/web/issues/7",
			req: &ticketingv1.GetIssueRequest{Project: "acme/web", IssueKey: "7", MaxBodyBytes: 10}},
	}
	statuses := []int{http.StatusFound, http.StatusSeeOther, http.StatusNotModified, http.StatusTemporaryRedirect}
	for _, tc := range cases {
		for _, status := range statuses {
			t.Run(fmt.Sprintf("%s %d", tc.name, status), func(t *testing.T) {
				t.Parallel()
				w := newWorld()
				s := provider.New(provider.PluginID, "sha256:0", provider.Transport{RT: redirecting{w: w, redirect: tc.redirect, status: status}}, &host{}, nil)
				_, _, err := s.Direct(t.Context(), rpc+tc.method, &pluginv1.ActionContext{IdempotencyKey: "k"}, tc.req)
				if got := reason(t, err); got != pluginv1.Reason_REASON_UPSTREAM_ERROR {
					t.Errorf("%s behind a %d = %v, want UPSTREAM_ERROR", tc.method, status, got)
				}
				if w.posted != 0 {
					t.Errorf("%s behind a %d posted %d comments, want none", tc.method, status, w.posted)
				}
			})
		}
	}
}

// A transferred issue answers a permanent redirect; it is not in that repository now, so it is NOT_FOUND like a missing one.
func TestGetIssue_APermanentRedirectIsNotFound(t *testing.T) {
	t.Parallel()
	for _, status := range []int{http.StatusMovedPermanently, http.StatusPermanentRedirect} {
		w := newWorld()
		s := provider.New(provider.PluginID, "sha256:0", provider.Transport{RT: redirecting{w: w, redirect: "/repos/acme/web/issues/7", status: status}}, &host{}, nil)
		_, _, err := s.Direct(t.Context(), rpc+"GetIssue", &pluginv1.ActionContext{}, &ticketingv1.GetIssueRequest{Project: "acme/web", IssueKey: "7", MaxBodyBytes: 10})
		if got := reason(t, err); got != pluginv1.Reason_REASON_NOT_FOUND {
			t.Errorf("GetIssue behind a %d = %v, want NOT_FOUND", status, got)
		}
	}
}
