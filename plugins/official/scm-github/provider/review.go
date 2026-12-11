package provider

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	scmv1 "github.com/numinance/numinance-spec/sdk/go/gen/numinance/ports/scm/v1"

	"github.com/numinance/numinance-spec/plugins/official/internal/ghprovider"
)

// The pull request loop's writes of scm 1.3.0 (WP-30). The REST API has no verb that marks a draft ready or rebases a head
// branch, so both go through the GraphQL API on the same destination (api.github.com/graphql), with the pull request's node id
// read from the REST answer. A reply goes through REST.

const (
	markReadyMutation = "mutation($id:ID!){markPullRequestReadyForReview(input:{pullRequestId:$id}){pullRequest{isDraft}}}"
	updateMutation    = "mutation($id:ID!,$head:GitObjectID!,$method:PullRequestBranchUpdateMethod!){updatePullRequestBranch(input:{pullRequestId:$id,expectedHeadOid:$head,updateMethod:$method}){pullRequest{headRefOid}}}"
)

// commentIDRe is the grammar of a GitHub review comment id: a decimal number. scm.proto allows any opaque id of 128 printable
// bytes; this provider sends only what its host can name.
var commentIDRe = regexp.MustCompile(`^[1-9]\d{0,19}$`)

// nodeIDRe bounds the GraphQL node id the host reports for a pull request before it is sent back.
var nodeIDRe = regexp.MustCompile(`^[A-Za-z0-9_=-]{1,128}$`)

// errGraphQL is a GraphQL answer that carries errors: the host refused the mutation and changed nothing it reports.
var errGraphQL = errors.New("the GraphQL answer carries errors")

// graphql sends one GraphQL document and decodes its data into out. An answer with errors is errGraphQL; the error text is the
// host's and is never read.
func graphql(ctx context.Context, cl ghprovider.Client, query string, vars map[string]string, out any) error {
	var resp struct {
		Data   json.RawMessage   `json:"data"`
		Errors []json.RawMessage `json:"errors"`
	}
	if _, err := cl.Do(ctx, http.MethodPost, "/graphql", map[string]any{"query": query, "variables": vars}, &resp); err != nil {
		return err
	}
	if len(resp.Errors) > 0 || len(resp.Data) == 0 || string(resp.Data) == "null" {
		return errGraphQL
	}
	if err := json.Unmarshal(resp.Data, out); err != nil {
		return upstream()
	}
	return nil
}

// openAt reads a pull request and checks that it is open at the head the caller verified: a closed or merged one, or one whose
// head moved, is CONFLICT (the port's FAILED_PRECONDITION). It returns the raw answer too, for the node id and the draft flag.
func openAt(ctx context.Context, cl ghprovider.Client, repo string, number uint64, head string) (ghPull, *scmv1.PullRequest, error) {
	var p ghPull
	if _, err := cl.Do(ctx, http.MethodGet, repo+"/pulls/"+strconv.FormatUint(number, 10), nil, &p); err != nil {
		return ghPull{}, nil, ghprovider.Failure(ctx, err)
	}
	pr, err := pullRequest(p)
	if err != nil {
		return ghPull{}, nil, err
	}
	if pr.GetNumber() != number || pr.GetState() != scmv1.PullRequestState_PULL_REQUEST_STATE_OPEN {
		return ghPull{}, nil, ghprovider.Fail(conflictReason)
	}
	if head != "" && pr.GetHeadRevision() != head {
		return p, pr, ghprovider.Fail(conflictReason)
	}
	return p, pr, nil
}

func markReadyForReview(ctx context.Context, c *ghprovider.Call, m *scmv1.MarkReadyForReviewRequest) (*scmv1.MarkReadyForReviewResponse, error) {
	owner, name, err := repository(m.GetRepository())
	if err != nil {
		return nil, err
	}
	if m.GetNumber() < 1 || m.GetNumber() > maxPullNumber || revision(m.GetExpectedHeadRevision()) != nil {
		return nil, invalid()
	}
	cl, err := c.Client(ctx)
	if err != nil {
		return nil, err
	}
	repo := repoPathOf(owner, name)
	p, pr, err := openAt(ctx, cl, repo, m.GetNumber(), m.GetExpectedHeadRevision())
	if err != nil {
		return nil, err
	}
	if !p.Draft {
		return &scmv1.MarkReadyForReviewResponse{PullRequest: pr, AlreadyReady: true}, nil
	}
	if c.DryRun() {
		return &scmv1.MarkReadyForReviewResponse{PullRequest: pr}, nil
	}
	if !nodeIDRe.MatchString(p.NodeID) {
		return nil, upstream()
	}
	var done struct {
		Mark struct {
			PullRequest struct {
				IsDraft bool `json:"isDraft"`
			} `json:"pullRequest"`
		} `json:"markPullRequestReadyForReview"`
	}
	err = graphql(ctx, cl, markReadyMutation, map[string]string{"id": p.NodeID}, &done)
	switch {
	case errors.Is(err, errGraphQL):
		// The mutation was refused, or its answer was lost behind an error: the pull request as it is now settles it. Ready at
		// the same head is the outcome asked for, but this call cannot show it made it (someone else may have), so it is
		// answered as observed, already_ready, with no write and no receipt. Still a draft is a conflict.
		after, apr, rerr := openAt(ctx, cl, repo, m.GetNumber(), m.GetExpectedHeadRevision())
		if rerr != nil {
			return nil, rerr
		}
		if after.Draft {
			return nil, ghprovider.Fail(conflictReason)
		}
		return &scmv1.MarkReadyForReviewResponse{PullRequest: apr, AlreadyReady: true}, nil
	case err != nil:
		return nil, ghprovider.Failure(ctx, err)
	case done.Mark.PullRequest.IsDraft:
		return nil, upstream()
	}
	c.Wrote(sideWrite, m.GetRepository())
	receipt(ctx, c, "scm.mark_ready_for_review", m.GetRepository(), "pull/"+strconv.FormatUint(m.GetNumber(), 10))
	pr.Draft = false
	return &scmv1.MarkReadyForReviewResponse{PullRequest: pr}, nil
}

func replyToReviewComment(ctx context.Context, c *ghprovider.Call, m *scmv1.ReplyToReviewCommentRequest) (*scmv1.ReplyToReviewCommentResponse, error) {
	owner, name, err := repository(m.GetRepository())
	if err != nil {
		return nil, err
	}
	key := c.IdempotencyKey()
	if m.GetNumber() < 1 || m.GetNumber() > maxPullNumber || !commentIDRe.MatchString(m.GetCommentId()) || text(m.GetBody(), maxBody, true) != nil || key == "" {
		return nil, invalid()
	}
	cl, err := c.Client(ctx)
	if err != nil {
		return nil, err
	}
	// As for CommentOnPullRequest, a hidden marker of the host's key lets a retry find the first reply instead of adding another.
	marker := "<!-- numinance:" + shortDigest(key) + " -->"
	body := m.GetBody() + "\n\n" + marker
	if len(body) > maxBody {
		return nil, invalid()
	}
	pull := repoPathOf(owner, name) + "/pulls/" + strconv.FormatUint(m.GetNumber(), 10)
	var existing []struct {
		ID   uint64 `json:"id"`
		Body string `json:"body"`
	}
	if _, err := cl.Do(ctx, http.MethodGet, pull+"/comments"+ghprovider.Query("per_page", strconv.Itoa(pageSize)), nil, &existing); err != nil {
		return nil, ghprovider.Failure(ctx, err)
	}
	for _, e := range existing {
		if strings.Contains(e.Body, marker) {
			if e.ID < 1 {
				return nil, upstream()
			}
			return &scmv1.ReplyToReviewCommentResponse{CommentId: strconv.FormatUint(e.ID, 10)}, nil
		}
	}
	// A full page that does not hold the marker may hold it on the next: fail closed rather than reply twice.
	if len(existing) >= pageSize {
		return nil, ghprovider.Fail(limitReason)
	}
	var made struct {
		ID uint64 `json:"id"`
	}
	if _, err := cl.Do(ctx, http.MethodPost, pull+"/comments/"+m.GetCommentId()+"/replies", map[string]string{"body": body}, &made); err != nil {
		return nil, ghprovider.Failure(ctx, err)
	}
	if made.ID < 1 {
		return nil, upstream()
	}
	c.Wrote(sideWrite, m.GetRepository())
	receipt(ctx, c, "scm.reply_to_review_comment", m.GetRepository(), "pull/"+strconv.FormatUint(m.GetNumber(), 10)+"/comment/"+m.GetCommentId())
	return &scmv1.ReplyToReviewCommentResponse{CommentId: strconv.FormatUint(made.ID, 10)}, nil
}

// compare reads how many commits of base head lacks, after checking that the host's status agrees with the count.
func compare(ctx context.Context, cl ghprovider.Client, repo, base, head string) (behind int, err error) {
	var cmp struct {
		Status   string `json:"status"`
		BehindBy int    `json:"behind_by"`
	}
	if _, err := cl.Do(ctx, http.MethodGet, repo+"/compare/"+refPath(base)+"..."+head, nil, &cmp); err != nil {
		return 0, ghprovider.Failure(ctx, err)
	}
	switch cmp.Status {
	case "ahead", "behind", "identical", "diverged":
	default:
		return 0, upstream()
	}
	if cmp.BehindBy < 0 || (cmp.BehindBy == 0) != (cmp.Status == "ahead" || cmp.Status == "identical") {
		return 0, upstream()
	}
	return cmp.BehindBy, nil
}

func updateBranch(ctx context.Context, c *ghprovider.Call, m *scmv1.UpdateBranchRequest) (*scmv1.UpdateBranchResponse, error) {
	owner, name, err := repository(m.GetRepository())
	if err != nil {
		return nil, err
	}
	var method string
	switch m.GetMethod() {
	case scmv1.UpdateBranchMethod_UPDATE_BRANCH_METHOD_MERGE:
		method = "MERGE"
	case scmv1.UpdateBranchMethod_UPDATE_BRANCH_METHOD_REBASE:
		method = "REBASE"
	}
	if m.GetNumber() < 1 || m.GetNumber() > maxPullNumber || revision(m.GetExpectedHeadRevision()) != nil || method == "" || c.IdempotencyKey() == "" {
		return nil, invalid()
	}
	cl, err := c.Client(ctx)
	if err != nil {
		return nil, err
	}
	repo := repoPathOf(owner, name)
	expected := m.GetExpectedHeadRevision()
	p, pr, err := openAt(ctx, cl, repo, m.GetNumber(), expected)
	if err != nil {
		if pr == nil || method != "MERGE" {
			return nil, err
		}
		// The head moved. It is adopted only when it is exactly what this update would have made: a merge commit whose
		// parents are the verified head and the base head now, which is a merge whose answer was lost. It is answered as that
		// update, with its receipt, and never repeated. Anything else is someone else's push. A rebase rewrites the head, so its
		// outcome cannot be told from another push and is never reconciled.
		now := pr.GetHeadRevision()
		baseHead, berr := branchHead(ctx, cl, repo, p.Base.Ref)
		if berr != nil {
			return nil, ghprovider.Failure(ctx, berr)
		}
		var merge struct {
			Parents []struct {
				SHA string `json:"sha"`
			} `json:"parents"`
		}
		if _, cerr := cl.Do(ctx, http.MethodGet, repo+"/commits/"+now, nil, &merge); cerr != nil {
			return nil, ghprovider.Failure(ctx, cerr)
		}
		if len(merge.Parents) != 2 || merge.Parents[0].SHA != expected || merge.Parents[1].SHA != baseHead {
			return nil, ghprovider.Fail(conflictReason)
		}
		c.Wrote(sideWrite, m.GetRepository())
		receipt(ctx, c, "scm.update_branch", m.GetRepository(), now)
		return &scmv1.UpdateBranchResponse{HeadRevision: now}, nil
	}
	behind, err := compare(ctx, cl, repo, p.Base.Ref, expected)
	if err != nil {
		return nil, err
	}
	if behind == 0 {
		return &scmv1.UpdateBranchResponse{HeadRevision: expected, AlreadyUpToDate: true}, nil
	}
	if !nodeIDRe.MatchString(p.NodeID) {
		return nil, upstream()
	}
	var done struct {
		Update struct {
			PullRequest struct {
				HeadRefOid string `json:"headRefOid"`
			} `json:"pullRequest"`
		} `json:"updatePullRequestBranch"`
	}
	err = graphql(ctx, cl, updateMutation, map[string]string{"id": p.NodeID, "head": expected, "method": method}, &done)
	switch {
	case errors.Is(err, errGraphQL):
		// A conflicting update, or a head that moved under the call: the port's FAILED_PRECONDITION, and nothing changed.
		return nil, ghprovider.Fail(conflictReason)
	case err != nil:
		return nil, ghprovider.Failure(ctx, err)
	}
	head, err := commit(done.Update.PullRequest.HeadRefOid)
	if err != nil {
		return nil, err
	}
	if head == expected {
		return nil, upstream()
	}
	c.Wrote(sideWrite, m.GetRepository())
	receipt(ctx, c, "scm.update_branch", m.GetRepository(), head)
	return &scmv1.UpdateBranchResponse{HeadRevision: head}, nil
}
