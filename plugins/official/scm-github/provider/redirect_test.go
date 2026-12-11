package provider_test

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"

	"google.golang.org/protobuf/proto"

	pluginv1 "github.com/numinance/numinance-spec/sdk/go/gen/numinance/plugin/v1"
	scmv1 "github.com/numinance/numinance-spec/sdk/go/gen/numinance/ports/scm/v1"

	"github.com/numinance/numinance-spec/plugins/official/scm-github/replay"
)

// redirectHost answers a GET whose path ends in redirect with status and an empty body, every other GET by the first
// suffix of ok it matches, and records every write it is sent.
type redirectHost struct {
	redirect string
	status   int
	ok       map[string]string

	mu     sync.Mutex
	writes []string
}

func (h *redirectHost) RoundTrip(r *http.Request) (*http.Response, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if r.Method != http.MethodGet {
		h.writes = append(h.writes, r.Method+" "+r.URL.Path)
		return answer(`{}`), nil
	}
	if strings.HasSuffix(r.URL.Path, h.redirect) {
		return &http.Response{
			StatusCode: h.status,
			Header:     http.Header{"Location": {"https://api.github.com/repositories/1" + r.URL.Path}},
			Body:       io.NopCloser(strings.NewReader("")),
		}, nil
	}
	for suffix, body := range h.ok {
		if strings.HasSuffix(r.URL.Path, suffix) {
			return answer(body), nil
		}
	}
	return nil, fmt.Errorf("unexpected %s", r.URL.Path)
}

// A read answered by a redirect is an upstream error. The redirect is never followed, and before this rule its empty body
// decoded to an empty list: a pull request read as having no comments, no checks or no reviews, a branch read as protected
// with nothing required, and a write's idempotency lookup read as "not done yet", so the write was sent again.
func TestProvider_ARedirectedReadIsAnUpstreamErrorAndNeverAnEmptyAnswer(t *testing.T) {
	t.Parallel()
	head := strings.Repeat("a", 40)
	pull := fmt.Sprintf(`{"number":7,"state":"open","html_url":"https://github.com/acme/shop/pull/7","mergeable":true,"user":{"login":"author-bot"},"head":{"ref":"c","sha":%q},"base":{"ref":"main"}}`, head)
	cases := []struct {
		name     string
		method   string
		req      proto.Message
		key      string
		redirect string
		ok       map[string]string
	}{
		{name: "review comments", method: "ListReviewComments", redirect: "/pulls/7/comments",
			req: &scmv1.ListReviewCommentsRequest{Repository: replay.Repository, Number: 7, PageSize: 2}},
		{name: "check runs", method: "ListCheckRuns", redirect: "/check-runs",
			req: &scmv1.ListCheckRunsRequest{Repository: replay.Repository, Revision: head, PageSize: 2}},
		{name: "the checks of a pull request's status", method: "GetPullRequestStatus", redirect: "/check-runs",
			ok:  map[string]string{"/pulls/7": pull},
			req: &scmv1.GetPullRequestStatusRequest{Repository: replay.Repository, Number: 7}},
		{name: "the reviews of a pull request's status", method: "GetPullRequestStatus", redirect: "/reviews",
			ok:  map[string]string{"/pulls/7": pull, "/check-runs": `{"total_count":0,"check_runs":[]}`},
			req: &scmv1.GetPullRequestStatusRequest{Repository: replay.Repository, Number: 7}},
		{name: "branch protection", method: "GetBranchProtection", redirect: "/protection",
			req: &scmv1.GetBranchProtectionRequest{Repository: replay.Repository, Branch: "main"}},
		{name: "branches", method: "ListBranches", redirect: "/branches",
			req: &scmv1.ListBranchesRequest{Repository: replay.Repository, PageSize: 10}},
		{name: "a tree", method: "GetTree", redirect: "/git/trees/" + head,
			req: &scmv1.GetTreeRequest{Repository: replay.Repository, Revision: head, MaxEntries: 5}},
		{name: "a code search", method: "SearchCode", redirect: "/search/code",
			req: &scmv1.SearchCodeRequest{Repository: replay.Repository, Query: "TODO", MaxResults: 5}},
		{name: "the comment lookup of a pull request comment", method: "CommentOnPullRequest", key: "k", redirect: "/issues/7/comments",
			req: &scmv1.CommentOnPullRequestRequest{Repository: replay.Repository, Number: 7, Body: "x"}},
		{name: "the reply lookup of a review comment reply", method: "ReplyToReviewComment", key: "k", redirect: "/pulls/7/comments",
			req: &scmv1.ReplyToReviewCommentRequest{Repository: replay.Repository, Number: 7, CommentId: "11", Body: "x"}},
		{name: "the open pull request lookup", method: "OpenPullRequest", key: "k", redirect: "/pulls",
			ok:  map[string]string{"/git/ref/heads/c": fmt.Sprintf(`{"object":{"sha":%q}}`, head)},
			req: &scmv1.OpenPullRequestRequest{Repository: replay.Repository, HeadBranch: "c", HeadRevision: head, BaseBranch: "main", Title: "t"}},
	}
	statuses := []int{http.StatusMovedPermanently, http.StatusFound, http.StatusNotModified, http.StatusTemporaryRedirect, http.StatusPermanentRedirect}
	for _, tc := range cases {
		for _, status := range statuses {
			t.Run(fmt.Sprintf("%s %d", tc.name, status), func(t *testing.T) {
				t.Parallel()
				h := &redirectHost{redirect: tc.redirect, status: status, ok: tc.ok}
				_, _, err := serverOver(roundTripFunc(h.RoundTrip)).Direct(t.Context(), rpc+tc.method, &pluginv1.ActionContext{IdempotencyKey: tc.key}, tc.req)
				if got := reason(t, err); got != pluginv1.Reason_REASON_UPSTREAM_ERROR {
					t.Errorf("%s behind a %d = %v, want UPSTREAM_ERROR", tc.method, status, got)
				}
				if len(h.writes) != 0 {
					t.Errorf("%s behind a %d sent %v, want no write", tc.method, status, h.writes)
				}
			})
		}
	}
}
