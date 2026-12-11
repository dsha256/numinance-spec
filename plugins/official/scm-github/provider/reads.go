package provider

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"google.golang.org/protobuf/types/known/timestamppb"

	scmv1 "github.com/numinance/numinance-spec/sdk/go/gen/numinance/ports/scm/v1"

	"github.com/numinance/numinance-spec/plugins/official/internal/ghprovider"
)

// The three reads of scm 1.3.0 that the self-heal and review-comment loops take (WP-30): ListReviewComments, ListCheckRuns and
// GetMergeability. Every answer is the host's claim and untrusted: ids and commits are checked against their grammar, text is
// bounded and stripped of non-printable characters, and a violation of a bound is UPSTREAM_ERROR, never a repaired value. A page
// token is the number of the host's page, so it is never a link the host chose; a list the host has more of than maxPages pages
// is refused by the caller's paging, never cut here.

const (
	maxCommentText = 16384
	maxSummary     = 4096
	maxIDLen       = 128
)

// pageToken decodes a page token: empty is the first page, otherwise a decimal page number from 2 that this provider
// issued. Anything else is INVALID_ARGUMENT.
func pageToken(tok string) (int, error) {
	if tok == "" {
		return 1, nil
	}
	n, err := strconv.Atoi(tok)
	if err != nil || n < 2 || n > 1<<20 || strconv.Itoa(n) != tok {
		return 0, invalid()
	}
	return n, nil
}

// pageSizeOf checks the 1 to 100 page size of a request.
func pageSizeOf(n uint32) (int, error) {
	if n < 1 || n > pageSize {
		return 0, invalid()
	}
	return int(n), nil
}

// stripText returns the host's text with the line endings of the host normalised to a line feed and every character that is not
// printable (control, bidirectional, zero-width and other format characters) dropped, or false when the text is over hi bytes
// before the strip or is not UTF-8. The text stays untrusted data after it.
func stripText(s string, hi int) (string, bool) {
	if len(s) > hi*4 || !utf8.ValidString(s) {
		return "", false
	}
	s = strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == ' ', r == '\t', r == '\n':
		case unicode.IsLetter(r), unicode.IsMark(r), unicode.IsNumber(r), unicode.IsPunct(r), unicode.IsSymbol(r):
		default:
			continue
		}
		b.WriteRune(r)
	}
	out := b.String()
	if len(out) > hi {
		return "", false
	}
	return out, true
}

// hostTime parses an RFC 3339 time of the host; an empty string is no time (nil), and anything else that is not a time is
// UPSTREAM_ERROR.
func hostTime(s string) (t *timestamppb.Timestamp, err error) {
	if s == "" {
		return nil, err
	}
	parsed, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return nil, upstream()
	}
	return timestamppb.New(parsed), nil
}

type ghReviewComment struct {
	ID        uint64 `json:"id"`
	Body      string `json:"body"`
	Path      string `json:"path"`
	Line      *int   `json:"line"`
	CommitID  string `json:"commit_id"`
	InReplyTo uint64 `json:"in_reply_to_id"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
	User      struct {
		ID    uint64 `json:"id"`
		Login string `json:"login"`
		Type  string `json:"type"`
	} `json:"user"`
	// App is set on a comment an installation made as itself.
	App *struct {
		ID uint64 `json:"id"`
	} `json:"performed_via_github_app"`
}

func listReviewComments(ctx context.Context, c *ghprovider.Call, m *scmv1.ListReviewCommentsRequest) (*scmv1.ListReviewCommentsResponse, error) {
	owner, name, err := repository(m.GetRepository())
	if err != nil {
		return nil, err
	}
	size, err := pageSizeOf(m.GetPageSize())
	if err != nil {
		return nil, err
	}
	page, err := pageToken(m.GetPageToken())
	if err != nil {
		return nil, err
	}
	if m.GetNumber() < 1 || m.GetNumber() > maxPullNumber || (m.GetSince() != nil && m.GetSince().CheckValid() != nil) {
		return nil, invalid()
	}
	cl, err := c.Client(ctx)
	if err != nil {
		return nil, err
	}
	q := []string{"per_page", strconv.Itoa(size), "page", strconv.Itoa(page), "sort", "created", "direction", "asc"}
	if m.GetSince() != nil {
		q = append(q, "since", m.GetSince().AsTime().UTC().Format(time.RFC3339))
	}
	var got []ghReviewComment
	path := repoPathOf(owner, name) + "/pulls/" + strconv.FormatUint(m.GetNumber(), 10) + "/comments" + ghprovider.Query(q...)
	if _, err := cl.Do(ctx, http.MethodGet, path, nil, &got); err != nil {
		return nil, ghprovider.Failure(ctx, err)
	}
	if len(got) > size {
		return nil, upstream()
	}
	resp := &scmv1.ListReviewCommentsResponse{}
	for _, g := range got {
		rc, err := reviewComment(g)
		if err != nil {
			return nil, err
		}
		resp.Comments = append(resp.Comments, rc)
	}
	// A full page may have a successor; the caller reads on until a page is short, and the host's own bound is the caller's.
	if len(got) == size {
		resp.NextPageToken = strconv.Itoa(page + 1)
	}
	return resp, nil
}

func reviewComment(g ghReviewComment) (*scmv1.ReviewComment, error) {
	if g.ID == 0 || g.User.ID == 0 || clean(g.User.Login) != nil || g.User.Login == "" {
		return nil, upstream()
	}
	body, ok := stripText(g.Body, maxCommentText)
	if !ok {
		return nil, upstream()
	}
	rc := &scmv1.ReviewComment{
		CommentId: strconv.FormatUint(g.ID, 10), AuthorId: strconv.FormatUint(g.User.ID, 10), AuthorLogin: g.User.Login,
		AuthorIsBot: g.User.Type == "Bot" || g.App != nil, Body: body,
	}
	if g.Path != "" {
		if repoPath(g.Path, false) != nil {
			return nil, upstream()
		}
		rc.Path = g.Path
	}
	if g.Line != nil {
		if *g.Line < 0 || *g.Line > 1<<31 {
			return nil, upstream()
		}
		rc.Line = uint32(*g.Line) //nolint:gosec // bounded above
	}
	if g.CommitID != "" {
		var err error
		if rc.Revision, err = commit(g.CommitID); err != nil {
			return nil, err
		}
	}
	if g.InReplyTo != 0 {
		rc.InReplyTo = strconv.FormatUint(g.InReplyTo, 10)
	}
	var err error
	if rc.CreatedAt, err = hostTime(g.CreatedAt); err != nil || rc.CreatedAt == nil {
		return nil, upstream()
	}
	if rc.UpdatedAt, err = hostTime(g.UpdatedAt); err != nil {
		return nil, err
	}
	if rc.UpdatedAt == nil {
		rc.UpdatedAt = rc.CreatedAt
	}
	return rc, nil
}

func listCheckRuns(ctx context.Context, c *ghprovider.Call, m *scmv1.ListCheckRunsRequest) (*scmv1.ListCheckRunsResponse, error) {
	owner, name, err := repository(m.GetRepository())
	if err != nil {
		return nil, err
	}
	if err := revision(m.GetRevision()); err != nil {
		return nil, err
	}
	size, err := pageSizeOf(m.GetPageSize())
	if err != nil {
		return nil, err
	}
	page, err := pageToken(m.GetPageToken())
	if err != nil {
		return nil, err
	}
	cl, err := c.Client(ctx)
	if err != nil {
		return nil, err
	}
	var cr struct {
		Total int `json:"total_count"`
		Runs  []struct {
			ID          uint64 `json:"id"`
			Name        string `json:"name"`
			Status      string `json:"status"`
			Conclusion  string `json:"conclusion"`
			StartedAt   string `json:"started_at"`
			CompletedAt string `json:"completed_at"`
			DetailsURL  string `json:"details_url"`
			Output      struct {
				Summary string `json:"summary"`
			} `json:"output"`
		} `json:"check_runs"`
	}
	path := repoPathOf(owner, name) + "/commits/" + m.GetRevision() + "/check-runs" + ghprovider.Query("per_page", strconv.Itoa(size), "page", strconv.Itoa(page))
	if _, err := cl.Do(ctx, http.MethodGet, path, nil, &cr); err != nil {
		return nil, ghprovider.Failure(ctx, err)
	}
	if len(cr.Runs) > size || cr.Total < 0 {
		return nil, upstream()
	}
	resp := &scmv1.ListCheckRunsResponse{}
	for _, r := range cr.Runs {
		if r.ID == 0 || r.Name == "" || clean(r.Name) != nil {
			return nil, upstream()
		}
		run := &scmv1.CheckRun{Name: r.Name, Conclusion: conclusion(r.Status, r.Conclusion), CheckRunId: strconv.FormatUint(r.ID, 10)}
		if run.StartedAt, err = hostTime(r.StartedAt); err != nil {
			return nil, err
		}
		if run.CompletedAt, err = hostTime(r.CompletedAt); err != nil {
			return nil, err
		}
		// The summary and the link are for people and never fetched or acted on: a value that breaks its bound is left out rather
		// than failing the read of the checks, which the loop needs whole.
		if s, ok := stripText(r.Output.Summary, maxSummary); ok {
			run.Summary = s
		}
		if u, err := httpsURL(r.DetailsURL); err == nil {
			run.DetailsUrl = u
		}
		resp.CheckRuns = append(resp.CheckRuns, run)
	}
	if page*size < cr.Total && len(cr.Runs) == size {
		resp.NextPageToken = strconv.Itoa(page + 1)
	}
	return resp, nil
}

func getMergeability(ctx context.Context, c *ghprovider.Call, m *scmv1.GetMergeabilityRequest) (*scmv1.GetMergeabilityResponse, error) {
	owner, name, err := repository(m.GetRepository())
	if err != nil {
		return nil, err
	}
	if m.GetNumber() < 1 || m.GetNumber() > maxPullNumber {
		return nil, invalid()
	}
	cl, err := c.Client(ctx)
	if err != nil {
		return nil, err
	}
	repo := repoPathOf(owner, name)
	var p ghPull
	if _, err := cl.Do(ctx, http.MethodGet, repo+"/pulls/"+strconv.FormatUint(m.GetNumber(), 10), nil, &p); err != nil {
		return nil, ghprovider.Failure(ctx, err)
	}
	pr, err := pullRequest(p)
	if err != nil {
		return nil, err
	}
	// The base head is read from the branch itself: the pull request's own base commit is the one it was last synced to.
	base, err := branchHead(ctx, cl, repo, pr.GetBaseBranch())
	if err != nil {
		return nil, ghprovider.Failure(ctx, err)
	}
	behind, err := compare(ctx, cl, repo, base, pr.GetHeadRevision())
	if err != nil {
		return nil, err
	}
	return &scmv1.GetMergeabilityResponse{
		Mergeability: mergeability(p.Mergeable), HeadRevision: pr.GetHeadRevision(), BaseRevision: base, UpToDate: behind == 0,
	}, nil
}
