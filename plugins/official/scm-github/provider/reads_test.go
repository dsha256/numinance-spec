package provider_test

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	pluginv1 "github.com/numinance/numinance-spec/sdk/go/gen/numinance/plugin/v1"
	scmv1 "github.com/numinance/numinance-spec/sdk/go/gen/numinance/ports/scm/v1"

	"github.com/numinance/numinance-spec/plugins/official/scm-github/provider"
	"github.com/numinance/numinance-spec/plugins/official/scm-github/replay"
)

func serverOver(rt roundTripFunc) *provider.Server {
	return provider.New(provider.PluginID, "sha256:0", provider.Transport{RT: rt}, &recordingHost{handle: "h"}, nil)
}

func TestListReviewComments_MapsTheHostsFieldsAndDoesNotTrustThem(t *testing.T) {
	t.Parallel()
	var query url.Values
	rev := strings.Repeat("b", 40)
	tr := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if !strings.HasSuffix(r.URL.Path, "/pulls/7/comments") {
			return nil, fmt.Errorf("unexpected %s", r.URL.Path)
		}
		query = r.URL.Query()
		return answer(fmt.Sprintf(`[
{"id":11,"body":%q,"path":"a/b.go","line":12,"commit_id":%q,"created_at":"2026-01-02T03:04:05Z","updated_at":"2026-01-02T04:00:00Z","user":{"id":501,"login":"rev","type":"User"}},
{"id":12,"body":"ok","in_reply_to_id":11,"line":null,"created_at":"2026-01-02T03:05:05Z","updated_at":"2026-01-02T03:05:05Z","user":{"id":502,"login":"ci-bot[bot]","type":"Bot"}}]`, "please rename\r\nthis\u200b now\u202e", rev)), nil
	})
	since := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	resp, _, err := serverOver(tr).Direct(t.Context(), rpc+"ListReviewComments", &pluginv1.ActionContext{},
		&scmv1.ListReviewCommentsRequest{Repository: replay.Repository, Number: 7, PageSize: 2, Since: timestamppb.New(since)})
	if err != nil {
		t.Fatal(err)
	}
	got := resp.(*scmv1.ListReviewCommentsResponse)
	if query.Get("since") != "2026-01-02T00:00:00Z" || query.Get("sort") != "created" || query.Get("direction") != "asc" || query.Get("per_page") != "2" || query.Get("page") != "1" {
		t.Errorf("query = %v, want since, created ascending, page 1 of 2", query)
	}
	if len(got.Comments) != 2 || got.NextPageToken != "2" {
		t.Fatalf("answer = %d comments, token %q, want 2 and the token of page 2", len(got.Comments), got.NextPageToken)
	}
	a, b := got.Comments[0], got.Comments[1]
	if a.CommentId != "11" || a.AuthorId != "501" || a.AuthorIsBot || a.Body != "please rename\nthis now" || a.Path != "a/b.go" || a.Line != 12 || a.Revision != rev || a.InReplyTo != "" {
		t.Errorf("comment 1 = %v, want the human author by stable id, line endings normalised and format characters dropped", a)
	}
	if b.AuthorId != "502" || !b.AuthorIsBot || b.InReplyTo != "11" || b.Line != 0 || b.Path != "" {
		t.Errorf("comment 2 = %v, want a bot reply on no line", b)
	}
	if !a.UpdatedAt.AsTime().After(a.CreatedAt.AsTime()) || !b.UpdatedAt.AsTime().Equal(b.CreatedAt.AsTime()) {
		t.Errorf("times = %v %v", a, b)
	}
}

func TestListReviewComments_RefusesWhatItCannotTrust(t *testing.T) {
	t.Parallel()
	for name, body := range map[string]string{
		"no author id":      `[{"id":1,"body":"x","created_at":"2026-01-02T03:04:05Z","user":{"id":0,"login":"a"}}]`,
		"a body over 16384": fmt.Sprintf(`[{"id":1,"body":%q,"created_at":"2026-01-02T03:04:05Z","user":{"id":5,"login":"a"}}]`, strings.Repeat("x", 16385)),
		"a bad time":        `[{"id":1,"body":"x","created_at":"yesterday","user":{"id":5,"login":"a"}}]`,
		"a bad commit":      `[{"id":1,"body":"x","commit_id":"main","created_at":"2026-01-02T03:04:05Z","user":{"id":5,"login":"a"}}]`,
		"too many":          `[{"id":1,"body":"x","created_at":"2026-01-02T03:04:05Z","user":{"id":5,"login":"a"}},{"id":2,"body":"x","created_at":"2026-01-02T03:04:05Z","user":{"id":5,"login":"a"}}]`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := serverOver(func(*http.Request) (*http.Response, error) { return answer(body), nil })
			_, _, err := s.Direct(t.Context(), rpc+"ListReviewComments", &pluginv1.ActionContext{}, &scmv1.ListReviewCommentsRequest{Repository: replay.Repository, Number: 7, PageSize: 1})
			if got := reason(t, err); got != pluginv1.Reason_REASON_UPSTREAM_ERROR {
				t.Errorf("reason = %v, want UPSTREAM_ERROR", got)
			}
		})
	}
}

func TestListReviewComments_ARequestThatBreaksTheGrammarSendsNothing(t *testing.T) {
	t.Parallel()
	s := serverOver(func(r *http.Request) (*http.Response, error) { return nil, fmt.Errorf("sent %s", r.URL) })
	for name, req := range map[string]*scmv1.ListReviewCommentsRequest{
		"no page size":    {Repository: replay.Repository, Number: 7},
		"page size 101":   {Repository: replay.Repository, Number: 7, PageSize: 101},
		"no number":       {Repository: replay.Repository, PageSize: 1},
		"a foreign token": {Repository: replay.Repository, Number: 7, PageSize: 1, PageToken: "../next"},
		"token one":       {Repository: replay.Repository, Number: 7, PageSize: 1, PageToken: "1"},
		"bad repository":  {Repository: "a/../b", Number: 7, PageSize: 1},
	} {
		_, _, err := s.Direct(t.Context(), rpc+"ListReviewComments", &pluginv1.ActionContext{}, req)
		if got := reason(t, err); got != pluginv1.Reason_REASON_INVALID_ARGUMENT {
			t.Errorf("%s: reason = %v, want INVALID_ARGUMENT", name, got)
		}
	}
}

func TestListCheckRuns_PagesByTheHostsPagesAndKeepsEveryRun(t *testing.T) {
	t.Parallel()
	head := strings.Repeat("a", 40)
	var query url.Values
	tr := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if !strings.HasSuffix(r.URL.Path, "/commits/"+head+"/check-runs") {
			return nil, fmt.Errorf("unexpected %s", r.URL.Path)
		}
		query = r.URL.Query()
		return answer(`{"total_count":3,"check_runs":[
{"id":1,"name":"ci/test","status":"completed","conclusion":"failure","started_at":"2026-01-02T03:04:05Z","completed_at":"2026-01-02T03:09:05Z","details_url":"https://ci.example/run/1","output":{"summary":"2 failed\r\nsee log"}},
{"id":2,"name":"ci/test","status":"in_progress","conclusion":null,"details_url":"http://insecure.example/x","output":{"summary":null}}]}`), nil
	})
	resp, _, err := serverOver(tr).Direct(t.Context(), rpc+"ListCheckRuns", &pluginv1.ActionContext{}, &scmv1.ListCheckRunsRequest{Repository: replay.Repository, Revision: head, PageSize: 2})
	if err != nil {
		t.Fatal(err)
	}
	got := resp.(*scmv1.ListCheckRunsResponse)
	if query.Get("per_page") != "2" || query.Get("page") != "1" {
		t.Errorf("query = %v, want page 1 of 2", query)
	}
	if len(got.CheckRuns) != 2 || got.NextPageToken != "2" {
		t.Fatalf("answer = %d runs, token %q, want two runs of the same name kept apart and the token of page 2", len(got.CheckRuns), got.NextPageToken)
	}
	a, b := got.CheckRuns[0], got.CheckRuns[1]
	if a.CheckRunId != "1" || a.Conclusion != scmv1.CheckConclusion_CHECK_CONCLUSION_FAILURE || a.Summary != "2 failed\nsee log" || a.DetailsUrl != "https://ci.example/run/1" || a.CompletedAt == nil {
		t.Errorf("run 1 = %v, want a failed run with its summary and link", a)
	}
	if b.CheckRunId != "2" || b.Conclusion != scmv1.CheckConclusion_CHECK_CONCLUSION_PENDING || b.DetailsUrl != "" || b.CompletedAt != nil {
		t.Errorf("run 2 = %v, want a pending run, its non-https link left out", b)
	}
}

func TestListCheckRuns_TheLastPageHasNoToken(t *testing.T) {
	t.Parallel()
	head := strings.Repeat("a", 40)
	s := serverOver(func(*http.Request) (*http.Response, error) {
		return answer(`{"total_count":1,"check_runs":[{"id":1,"name":"ci","status":"completed","conclusion":"success"}]}`), nil
	})
	resp, _, err := s.Direct(t.Context(), rpc+"ListCheckRuns", &pluginv1.ActionContext{}, &scmv1.ListCheckRunsRequest{Repository: replay.Repository, Revision: head, PageSize: 1, PageToken: "3"})
	if got := resp.(*scmv1.ListCheckRunsResponse); err != nil || got.NextPageToken != "" || len(got.CheckRuns) != 1 {
		t.Errorf("answer = %v, %v, want one run and no further page", got, err)
	}
	for name, req := range map[string]*scmv1.ListCheckRunsRequest{
		"a branch for a revision": {Repository: replay.Repository, Revision: "main", PageSize: 1},
		"no page size":            {Repository: replay.Repository, Revision: head},
	} {
		_, _, err := s.Direct(t.Context(), rpc+"ListCheckRuns", &pluginv1.ActionContext{}, req)
		if got := reason(t, err); got != pluginv1.Reason_REASON_INVALID_ARGUMENT {
			t.Errorf("%s: reason = %v, want INVALID_ARGUMENT", name, got)
		}
	}
}

func TestGetMergeability_ReadsTheBaseBranchAndComparesTheHead(t *testing.T) {
	t.Parallel()
	head, base := strings.Repeat("a", 40), strings.Repeat("c", 40)
	for _, tc := range []struct {
		name      string
		mergeable string
		compare   string
		want      scmv1.Mergeability
		upToDate  bool
	}{
		{"clean and current", "true", `{"status":"ahead","behind_by":0}`, scmv1.Mergeability_MERGEABILITY_MERGEABLE, true},
		{"conflicting and stale", "false", `{"status":"diverged","behind_by":3}`, scmv1.Mergeability_MERGEABILITY_CONFLICTING, false},
		{"not computed yet", "null", `{"status":"behind","behind_by":1}`, scmv1.Mergeability_MERGEABILITY_UNKNOWN, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			s := serverOver(func(r *http.Request) (*http.Response, error) {
				switch {
				case strings.HasSuffix(r.URL.Path, "/pulls/7"):
					return answer(fmt.Sprintf(`{"number":7,"state":"open","html_url":"https://github.com/acme/shop/pull/7","mergeable":%s,"head":{"ref":"c","sha":%q},"base":{"ref":"main"}}`, tc.mergeable, head)), nil
				case strings.Contains(r.URL.Path, "/git/ref/heads/main"):
					return answer(fmt.Sprintf(`{"object":{"sha":%q}}`, base)), nil
				case strings.Contains(r.URL.Path, "/compare/"+base+"..."+head):
					return answer(tc.compare), nil
				}
				return nil, fmt.Errorf("unexpected %s", r.URL.Path)
			})
			resp, _, err := s.Direct(t.Context(), rpc+"GetMergeability", &pluginv1.ActionContext{}, &scmv1.GetMergeabilityRequest{Repository: replay.Repository, Number: 7})
			if err != nil {
				t.Fatal(err)
			}
			got := resp.(*scmv1.GetMergeabilityResponse)
			if got.Mergeability != tc.want || got.UpToDate != tc.upToDate || got.HeadRevision != head || got.BaseRevision != base {
				t.Errorf("answer = %v, want %v, up to date %v, head and base as the host holds them", got, tc.want, tc.upToDate)
			}
		})
	}
}

func TestGetMergeability_AnInconsistentCompareIsUpstreamError(t *testing.T) {
	t.Parallel()
	head := strings.Repeat("a", 40)
	s := serverOver(func(r *http.Request) (*http.Response, error) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/pulls/7"):
			return answer(fmt.Sprintf(`{"number":7,"state":"open","html_url":"https://github.com/acme/shop/pull/7","head":{"ref":"c","sha":%q},"base":{"ref":"main"}}`, head)), nil
		case strings.Contains(r.URL.Path, "/git/ref/heads/main"):
			return answer(fmt.Sprintf(`{"object":{"sha":%q}}`, strings.Repeat("c", 40))), nil
		}
		return answer(`{"status":"ahead","behind_by":2}`), nil
	})
	_, _, err := s.Direct(t.Context(), rpc+"GetMergeability", &pluginv1.ActionContext{}, &scmv1.GetMergeabilityRequest{Repository: replay.Repository, Number: 7})
	if got := reason(t, err); got != pluginv1.Reason_REASON_UPSTREAM_ERROR {
		t.Errorf("reason = %v, want UPSTREAM_ERROR", got)
	}
}
