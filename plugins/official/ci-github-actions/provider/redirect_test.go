package provider_test

import (
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"

	"google.golang.org/protobuf/proto"

	pluginv1 "github.com/numinance/numinance-spec/sdk/go/gen/numinance/plugin/v1"
	civ1 "github.com/numinance/numinance-spec/sdk/go/gen/numinance/ports/ciexecutor/v1"

	"github.com/numinance/numinance-spec/plugins/official/ci-github-actions/provider"
)

// redirectHost answers a GET whose path ends in redirect with status and an empty body, the repository with its default
// branch, the runs list with no run, every other GET with an empty object, and records every write.
type redirectHost struct {
	redirect string
	status   int

	mu     sync.Mutex
	writes []string
}

func (h *redirectHost) RoundTrip(r *http.Request) (*http.Response, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	switch p := r.URL.Path; {
	case r.Method != http.MethodGet:
		h.writes = append(h.writes, r.Method+" "+p)
		return jsonResp(http.StatusNoContent, ""), nil
	case strings.HasSuffix(p, h.redirect):
		resp := jsonResp(h.status, "")
		resp.Header.Set("Location", "https://api.github.com/repositories/1"+p)
		return resp, nil
	case strings.HasSuffix(p, "/repos/acme/shop"):
		return jsonResp(http.StatusOK, `{"default_branch":"main"}`), nil
	case strings.HasSuffix(p, "/runs"):
		return jsonResp(http.StatusOK, `{"workflow_runs":[]}`), nil
	}
	return jsonResp(http.StatusOK, `{}`), nil
}

// A read answered by a redirect is an upstream error. The redirect is never followed, and before this rule its empty body
// decoded to an empty answer: a run read as having no artifacts, the run lookup of a start read as "no run yet", so a retry
// dispatched a second run, and the existence checks of the workflow and the revision read as passed.
func TestProvider_ARedirectedReadIsAnUpstreamErrorAndNeverAnEmptyAnswer(t *testing.T) {
	t.Parallel()
	rev := strings.Repeat("a", 40)
	start := &civ1.StartOperationRequest{Repository: "acme/shop", Pipeline: "release.yml", Revision: rev}
	cases := []struct {
		name     string
		method   string
		req      proto.Message
		redirect string
	}{
		{name: "artifacts", method: "ListArtifacts", redirect: "/artifacts",
			req: &civ1.ListArtifactsRequest{Repository: "acme/shop", OperationId: "9001"}},
		{name: "the run lookup of a start", method: "StartOperation", redirect: "/runs", req: start},
		{name: "the workflow check of a start", method: "StartOperation", redirect: "/actions/workflows/release.yml", req: start},
		{name: "the revision check of a start", method: "StartOperation", redirect: "/commits/" + rev, req: start},
	}
	statuses := []int{http.StatusMovedPermanently, http.StatusFound, http.StatusNotModified, http.StatusTemporaryRedirect, http.StatusPermanentRedirect}
	for _, tc := range cases {
		for _, status := range statuses {
			t.Run(fmt.Sprintf("%s %d", tc.name, status), func(t *testing.T) {
				t.Parallel()
				h := &redirectHost{redirect: tc.redirect, status: status}
				s := provider.New(provider.PluginID, "sha256:0", provider.Transport{RT: h}, 0, host{handle: "h"}, nil)
				_, _, err := s.Direct(t.Context(), rpc+tc.method, &pluginv1.ActionContext{IdempotencyKey: "key-1"}, tc.req)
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
