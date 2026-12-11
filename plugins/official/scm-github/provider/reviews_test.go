package provider_test

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	pluginv1 "github.com/numinance/numinance-spec/sdk/go/gen/numinance/plugin/v1"
	scmv1 "github.com/numinance/numinance-spec/sdk/go/gen/numinance/ports/scm/v1"

	"github.com/numinance/numinance-spec/plugins/official/scm-github/provider"
	"github.com/numinance/numinance-spec/plugins/official/scm-github/replay"
)

func listReviews(t *testing.T, s *provider.Server, req *scmv1.ListReviewsRequest) (*scmv1.ListReviewsResponse, error) {
	t.Helper()
	resp, _, err := s.Direct(t.Context(), rpc+"ListReviews", &pluginv1.ActionContext{}, req)
	if err != nil {
		return nil, err
	}
	return resp.(*scmv1.ListReviewsResponse), nil //nolint:forcetypeassert // the method's own response type
}

func listChangedFiles(t *testing.T, s *provider.Server, req *scmv1.ListChangedFilesRequest) (*scmv1.ListChangedFilesResponse, error) {
	t.Helper()
	resp, _, err := s.Direct(t.Context(), rpc+"ListChangedFiles", &pluginv1.ActionContext{}, req)
	if err != nil {
		return nil, err
	}
	return resp.(*scmv1.ListChangedFilesResponse), nil //nolint:forcetypeassert // the method's own response type
}

func TestListReviews_MapsTheReviewerByStableIDAndSkipsPendingReviews(t *testing.T) {
	t.Parallel()
	s := replayServer(t, &recordingHost{})
	first, err := listReviews(t, s, &scmv1.ListReviewsRequest{Repository: replay.Repository, Number: 31, PageSize: 3})
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Reviews) != 2 || first.NextPageToken != "2" {
		t.Fatalf("page 1 = %d reviews, token %q, want 2 (the pending one dropped) and the token of page 2", len(first.Reviews), first.NextPageToken)
	}
	a, b := first.Reviews[0], first.Reviews[1]
	if a.ReviewId != "7001" || a.Reviewer.GetId() != "1001" || a.Reviewer.GetLogin() != "reviewer-one" ||
		a.Reviewer.GetKind() != scmv1.ReviewerKind_REVIEWER_KIND_HUMAN || a.State != scmv1.ReviewState_REVIEW_STATE_APPROVED ||
		a.Revision != replay.Candidate || a.SubmittedAt.AsTime().Format("2006-01-02T15:04:05Z") != "2026-12-01T10:00:00Z" {
		t.Errorf("review 1 = %v, want the human approval of the candidate by id 1001", a)
	}
	if b.Reviewer.GetKind() != scmv1.ReviewerKind_REVIEWER_KIND_BOT || b.State != scmv1.ReviewState_REVIEW_STATE_CHANGES_REQUESTED || b.Revision != replay.BaseRevision {
		t.Errorf("review 2 = %v, want a bot asking for changes at the base revision", b)
	}
	second, err := listReviews(t, s, &scmv1.ListReviewsRequest{Repository: replay.Repository, Number: 31, PageSize: 3, PageToken: first.NextPageToken})
	if err != nil {
		t.Fatal(err)
	}
	if len(second.Reviews) != 2 || second.NextPageToken != "" {
		t.Fatalf("page 2 = %d reviews, token %q, want 2 and no token", len(second.Reviews), second.NextPageToken)
	}
	if c := second.Reviews[0]; c.State != scmv1.ReviewState_REVIEW_STATE_COMMENTED || c.Revision != "" {
		t.Errorf("review 3 = %v, want a comment with no reviewed commit", c)
	}
	if d := second.Reviews[1]; d.State != scmv1.ReviewState_REVIEW_STATE_DISMISSED {
		t.Errorf("review 4 = %v, want a dismissed review", d)
	}
}

func TestListReviews_RefusesWhatItCannotTrust(t *testing.T) {
	t.Parallel()
	rev := strings.Repeat("b", 40)
	one := func(user, state, commit, at string) string {
		return fmt.Sprintf(`[{"id":1,"user":%s,"state":%q,"commit_id":%s,"submitted_at":%q}]`, user, state, commit, at)
	}
	human := `{"id":5,"login":"rev","type":"User"}`
	at := "2026-12-01T10:00:00Z"
	for name, body := range map[string]string{
		"no user":                 one(`null`, "APPROVED", `null`, at),
		"no stable id":            one(`{"id":0,"login":"rev","type":"User"}`, "APPROVED", `null`, at),
		"no login":                one(`{"id":5,"login":"","type":"User"}`, "APPROVED", `null`, at),
		"a bidi override login":   one(`{"id":5,"login":"rev\u202eenimda","type":"User"}`, "APPROVED", `null`, at),
		"a control in the login":  one(`{"id":5,"login":"rev\u0007","type":"User"}`, "APPROVED", `null`, at),
		"a login over 256 bytes":  one(fmt.Sprintf(`{"id":5,"login":%q,"type":"User"}`, strings.Repeat("r", 257)), "APPROVED", `null`, at),
		"an organisation":         one(`{"id":5,"login":"acme","type":"Organization"}`, "APPROVED", `null`, at),
		"an unknown state":        one(human, "APPROVED_BY_ADMIN", `null`, at),
		"a branch for a commit":   one(human, "APPROVED", `"main"`, at),
		"no submission time":      one(human, "APPROVED", fmt.Sprintf("%q", rev), ""),
		"a bad submission time":   one(human, "APPROVED", fmt.Sprintf("%q", rev), "yesterday"),
		"no review id":            `[{"id":0,"user":{"id":5,"login":"rev","type":"User"},"state":"APPROVED","submitted_at":"2026-12-01T10:00:00Z"}]`,
		"more than the page size": `[{"id":1,"user":{"id":5,"login":"a","type":"User"},"state":"COMMENTED","submitted_at":"2026-12-01T10:00:00Z"},{"id":2,"user":{"id":5,"login":"a","type":"User"},"state":"COMMENTED","submitted_at":"2026-12-01T10:00:00Z"}]`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := serverOver(func(*http.Request) (*http.Response, error) { return answer(body), nil })
			_, err := listReviews(t, s, &scmv1.ListReviewsRequest{Repository: replay.Repository, Number: 31, PageSize: 1})
			if got := reason(t, err); got != pluginv1.Reason_REASON_UPSTREAM_ERROR {
				t.Errorf("reason = %v, want UPSTREAM_ERROR", got)
			}
		})
	}
}

// A redirect is never followed, and its answer is no empty list.
func TestListReviews_ARedirectIsRefusedNotReadAsEmpty(t *testing.T) {
	t.Parallel()
	var calls int
	s := serverOver(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.Host != "api.github.com" {
			return nil, fmt.Errorf("followed a redirect to %s", r.URL.Host)
		}
		h := http.Header{"Location": {"https://elsewhere.example/repos/acme/shop/pulls/31/reviews"}}
		return &http.Response{StatusCode: http.StatusFound, Header: h, Body: io.NopCloser(strings.NewReader(""))}, nil
	})
	_, err := listReviews(t, s, &scmv1.ListReviewsRequest{Repository: replay.Repository, Number: 31, PageSize: 1})
	if got := reason(t, err); got != pluginv1.Reason_REASON_UPSTREAM_ERROR {
		t.Errorf("reason = %v, want UPSTREAM_ERROR", got)
	}
	if calls != 1 {
		t.Errorf("requests = %d, want 1: a redirect is never followed", calls)
	}
}

func TestListReviews_ARequestThatBreaksTheGrammarSendsNothing(t *testing.T) {
	t.Parallel()
	s := serverOver(func(r *http.Request) (*http.Response, error) { return nil, fmt.Errorf("sent %s", r.URL) })
	for name, req := range map[string]*scmv1.ListReviewsRequest{
		"no page size":      {Repository: replay.Repository, Number: 31},
		"page size 101":     {Repository: replay.Repository, Number: 31, PageSize: 101},
		"no number":         {Repository: replay.Repository, PageSize: 1},
		"a number too big":  {Repository: replay.Repository, Number: 1 << 53, PageSize: 1},
		"a link for a page": {Repository: replay.Repository, Number: 31, PageSize: 1, PageToken: "../next"},
		"a padded token":    {Repository: replay.Repository, Number: 31, PageSize: 1, PageToken: "02"},
		"bad repository":    {Repository: "acme/..", Number: 31, PageSize: 1},
	} {
		_, err := listReviews(t, s, req)
		if got := reason(t, err); got != pluginv1.Reason_REASON_INVALID_ARGUMENT {
			t.Errorf("%s: reason = %v, want INVALID_ARGUMENT", name, got)
		}
	}
}

func TestListChangedFiles_ListsEveryPathAtOneHead(t *testing.T) {
	t.Parallel()
	s := replayServer(t, &recordingHost{})
	first, err := listChangedFiles(t, s, &scmv1.ListChangedFilesRequest{Repository: replay.Repository, Number: 32, PageSize: 2})
	if err != nil {
		t.Fatal(err)
	}
	if first.HeadRevision != replay.Candidate || len(first.Files) != 2 || first.NextPageToken != "2" {
		t.Fatalf("page 1 = head %q, %d files, token %q, want the candidate, 2 files and the token of page 2", first.HeadRevision, len(first.Files), first.NextPageToken)
	}
	if f := first.Files[0]; f.Path != ".numinance/memory/build.md" || f.ChangeKind != scmv1.FileChangeKind_FILE_CHANGE_KIND_MODIFIED || f.PreviousPath != "" {
		t.Errorf("file 1 = %v, want a modified memory file", f)
	}
	if f := first.Files[1]; f.Path != ".numinance/memory/review.md" || f.ChangeKind != scmv1.FileChangeKind_FILE_CHANGE_KIND_RENAMED || f.PreviousPath != ".numinance/memory/old-review.md" {
		t.Errorf("file 2 = %v, want a rename with its previous path", f)
	}
	second, err := listChangedFiles(t, s, &scmv1.ListChangedFilesRequest{Repository: replay.Repository, Number: 32, PageSize: 2, PageToken: "2"})
	if err != nil {
		t.Fatal(err)
	}
	if second.HeadRevision != replay.Candidate || len(second.Files) != 1 || second.NextPageToken != "" || second.Files[0].ChangeKind != scmv1.FileChangeKind_FILE_CHANGE_KIND_ADDED {
		t.Errorf("page 2 = %v, want one added file at the candidate and no token", second)
	}
}

func TestListChangedFiles_AHeadThatMovesWhileReadingIsAConflict(t *testing.T) {
	t.Parallel()
	_, err := listChangedFiles(t, replayServer(t, &recordingHost{}), &scmv1.ListChangedFilesRequest{Repository: replay.Repository, Number: 34, PageSize: 2})
	if got := reason(t, err); got != pluginv1.Reason_REASON_CONFLICT {
		t.Errorf("reason = %v, want CONFLICT: the page would be of a head it was not read at", got)
	}
}

func TestListChangedFiles_MoreFilesThanTheHostListsIsRefusedNotCut(t *testing.T) {
	t.Parallel()
	_, err := listChangedFiles(t, replayServer(t, &recordingHost{}), &scmv1.ListChangedFilesRequest{Repository: replay.Repository, Number: 33, PageSize: 100})
	if got := reason(t, err); got != pluginv1.Reason_REASON_LIMIT_EXCEEDED {
		t.Errorf("reason = %v, want LIMIT_EXCEEDED", got)
	}
}

// filesServer answers the pull request with count changed files at head, and files for its file list.
func filesServer(count int, files string) *provider.Server {
	head := strings.Repeat("a", 40)
	return serverOver(func(r *http.Request) (*http.Response, error) {
		if strings.HasSuffix(r.URL.Path, "/files") {
			return answer(files), nil
		}
		return answer(fmt.Sprintf(`{"number":32,"state":"open","html_url":"https://github.com/acme/shop/pull/32","changed_files":%d,"user":{"login":"a"},"head":{"ref":"c","sha":%q},"base":{"ref":"main"}}`, count, head)), nil
	})
}

func TestListChangedFiles_MapsEveryKindTheHostNames(t *testing.T) {
	t.Parallel()
	s := filesServer(5, `[{"filename":"a","status":"added"},{"filename":"b","status":"changed"},{"filename":"c","status":"unchanged"},{"filename":"d","status":"removed"},{"filename":"e","status":"copied","previous_filename":"a"}]`)
	resp, err := listChangedFiles(t, s, &scmv1.ListChangedFilesRequest{Repository: replay.Repository, Number: 32, PageSize: 5})
	if err != nil {
		t.Fatal(err)
	}
	want := []scmv1.FileChangeKind{
		scmv1.FileChangeKind_FILE_CHANGE_KIND_ADDED, scmv1.FileChangeKind_FILE_CHANGE_KIND_MODIFIED, scmv1.FileChangeKind_FILE_CHANGE_KIND_MODIFIED,
		scmv1.FileChangeKind_FILE_CHANGE_KIND_REMOVED, scmv1.FileChangeKind_FILE_CHANGE_KIND_COPIED,
	}
	if len(resp.Files) != len(want) {
		t.Fatalf("files = %v, want %d", resp.Files, len(want))
	}
	for i, f := range resp.Files {
		if f.ChangeKind != want[i] {
			t.Errorf("file %d kind = %v, want %v", i, f.ChangeKind, want[i])
		}
	}
	if resp.Files[4].PreviousPath != "a" || resp.Files[0].PreviousPath != "" {
		t.Errorf("previous paths = %q %q, want only the copy's", resp.Files[0].PreviousPath, resp.Files[4].PreviousPath)
	}
	if resp.NextPageToken != "" {
		t.Errorf("token = %q, want none: the host counts five files", resp.NextPageToken)
	}
}

func TestListChangedFiles_RefusesWhatItCannotTrust(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		count int
		files string
	}{
		"a bidi override in a path":  {1, `[{"filename":"src/\u202egp.exe","status":"added"}]`},
		"a line feed in a path":      {1, `[{"filename":"src/a\nb","status":"added"}]`},
		"a zero-width space":         {1, `[{"filename":"src/a\u200bb","status":"added"}]`},
		"an absolute path":           {1, `[{"filename":"/etc/passwd","status":"added"}]`},
		"a climbing path":            {1, `[{"filename":"a/../b","status":"added"}]`},
		"a backslash":                {1, `[{"filename":"a\\b","status":"added"}]`},
		"a path over 1024 bytes":     {1, fmt.Sprintf(`[{"filename":%q,"status":"added"}]`, strings.Repeat("p", 1025))},
		"a rename with no origin":    {1, `[{"filename":"a","status":"renamed"}]`},
		"a rename from a bad origin": {1, `[{"filename":"a","status":"renamed","previous_filename":"../a"}]`},
		"an unknown status":          {1, `[{"filename":"a","status":"merged"}]`},
		"fewer files than counted":   {2, `[{"filename":"a","status":"added"}]`},
		"none of the counted files":  {1, `[]`},
		"more files than counted":    {1, `[{"filename":"a","status":"added"},{"filename":"b","status":"added"}]`},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, err := listChangedFiles(t, filesServer(tc.count, tc.files), &scmv1.ListChangedFilesRequest{Repository: replay.Repository, Number: 32, PageSize: 5})
			if got := reason(t, err); got != pluginv1.Reason_REASON_UPSTREAM_ERROR {
				t.Errorf("reason = %v, want UPSTREAM_ERROR", got)
			}
		})
	}
}

func TestListChangedFiles_ARequestThatBreaksTheGrammarSendsNothing(t *testing.T) {
	t.Parallel()
	s := serverOver(func(r *http.Request) (*http.Response, error) { return nil, fmt.Errorf("sent %s", r.URL) })
	for name, req := range map[string]*scmv1.ListChangedFilesRequest{
		"no page size":            {Repository: replay.Repository, Number: 32},
		"page size 101":           {Repository: replay.Repository, Number: 32, PageSize: 101},
		"no number":               {Repository: replay.Repository, PageSize: 1},
		"a page past the bound":   {Repository: replay.Repository, Number: 32, PageSize: 100, PageToken: "31"},
		"a page token of letters": {Repository: replay.Repository, Number: 32, PageSize: 1, PageToken: "two"},
		"bad repository":          {Repository: "acme/shop.git", Number: 32, PageSize: 1},
	} {
		_, err := listChangedFiles(t, s, req)
		if got := reason(t, err); got != pluginv1.Reason_REASON_INVALID_ARGUMENT {
			t.Errorf("%s: reason = %v, want INVALID_ARGUMENT", name, got)
		}
	}
}

// The files request asks for the page by number and size only; the page past the last full one is the last.
func TestListChangedFiles_PagesByTheHostsCount(t *testing.T) {
	t.Parallel()
	var query url.Values
	head := strings.Repeat("a", 40)
	s := serverOver(func(r *http.Request) (*http.Response, error) {
		if strings.HasSuffix(r.URL.Path, "/files") {
			query = r.URL.Query()
			return answer(`[{"filename":"a","status":"added"},{"filename":"b","status":"added"}]`), nil
		}
		return answer(fmt.Sprintf(`{"number":32,"state":"open","html_url":"https://github.com/acme/shop/pull/32","changed_files":4,"user":{"login":"a"},"head":{"ref":"c","sha":%q},"base":{"ref":"main"}}`, head)), nil
	})
	resp, err := listChangedFiles(t, s, &scmv1.ListChangedFilesRequest{Repository: replay.Repository, Number: 32, PageSize: 2, PageToken: "2"})
	if err != nil {
		t.Fatal(err)
	}
	if query.Get("page") != "2" || query.Get("per_page") != "2" || len(query) != 2 {
		t.Errorf("query = %v, want page 2 of 2 and nothing else", query)
	}
	if resp.NextPageToken != "" || resp.HeadRevision != head {
		t.Errorf("answer = %v, want the last page at the head", resp)
	}
}
