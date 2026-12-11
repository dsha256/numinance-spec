package provider

import (
	"context"
	"net/http"
	"strconv"

	scmv1 "github.com/numinance/numinance-spec/sdk/go/gen/numinance/ports/scm/v1"

	"github.com/numinance/numinance-spec/plugins/official/internal/ghprovider"
)

// The two reads of scm 1.3.0 that the review-comment loop and the repository-memory approval take: ListReviews and
// ListChangedFiles. They follow reads.go: every answer is the host's claim and untrusted; ids, logins, commits and paths are
// checked against their grammar and refused, never repaired or stripped, because a reader matches on them; a violation is
// UPSTREAM_ERROR; a page token is the number of the host's page and never a link the host chose. The client refuses
// redirects, bounds every answer to 4 MiB and every exchange to 30 seconds (ghprovider); a redirect it did not follow, or any other
// answer that is not 200, is UPSTREAM_ERROR here, so a list is never read as empty from an answer that holds none.

// maxChangedFiles is the most files GitHub lists for one pull request; a pull request with more is refused, never cut.
const maxChangedFiles = 3000

type ghReview struct {
	ID          uint64 `json:"id"`
	State       string `json:"state"`
	CommitID    string `json:"commit_id"`
	SubmittedAt string `json:"submitted_at"`
	User        *struct {
		ID    uint64 `json:"id"`
		Login string `json:"login"`
		Type  string `json:"type"`
	} `json:"user"`
}

func listReviews(ctx context.Context, c *ghprovider.Call, m *scmv1.ListReviewsRequest) (*scmv1.ListReviewsResponse, error) {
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
	if m.GetNumber() < 1 || m.GetNumber() > maxPullNumber {
		return nil, invalid()
	}
	cl, err := c.Client(ctx)
	if err != nil {
		return nil, err
	}
	var got []ghReview
	path := repoPathOf(owner, name) + "/pulls/" + strconv.FormatUint(m.GetNumber(), 10) + "/reviews" +
		ghprovider.Query("per_page", strconv.Itoa(size), "page", strconv.Itoa(page))
	if err := getOK(ctx, cl, path, &got); err != nil {
		return nil, err
	}
	if len(got) > size {
		return nil, upstream()
	}
	resp := &scmv1.ListReviewsResponse{}
	for _, g := range got {
		// A pending review is visible only to its author and is not submitted: it is never listed.
		if g.State == "PENDING" {
			continue
		}
		r, err := review(g)
		if err != nil {
			return nil, err
		}
		resp.Reviews = append(resp.Reviews, r)
	}
	// A full page of the host's may have a successor, pending reviews included; the caller reads on until a page is short.
	if len(got) == size {
		resp.NextPageToken = strconv.Itoa(page + 1)
	}
	return resp, nil
}

func review(g ghReview) (*scmv1.Review, error) {
	if g.ID == 0 || g.User == nil || g.User.ID == 0 || g.User.Login == "" || clean(g.User.Login) != nil {
		return nil, upstream()
	}
	r := &scmv1.Review{
		ReviewId: strconv.FormatUint(g.ID, 10),
		Reviewer: &scmv1.Reviewer{Id: strconv.FormatUint(g.User.ID, 10), Login: g.User.Login},
	}
	switch g.User.Type {
	case "User":
		r.Reviewer.Kind = scmv1.ReviewerKind_REVIEWER_KIND_HUMAN
	case "Bot":
		r.Reviewer.Kind = scmv1.ReviewerKind_REVIEWER_KIND_BOT
	default:
		return nil, upstream()
	}
	switch g.State {
	case "APPROVED":
		r.State = scmv1.ReviewState_REVIEW_STATE_APPROVED
	case "CHANGES_REQUESTED":
		r.State = scmv1.ReviewState_REVIEW_STATE_CHANGES_REQUESTED
	case "COMMENTED":
		r.State = scmv1.ReviewState_REVIEW_STATE_COMMENTED
	case "DISMISSED":
		r.State = scmv1.ReviewState_REVIEW_STATE_DISMISSED
	default:
		return nil, upstream()
	}
	if g.CommitID != "" {
		var err error
		if r.Revision, err = commit(g.CommitID); err != nil {
			return nil, err
		}
	}
	var err error
	if r.SubmittedAt, err = hostTime(g.SubmittedAt); err != nil || r.SubmittedAt == nil {
		return nil, upstream()
	}
	return r, nil
}

// ghPullFiles is the pull request with the host's count of its changed files.
type ghPullFiles struct {
	ghPull
	ChangedFiles *int `json:"changed_files"`
}

type ghFile struct {
	Filename         string `json:"filename"`
	Status           string `json:"status"`
	PreviousFilename string `json:"previous_filename"`
}

func listChangedFiles(ctx context.Context, c *ghprovider.Call, m *scmv1.ListChangedFilesRequest) (*scmv1.ListChangedFilesResponse, error) {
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
	// No page of a listable pull request starts past the host's bound; such a token was never issued here.
	if m.GetNumber() < 1 || m.GetNumber() > maxPullNumber || (page-1)*size >= maxChangedFiles {
		return nil, invalid()
	}
	cl, err := c.Client(ctx)
	if err != nil {
		return nil, err
	}
	pull := repoPathOf(owner, name) + "/pulls/" + strconv.FormatUint(m.GetNumber(), 10)
	head, total, err := pullHead(ctx, cl, pull)
	if err != nil {
		return nil, err
	}
	if total > maxChangedFiles {
		return nil, ghprovider.Fail(limitReason)
	}
	var got []ghFile
	if err := getOK(ctx, cl, pull+"/files"+ghprovider.Query("per_page", strconv.Itoa(size), "page", strconv.Itoa(page)), &got); err != nil {
		return nil, err
	}
	// The page holds exactly what the host's own count leaves for it: a host that lists fewer files than it counts would answer
	// a list a reader takes as whole, so it is refused.
	if len(got) != min(max(total-(page-1)*size, 0), size) {
		return nil, upstream()
	}
	resp := &scmv1.ListChangedFilesResponse{HeadRevision: head}
	for _, g := range got {
		f, err := changedFile(g)
		if err != nil {
			return nil, err
		}
		resp.Files = append(resp.Files, f)
	}
	// The files answer names no commit: the head is read before and after it, and a head that moved in between is a conflict,
	// so the page is never attributed to a head it was not read at.
	after, _, err := pullHead(ctx, cl, pull)
	if err != nil {
		return nil, err
	}
	if after != head {
		return nil, ghprovider.Fail(conflictReason)
	}
	if len(got) == size && page*size < total {
		resp.NextPageToken = strconv.Itoa(page + 1)
	}
	return resp, nil
}

// pullHead reads a pull request and returns its head and the host's count of its changed files.
func pullHead(ctx context.Context, cl ghprovider.Client, pull string) (string, int, error) {
	var p ghPullFiles
	if err := getOK(ctx, cl, pull, &p); err != nil {
		return "", 0, err
	}
	pr, err := pullRequest(p.ghPull)
	if err != nil {
		return "", 0, err
	}
	if p.ChangedFiles == nil || *p.ChangedFiles < 0 {
		return "", 0, upstream()
	}
	return pr.GetHeadRevision(), *p.ChangedFiles, nil
}

func changedFile(g ghFile) (*scmv1.ChangedFile, error) {
	if repoPath(g.Filename, false) != nil {
		return nil, upstream()
	}
	f := &scmv1.ChangedFile{Path: g.Filename}
	switch g.Status {
	case "added":
		f.ChangeKind = scmv1.FileChangeKind_FILE_CHANGE_KIND_ADDED
	case "modified", "changed", "unchanged":
		// A change of mode or type only, and a file the host lists with no change of its own, are listed as modified: a
		// reader that asks which paths a pull request touches is never told fewer.
		f.ChangeKind = scmv1.FileChangeKind_FILE_CHANGE_KIND_MODIFIED
	case "removed":
		f.ChangeKind = scmv1.FileChangeKind_FILE_CHANGE_KIND_REMOVED
	case "renamed", "copied":
		f.ChangeKind = scmv1.FileChangeKind_FILE_CHANGE_KIND_RENAMED
		if g.Status == "copied" {
			f.ChangeKind = scmv1.FileChangeKind_FILE_CHANGE_KIND_COPIED
		}
		if repoPath(g.PreviousFilename, false) != nil {
			return nil, upstream()
		}
		f.PreviousPath = g.PreviousFilename
	default:
		return nil, upstream()
	}
	return f, nil
}

// getOK reads path into out and refuses any answer that is not 200.
func getOK(ctx context.Context, cl ghprovider.Client, path string, out any) error {
	status, err := cl.Do(ctx, http.MethodGet, path, nil, out)
	if err != nil {
		return ghprovider.Failure(ctx, err)
	}
	if status != http.StatusOK {
		return upstream()
	}
	return nil
}
