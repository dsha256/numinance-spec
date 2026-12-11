// Package scmkit is the runnable skeleton of the scm conformance kit, version 1.3.0 (README.md in this directory lists the
// full case table; this package runs the subset a provider can pass with the fixtures a publisher supplies). It is the
// acceptance harness for a provider of numinance.ports.scm.v1: the harness reaches the provider however it likes (a host
// dispatching Invoke, a replay, a direct call) through Target, and the cases judge only what comes back. It imports the
// public spec only.
//
// The kit is generic: a publisher supplies a Subject, the repository and pull requests its provider can be asked about.
// The response rules (ValidateRepository, ValidatePullRequest, ValidateStatus) are the port's own and are also what a host
// enforces on any provider.
package scmkit

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	pluginv1 "github.com/numinance/numinance-spec/sdk/go/gen/numinance/plugin/v1"
	scmv1 "github.com/numinance/numinance-spec/sdk/go/gen/numinance/ports/scm/v1"
)

// CallError is the error a Target returns for a call the provider answered with FAILED; Reason is the reason of the
// diagnostic it carried. Any other error means the harness could not get an answer.
type CallError struct{ Reason pluginv1.Reason }

// Error implements error.
func (f *CallError) Error() string { return "provider failed the call: " + f.Reason.String() }

// Options are what the host puts in the ActionContext of a call.
type Options struct {
	// DryRun is ActionContext.dry_run.
	DryRun bool
	// Key is ActionContext.idempotency_key.
	Key string
}

// Target is the provider under test.
type Target interface {
	GetRepository(context.Context, Options, *scmv1.GetRepositoryRequest) (*scmv1.GetRepositoryResponse, error)
	GetBranchProtection(context.Context, Options, *scmv1.GetBranchProtectionRequest) (*scmv1.GetBranchProtectionResponse, error)
	OpenPullRequest(context.Context, Options, *scmv1.OpenPullRequestRequest) (*scmv1.OpenPullRequestResponse, error)
	GetPullRequestStatus(context.Context, Options, *scmv1.GetPullRequestStatusRequest) (*scmv1.GetPullRequestStatusResponse, error)
	MergePullRequest(context.Context, Options, *scmv1.MergePullRequestRequest) (*scmv1.MergePullRequestResponse, error)
	CommentOnPullRequest(context.Context, Options, *scmv1.CommentOnPullRequestRequest) (*scmv1.CommentOnPullRequestResponse, error)
	// The pull request loop's writes, since 1.3.0.
	MarkReadyForReview(context.Context, Options, *scmv1.MarkReadyForReviewRequest) (*scmv1.MarkReadyForReviewResponse, error)
	ReplyToReviewComment(context.Context, Options, *scmv1.ReplyToReviewCommentRequest) (*scmv1.ReplyToReviewCommentResponse, error)
	UpdateBranch(context.Context, Options, *scmv1.UpdateBranchRequest) (*scmv1.UpdateBranchResponse, error)
	// The reads of a pull request's reviews and changed files, since 1.3.0.
	ListReviews(context.Context, Options, *scmv1.ListReviewsRequest) (*scmv1.ListReviewsResponse, error)
	ListChangedFiles(context.Context, Options, *scmv1.ListChangedFilesRequest) (*scmv1.ListChangedFilesResponse, error)
}

// Subject is what a publisher supplies for the kit.
type Subject struct {
	Target Target
	// Repository exists and Missing does not.
	Repository, Missing string
	// Protected is a protected branch of Repository and Unprotected one that is not.
	Protected, Unprotected string
	// Open is a candidate branch with no pull request yet: the call opens one, and a second call answers it. DryRunOpen is
	// another such branch, which only a dry run touches.
	Open, DryRunOpen Candidate
	// Moved names a branch that does not point at Revision: opening a pull request for it is refused.
	Moved Candidate
	// Status is a pull request that is open and has checks and reviews.
	Status uint64
	// Merge is a pull request that merges at Head; MovedHead is one whose head is not Head; Closed is one that is closed.
	Merge          MergeFixture
	MovedHead      MergeFixture
	Closed         MergeFixture
	CommentTarget  uint64
	CommentKey     string
	CommentContent string
	// Loop holds the fixtures of the pull request loop's writes (CORE-011 to CORE-013).
	Loop LoopFixtures
	// Reads holds the fixtures of the reviews and changed-files reads (CORE-014 and CORE-015).
	Reads ReadFixtures
}

// ReadFixtures are the pull requests the reviews and changed-files reads are asked about.
type ReadFixtures struct {
	// Reviews is a pull request with more than one page of submitted reviews at ReviewsPageSize; among them, the reviewer whose
	// stable id is ApprovedBy approves the head ApprovedHead.
	Reviews                  uint64
	ReviewsPageSize          uint32
	ApprovedBy, ApprovedHead string
	// Files is a pull request that changes exactly FilePaths at the head FilesHead, more than one page at FilesPageSize.
	// TooManyFiles is one that changes more files than the host lists.
	Files         uint64
	FilesPageSize uint32
	FilesHead     string
	FilePaths     []string
	TooManyFiles  uint64
}

// LoopFixtures are the pull requests the loop's writes are asked about. Each MergeFixture's Base is unused.
type LoopFixtures struct {
	// Draft is an open draft at Head that the call marks ready; a repeat answers already_ready. DryRunDraft is another
	// draft only a dry run touches. MovedDraft is a draft whose head is not Head; ClosedDraft is a closed draft.
	Draft, DryRunDraft, MovedDraft, ClosedDraft MergeFixture
	// Reply is a review comment of pull request ReplyPull to reply to under ReplyKey with ReplyBody.
	ReplyPull           uint64
	ReplyComment        string
	ReplyKey, ReplyBody string
	// Behind is an open pull request at Head behind its base that a merge of the base updates; UpToDate is one that is not
	// behind; Conflicting is one whose rebase conflicts.
	Behind, UpToDate, Conflicting MergeFixture
}

// Candidate is a branch, the commit it must point at and the branch the pull request merges into.
type Candidate struct {
	Branch, Revision, Base, Title string
}

// MergeFixture is a pull request number and the head the caller verified.
type MergeFixture struct {
	Number uint64
	Head   string
	// Base is the branch the pull request was opened into.
	Base string
}

// Case is one conformance case: an id of the README table and the check.
type Case struct {
	ID, Name string
	Check    func(ctx context.Context, s Subject) error
}

// Cases returns the cases this skeleton runs, in README order.
func Cases() []Case {
	return []Case{
		{"CORE-001", "GetRepository: a default branch and the full commit it points to", core001},
		{"CORE-002", "GetRepository of a repository that does not exist is NOT_FOUND", core002},
		{"CORE-003", "a malformed repository name is INVALID_ARGUMENT", core003},
		{"CORE-004", "GetBranchProtection reports a protected and an unprotected branch", core004},
		{"CORE-005", "OpenPullRequest opens one pull request for the candidate and a repeat answers it", core005},
		{"CORE-006", "OpenPullRequest for a branch that does not point at head_revision is a conflict", core006},
		{"CORE-007", "OpenPullRequest with dry run opens nothing", core007},
		{"CORE-008", "GetPullRequestStatus: every field within its bounds", core008},
		{"CORE-009", "MergePullRequest merges the verified head, answers a repeat as done, refuses a moved head and a closed pull request", core009},
		{"CORE-010", "CommentOnPullRequest under one key adds one comment", core010},
		{"CORE-011", "MarkReadyForReview marks the verified draft ready once, refuses a moved head and a closed pull request, and a dry run changes nothing", core011},
		{"CORE-012", "ReplyToReviewComment under one key adds one reply", core012},
		{"CORE-013", "UpdateBranch updates a stale head once, answers an up-to-date head unchanged and refuses a conflicting update", core013},
		{"CORE-014", "ListReviews pages every submitted review within its bounds and reports the approval of the head by stable id", core014},
		{"CORE-015", "ListChangedFiles pages exactly the changed paths at one head and refuses a pull request it cannot list whole", core015},
	}
}

// Run runs every case against the subject as subtests of t.
func Run(t *testing.T, s Subject) {
	t.Helper()
	for _, c := range Cases() {
		t.Run(c.ID, func(t *testing.T) {
			if err := c.Check(t.Context(), s); err != nil {
				t.Errorf("%s (%s): %v", c.ID, c.Name, err)
			}
		})
	}
}

func wantReason(err error, reason pluginv1.Reason) error {
	var f *CallError
	if !errors.As(err, &f) || f.Reason != reason {
		return fmt.Errorf("error = %w, want a FAILED call with reason %s", err, reason)
	}
	return nil
}

func core001(ctx context.Context, s Subject) error {
	resp, err := s.Target.GetRepository(ctx, Options{}, &scmv1.GetRepositoryRequest{Repository: s.Repository})
	if err != nil {
		return err
	}
	return ValidateRepository(resp)
}

func core002(ctx context.Context, s Subject) error {
	_, err := s.Target.GetRepository(ctx, Options{}, &scmv1.GetRepositoryRequest{Repository: s.Missing})
	return wantReason(err, pluginv1.Reason_REASON_NOT_FOUND)
}

func core003(ctx context.Context, s Subject) error {
	for _, bad := range []string{"", "a", "a/b/c", "../x", "acme/..", "acme/shop.git", "acme/sh op", strings.Repeat("a", 101) + "/x"} {
		_, err := s.Target.GetRepository(ctx, Options{}, &scmv1.GetRepositoryRequest{Repository: bad})
		if e := wantReason(err, pluginv1.Reason_REASON_INVALID_ARGUMENT); e != nil {
			return fmt.Errorf("repository %q: %w", bad, e)
		}
	}
	return nil
}

func core004(ctx context.Context, s Subject) error {
	p, err := s.Target.GetBranchProtection(ctx, Options{}, &scmv1.GetBranchProtectionRequest{Repository: s.Repository, Branch: s.Protected})
	if err != nil {
		return err
	}
	if !p.GetProtected() || len(p.GetRequiredChecks()) > 64 {
		return fmt.Errorf("protected = %v with %d required checks, want a protected branch with at most 64", p.GetProtected(), len(p.GetRequiredChecks()))
	}
	u, err := s.Target.GetBranchProtection(ctx, Options{}, &scmv1.GetBranchProtectionRequest{Repository: s.Repository, Branch: s.Unprotected})
	if err != nil {
		return err
	}
	if u.GetProtected() || u.GetRequiredReviews() != 0 || len(u.GetRequiredChecks()) != 0 {
		return fmt.Errorf("an unprotected branch reported protection %v", u)
	}
	return nil
}

func open(c Candidate, repo string) *scmv1.OpenPullRequestRequest {
	return &scmv1.OpenPullRequestRequest{Repository: repo, HeadBranch: c.Branch, HeadRevision: c.Revision, BaseBranch: c.Base, Title: c.Title, Body: "Candidate."}
}

func core005(ctx context.Context, s Subject) error {
	first, err := s.Target.OpenPullRequest(ctx, Options{Key: "kit-open"}, open(s.Open, s.Repository))
	if err != nil {
		return err
	}
	if err := ValidatePullRequest(first.GetPullRequest()); err != nil {
		return err
	}
	pr := first.GetPullRequest()
	if pr.GetState() != scmv1.PullRequestState_PULL_REQUEST_STATE_OPEN || pr.GetHeadRevision() != s.Open.Revision || pr.GetHeadBranch() != s.Open.Branch || pr.GetBaseBranch() != s.Open.Base {
		return fmt.Errorf("pull request = %v, want an open one for %s at %s into %s", pr, s.Open.Branch, s.Open.Revision, s.Open.Base)
	}
	again, err := s.Target.OpenPullRequest(ctx, Options{Key: "kit-open"}, open(s.Open, s.Repository))
	if err != nil {
		return err
	}
	if again.GetPullRequest().GetNumber() != pr.GetNumber() || !again.GetExisting() {
		return fmt.Errorf("a repeat answered number %d existing=%v, want number %d existing=true: the pull request was opened twice", again.GetPullRequest().GetNumber(), again.GetExisting(), pr.GetNumber())
	}
	return nil
}

func core006(ctx context.Context, s Subject) error {
	_, err := s.Target.OpenPullRequest(ctx, Options{Key: "kit-moved"}, open(s.Moved, s.Repository))
	return wantReason(err, pluginv1.Reason_REASON_CONFLICT)
}

func core007(ctx context.Context, s Subject) error {
	resp, err := s.Target.OpenPullRequest(ctx, Options{DryRun: true, Key: "kit-dry"}, open(s.DryRunOpen, s.Repository))
	if err != nil {
		return err
	}
	if resp.GetPullRequest() != nil {
		return fmt.Errorf("a dry run answered pull request %v, want none: it would open one", resp.GetPullRequest())
	}
	return nil
}

func core008(ctx context.Context, s Subject) error {
	resp, err := s.Target.GetPullRequestStatus(ctx, Options{}, &scmv1.GetPullRequestStatusRequest{Repository: s.Repository, Number: s.Status})
	if err != nil {
		return err
	}
	return ValidateStatus(resp)
}

func core009(ctx context.Context, s Subject) error {
	req := func(f MergeFixture) *scmv1.MergePullRequestRequest {
		return &scmv1.MergePullRequestRequest{Repository: s.Repository, Number: f.Number, ExpectedHeadRevision: f.Head, ExpectedBaseBranch: f.Base}
	}
	_, err := s.Target.MergePullRequest(ctx, Options{Key: "kit-moved"}, req(s.MovedHead))
	if e := wantReason(err, pluginv1.Reason_REASON_CONFLICT); e != nil {
		return fmt.Errorf("moved head: %w", e)
	}
	_, err = s.Target.MergePullRequest(ctx, Options{Key: "kit-closed"}, req(s.Closed))
	if e := wantReason(err, pluginv1.Reason_REASON_CONFLICT); e != nil {
		return fmt.Errorf("closed: %w", e)
	}
	done, err := s.Target.MergePullRequest(ctx, Options{Key: "kit-merge"}, req(s.Merge))
	if err != nil {
		return err
	}
	if !revisionRe.MatchString(done.GetMergeRevision()) || done.GetAlreadyMerged() {
		return fmt.Errorf("merge = %v, want a merge revision and already_merged false", done)
	}
	if done.GetHeadRevision() != s.Merge.Head {
		return fmt.Errorf("merge head = %q, want the verified head %q", done.GetHeadRevision(), s.Merge.Head)
	}
	other := s.Merge
	other.Base = "release"
	_, err = s.Target.MergePullRequest(ctx, Options{Key: "kit-other-base"}, req(other))
	if e := wantReason(err, pluginv1.Reason_REASON_CONFLICT); e != nil {
		return fmt.Errorf("another base: %w", e)
	}
	again, err := s.Target.MergePullRequest(ctx, Options{Key: "kit-merge"}, req(s.Merge))
	if err != nil {
		return err
	}
	if again.GetMergeRevision() != done.GetMergeRevision() || !again.GetAlreadyMerged() || again.GetHeadRevision() != s.Merge.Head {
		return fmt.Errorf("a repeat = %v, want the first merge revision as already merged: a merge was done twice", again)
	}
	return nil
}

func core010(ctx context.Context, s Subject) error {
	req := &scmv1.CommentOnPullRequestRequest{Repository: s.Repository, Number: s.CommentTarget, Body: s.CommentContent}
	first, err := s.Target.CommentOnPullRequest(ctx, Options{Key: s.CommentKey}, req)
	if err != nil {
		return err
	}
	again, err := s.Target.CommentOnPullRequest(ctx, Options{Key: s.CommentKey}, req)
	if err != nil {
		return err
	}
	if first.GetCommentId() == "" || first.GetCommentId() != again.GetCommentId() {
		return fmt.Errorf("comment ids %q and %q, want one comment under one key", first.GetCommentId(), again.GetCommentId())
	}
	return nil
}

func core011(ctx context.Context, s Subject) error {
	req := func(f MergeFixture) *scmv1.MarkReadyForReviewRequest {
		return &scmv1.MarkReadyForReviewRequest{Repository: s.Repository, Number: f.Number, ExpectedHeadRevision: f.Head}
	}
	l := s.Loop
	_, err := s.Target.MarkReadyForReview(ctx, Options{Key: "kit-ready-moved"}, req(l.MovedDraft))
	if e := wantReason(err, pluginv1.Reason_REASON_CONFLICT); e != nil {
		return fmt.Errorf("moved head: %w", e)
	}
	_, err = s.Target.MarkReadyForReview(ctx, Options{Key: "kit-ready-closed"}, req(l.ClosedDraft))
	if e := wantReason(err, pluginv1.Reason_REASON_CONFLICT); e != nil {
		return fmt.Errorf("closed: %w", e)
	}
	dry, err := s.Target.MarkReadyForReview(ctx, Options{DryRun: true, Key: "kit-ready-dry"}, req(l.DryRunDraft))
	if err != nil {
		return err
	}
	if !dry.GetPullRequest().GetDraft() || dry.GetAlreadyReady() {
		return fmt.Errorf("a dry run answered %v, want the draft as it is", dry)
	}
	first, err := s.Target.MarkReadyForReview(ctx, Options{Key: "kit-ready"}, req(l.Draft))
	if err != nil {
		return err
	}
	if err := ValidatePullRequest(first.GetPullRequest()); err != nil {
		return err
	}
	if first.GetPullRequest().GetDraft() || first.GetAlreadyReady() || first.GetPullRequest().GetHeadRevision() != l.Draft.Head {
		return fmt.Errorf("mark ready = %v, want a ready pull request at %s marked now", first, l.Draft.Head)
	}
	again, err := s.Target.MarkReadyForReview(ctx, Options{Key: "kit-ready"}, req(l.Draft))
	if err != nil {
		return err
	}
	if again.GetPullRequest().GetDraft() || !again.GetAlreadyReady() {
		return fmt.Errorf("a repeat = %v, want already_ready: nothing changes twice", again)
	}
	return nil
}

func core012(ctx context.Context, s Subject) error {
	l := s.Loop
	req := &scmv1.ReplyToReviewCommentRequest{Repository: s.Repository, Number: l.ReplyPull, CommentId: l.ReplyComment, Body: l.ReplyBody}
	first, err := s.Target.ReplyToReviewComment(ctx, Options{Key: l.ReplyKey}, req)
	if err != nil {
		return err
	}
	again, err := s.Target.ReplyToReviewComment(ctx, Options{Key: l.ReplyKey}, req)
	if err != nil {
		return err
	}
	if first.GetCommentId() == "" || len(first.GetCommentId()) > 128 || first.GetCommentId() != again.GetCommentId() {
		return fmt.Errorf("reply ids %q and %q, want one reply under one key", first.GetCommentId(), again.GetCommentId())
	}
	return nil
}

func core013(ctx context.Context, s Subject) error {
	req := func(f MergeFixture, m scmv1.UpdateBranchMethod) *scmv1.UpdateBranchRequest {
		return &scmv1.UpdateBranchRequest{Repository: s.Repository, Number: f.Number, ExpectedHeadRevision: f.Head, Method: m}
	}
	l := s.Loop
	merge, rebase := scmv1.UpdateBranchMethod_UPDATE_BRANCH_METHOD_MERGE, scmv1.UpdateBranchMethod_UPDATE_BRANCH_METHOD_REBASE
	_, err := s.Target.UpdateBranch(ctx, Options{Key: "kit-update-conflict"}, req(l.Conflicting, rebase))
	if e := wantReason(err, pluginv1.Reason_REASON_CONFLICT); e != nil {
		return fmt.Errorf("conflicting: %w", e)
	}
	same, err := s.Target.UpdateBranch(ctx, Options{Key: "kit-update-same"}, req(l.UpToDate, merge))
	if err != nil {
		return err
	}
	if !same.GetAlreadyUpToDate() || same.GetHeadRevision() != l.UpToDate.Head {
		return fmt.Errorf("up to date = %v, want already_up_to_date at %s", same, l.UpToDate.Head)
	}
	first, err := s.Target.UpdateBranch(ctx, Options{Key: "kit-update"}, req(l.Behind, merge))
	if err != nil {
		return err
	}
	if first.GetAlreadyUpToDate() || !revisionRe.MatchString(first.GetHeadRevision()) || first.GetHeadRevision() == l.Behind.Head {
		return fmt.Errorf("update = %v, want a new head", first)
	}
	again, err := s.Target.UpdateBranch(ctx, Options{Key: "kit-update"}, req(l.Behind, merge))
	if err != nil {
		return err
	}
	if again.GetHeadRevision() != first.GetHeadRevision() {
		return fmt.Errorf("a repeat answered head %q, want the first update's %q: the branch was updated twice", again.GetHeadRevision(), first.GetHeadRevision())
	}
	return nil
}

// maxPages bounds the pages a read case follows: a token that never ends is a failure, not a loop.
const maxPages = 64

func core014(ctx context.Context, s Subject) error {
	r := s.Reads
	for _, n := range []uint32{0, 101} {
		_, err := s.Target.ListReviews(ctx, Options{}, &scmv1.ListReviewsRequest{Repository: s.Repository, Number: r.Reviews, PageSize: n})
		if e := wantReason(err, pluginv1.Reason_REASON_INVALID_ARGUMENT); e != nil {
			return fmt.Errorf("page size %d: %w", n, e)
		}
	}
	var all []*scmv1.Review
	token, pages := "", 0
	for {
		resp, err := s.Target.ListReviews(ctx, Options{}, &scmv1.ListReviewsRequest{Repository: s.Repository, Number: r.Reviews, PageSize: r.ReviewsPageSize, PageToken: token})
		if err != nil {
			return err
		}
		pages++
		if len(resp.GetReviews()) > int(r.ReviewsPageSize) {
			return fmt.Errorf("page %d holds %d reviews, more than the page size %d", pages, len(resp.GetReviews()), r.ReviewsPageSize)
		}
		for i, rv := range resp.GetReviews() {
			if err := ValidateReview(rv); err != nil {
				return fmt.Errorf("page %d review %d: %w", pages, i, err)
			}
		}
		all = append(all, resp.GetReviews()...)
		if token = resp.GetNextPageToken(); token == "" {
			break
		}
		if pages == maxPages || len(token) > 1024 || !isPrintable(token) {
			return errors.New("the next page token never ends or breaks its bound")
		}
	}
	if pages < 2 {
		return fmt.Errorf("read %d page, want more than one: the fixture pages", pages)
	}
	for _, rv := range all {
		if rv.GetReviewer().GetId() == r.ApprovedBy && rv.GetState() == scmv1.ReviewState_REVIEW_STATE_APPROVED && rv.GetRevision() == r.ApprovedHead {
			return nil
		}
	}
	return fmt.Errorf("no review approves %s by reviewer id %s among %d reviews", r.ApprovedHead, r.ApprovedBy, len(all))
}

func core015(ctx context.Context, s Subject) error {
	r := s.Reads
	_, err := s.Target.ListChangedFiles(ctx, Options{}, &scmv1.ListChangedFilesRequest{Repository: s.Repository, Number: r.Files})
	if e := wantReason(err, pluginv1.Reason_REASON_INVALID_ARGUMENT); e != nil {
		return fmt.Errorf("no page size: %w", e)
	}
	_, err = s.Target.ListChangedFiles(ctx, Options{}, &scmv1.ListChangedFilesRequest{Repository: s.Repository, Number: r.TooManyFiles, PageSize: r.FilesPageSize})
	if e := wantReason(err, pluginv1.Reason_REASON_LIMIT_EXCEEDED); e != nil {
		return fmt.Errorf("too many files: %w", e)
	}
	var paths []string
	token, pages := "", 0
	for {
		resp, err := s.Target.ListChangedFiles(ctx, Options{}, &scmv1.ListChangedFilesRequest{Repository: s.Repository, Number: r.Files, PageSize: r.FilesPageSize, PageToken: token})
		if err != nil {
			return err
		}
		pages++
		if resp.GetHeadRevision() != r.FilesHead {
			return fmt.Errorf("page %d is of head %q, want %q", pages, resp.GetHeadRevision(), r.FilesHead)
		}
		if len(resp.GetFiles()) > int(r.FilesPageSize) {
			return fmt.Errorf("page %d holds %d files, more than the page size %d", pages, len(resp.GetFiles()), r.FilesPageSize)
		}
		for i, f := range resp.GetFiles() {
			if err := ValidateChangedFile(f); err != nil {
				return fmt.Errorf("page %d file %d: %w", pages, i, err)
			}
			paths = append(paths, f.GetPath())
		}
		if token = resp.GetNextPageToken(); token == "" {
			break
		}
		if pages == maxPages || len(token) > 1024 || !isPrintable(token) {
			return errors.New("the next page token never ends or breaks its bound")
		}
	}
	if pages < 2 {
		return fmt.Errorf("read %d page, want more than one: the fixture pages", pages)
	}
	got, want := slices.Sorted(slices.Values(paths)), slices.Sorted(slices.Values(r.FilePaths))
	if !slices.Equal(got, want) {
		return fmt.Errorf("changed paths = %q, want exactly %q", got, want)
	}
	return nil
}

var (
	revisionRe = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})$`)
	branchRe   = regexp.MustCompile(`^[^\x00-\x20\x7f~^:?*\[\\]{1,255}$`)
)

// ValidateRepository applies the response rules of GetRepository.
func ValidateRepository(r *scmv1.GetRepositoryResponse) error {
	if !branchRe.MatchString(r.GetDefaultBranch()) || !revisionRe.MatchString(r.GetDefaultBranchHead()) {
		return errors.New("a repository answer names a default branch that is not a branch name or a head that is not a full commit id")
	}
	return nil
}

// ValidatePullRequest applies the response rules of a pull request: a number in 1 to 2^53-1, a closed state, branch names, a
// full commit id for the head and an https URL of at most 1024 bytes.
func ValidatePullRequest(p *scmv1.PullRequest) error {
	switch {
	case p == nil:
		return errors.New("no pull request")
	case p.GetNumber() < 1 || p.GetNumber() >= 1<<53:
		return errors.New("a pull request number outside 1 to 2^53-1")
	case p.GetState() < scmv1.PullRequestState_PULL_REQUEST_STATE_OPEN || p.GetState() > scmv1.PullRequestState_PULL_REQUEST_STATE_MERGED:
		return errors.New("a pull request state outside the enum")
	case !branchRe.MatchString(p.GetHeadBranch()) || !branchRe.MatchString(p.GetBaseBranch()):
		return errors.New("a pull request branch that is not a branch name")
	case !revisionRe.MatchString(p.GetHeadRevision()):
		return errors.New("a pull request head that is not a full commit id")
	case p.GetUrl() != "" && (len(p.GetUrl()) > 1024 || !strings.HasPrefix(p.GetUrl(), "https://") || !isPrintable(p.GetUrl())):
		return errors.New("a pull request URL that is not a bounded https URL")
	}
	return nil
}

// ValidateStatus applies the response rules of GetPullRequestStatus.
func ValidateStatus(r *scmv1.GetPullRequestStatusResponse) error {
	if err := ValidatePullRequest(r.GetPullRequest()); err != nil {
		return err
	}
	if r.GetMergeability() < scmv1.Mergeability_MERGEABILITY_MERGEABLE || r.GetMergeability() > scmv1.Mergeability_MERGEABILITY_UNKNOWN {
		return errors.New("a mergeability outside the enum")
	}
	if len(r.GetChecks()) > 256 {
		return errors.New("more than 256 checks")
	}
	seen := map[string]bool{}
	for _, c := range r.GetChecks() {
		if c.GetName() == "" || len(c.GetName()) > 256 || !isPrintable(c.GetName()) || seen[c.GetName()] ||
			c.GetConclusion() < scmv1.CheckConclusion_CHECK_CONCLUSION_PENDING || c.GetConclusion() > scmv1.CheckConclusion_CHECK_CONCLUSION_NEUTRAL {
			return errors.New("a check with no name, an unbounded or repeated name, or a conclusion outside the enum")
		}
		seen[c.GetName()] = true
	}
	merged := r.GetPullRequest().GetState() == scmv1.PullRequestState_PULL_REQUEST_STATE_MERGED
	if merged != (r.GetMergeRevision() != "") || (merged && !revisionRe.MatchString(r.GetMergeRevision())) {
		return errors.New("a merge revision that does not match the merged state")
	}
	return nil
}

// ValidateReview applies the response rules of one review of ListReviews: bounded printable ids and login, a reviewer kind and a
// state inside their enums, a full commit id or none, and a submission time.
func ValidateReview(r *scmv1.Review) error {
	rv := r.GetReviewer()
	switch {
	case r.GetReviewId() == "" || len(r.GetReviewId()) > 128 || !isPrintable(r.GetReviewId()):
		return errors.New("a review id that is empty, over 128 bytes or not printable")
	case rv == nil || rv.GetId() == "" || len(rv.GetId()) > 128 || !isPrintable(rv.GetId()):
		return errors.New("a reviewer with no stable id, or one over 128 bytes or not printable")
	case rv.GetLogin() == "" || len(rv.GetLogin()) > 256 || !isPrintable(rv.GetLogin()):
		return errors.New("a reviewer login that is empty, over 256 bytes or not printable")
	case rv.GetKind() < scmv1.ReviewerKind_REVIEWER_KIND_HUMAN || rv.GetKind() > scmv1.ReviewerKind_REVIEWER_KIND_BOT:
		return errors.New("a reviewer kind outside the enum")
	case r.GetState() < scmv1.ReviewState_REVIEW_STATE_APPROVED || r.GetState() > scmv1.ReviewState_REVIEW_STATE_DISMISSED:
		return errors.New("a review state outside the enum")
	case r.GetRevision() != "" && !revisionRe.MatchString(r.GetRevision()):
		return errors.New("a review revision that is not a full commit id")
	case r.GetSubmittedAt() == nil || r.GetSubmittedAt().CheckValid() != nil:
		return errors.New("a review with no valid submission time")
	}
	return nil
}

// ValidateChangedFile applies the response rules of one file of ListChangedFiles: a path in the path grammar, a change kind
// inside its enum, and a previous path in the path grammar exactly for a rename or a copy.
func ValidateChangedFile(f *scmv1.ChangedFile) error {
	moved := f.GetChangeKind() == scmv1.FileChangeKind_FILE_CHANGE_KIND_RENAMED || f.GetChangeKind() == scmv1.FileChangeKind_FILE_CHANGE_KIND_COPIED
	switch {
	case !isPath(f.GetPath()):
		return errors.New("a changed file path outside the path grammar")
	case f.GetChangeKind() < scmv1.FileChangeKind_FILE_CHANGE_KIND_ADDED || f.GetChangeKind() > scmv1.FileChangeKind_FILE_CHANGE_KIND_COPIED:
		return errors.New("a change kind outside the enum")
	case moved && !isPath(f.GetPreviousPath()):
		return errors.New("a rename or copy whose previous path is outside the path grammar")
	case !moved && f.GetPreviousPath() != "":
		return errors.New("a previous path on a change that is not a rename or a copy")
	}
	return nil
}

// isPath reports whether s is in the path grammar of scm.proto (Formats): 1 to 1024 printable bytes, relative, '/'-separated,
// no '\' and no empty, '.' or '..' segment.
func isPath(s string) bool {
	if s == "" || len(s) > 1024 || s[0] == '/' || strings.Contains(s, "\\") || !isPrintable(s) {
		return false
	}
	for _, seg := range strings.Split(s, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return false
		}
	}
	return true
}

func isPrintable(s string) bool {
	if !utf8.ValidString(s) {
		return false
	}
	for _, r := range s {
		if r != ' ' && !unicode.IsLetter(r) && !unicode.IsMark(r) && !unicode.IsNumber(r) && !unicode.IsPunct(r) && !unicode.IsSymbol(r) {
			return false
		}
	}
	return true
}
