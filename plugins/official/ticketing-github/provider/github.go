package provider

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"google.golang.org/protobuf/types/known/structpb"

	pluginv1 "github.com/numinance/numinance-spec/sdk/go/gen/numinance/plugin/v1"
	ticketingv1 "github.com/numinance/numinance-spec/sdk/go/gen/numinance/ports/ticketing/v1"

	"github.com/numinance/numinance-spec/plugins/official/internal/ghprovider"
)

// Every verb that names an issue first fetches that issue with ONE request and decides afterwards: a missing issue, one the
// credential may not see, a pull request, one that was transferred and one in another repository take the same path to the same
// NOT_FOUND, so the port is not an oracle for the existence of issues.

const (
	pageSize = 100
	// maxCommentPages bounds the comments read to find an earlier comment under the host's key.
	maxCommentPages = 10
	// maxSearchPages bounds the issues a search reads; more is a truncated answer, never an unbounded walk.
	maxSearchPages = 3
)

// ghIssue is the part of the code host's answer this provider reads. Every field is untrusted.
type ghIssue struct {
	Number        uint64  `json:"number"`
	Title         string  `json:"title"`
	Body          *string `json:"body"`
	State         string  `json:"state"`
	StateReason   *string `json:"state_reason"`
	RepositoryURL string  `json:"repository_url"`
	Labels        []struct {
		Name string `json:"name"`
	} `json:"labels"`
	Type *struct {
		Name string `json:"name"`
	} `json:"type"`
	// PullRequest is present when the "issue" is a pull request, which is never an issue of this port.
	PullRequest *struct{} `json:"pull_request"`
}

// in reports whether the answer is the issue asked for, an issue (not a pull request), in the repository asked for now. The
// code host compares owner and repository names without case.
func (i *ghIssue) in(project, key string) bool {
	return i.PullRequest == nil && strconv.FormatUint(i.Number, 10) == key &&
		strings.EqualFold(i.RepositoryURL, ghprovider.BaseURL+"/repos/"+project)
}

// state maps the open or closed state and its reason to the port's category. The code host has no "in progress".
func (i *ghIssue) state() (ticketingv1.IssueStateCategory, bool) {
	reason := ""
	if i.StateReason != nil {
		reason = *i.StateReason
	}
	switch {
	case i.State == "open":
		return ticketingv1.IssueStateCategory_ISSUE_STATE_CATEGORY_OPEN, true
	case i.State == "closed" && (reason == "not_planned" || reason == "duplicate"):
		return ticketingv1.IssueStateCategory_ISSUE_STATE_CATEGORY_CANCELED, true
	case i.State == "closed":
		return ticketingv1.IssueStateCategory_ISSUE_STATE_CATEGORY_DONE, true
	}
	return ticketingv1.IssueStateCategory_ISSUE_STATE_CATEGORY_UNSPECIFIED, false
}

func repoPath(project string) string {
	owner, name, _ := strings.Cut(project, "/")
	return "/repos/" + ghprovider.Seg(owner) + "/" + ghprovider.Seg(name)
}

// fetch reads one issue and answers NOT_FOUND for everything that is not that issue in that repository now.
func fetch(ctx context.Context, cl ghprovider.Client, project, key string) (*ghIssue, error) {
	var is ghIssue
	status, err := cl.Do(ctx, http.MethodGet, repoPath(project)+"/issues/"+key, nil, &is)
	// A transferred issue answers a permanent redirect, which is never followed: the issue is not in that repository now. Any
	// other redirect stays the upstream error the client made of it.
	var ae *ghprovider.APIError
	if errors.As(err, &ae) && (ae.Status == http.StatusMovedPermanently || ae.Status == http.StatusPermanentRedirect) {
		return nil, notFound()
	}
	if err != nil {
		return nil, failure(ctx, err)
	}
	if status != http.StatusOK || !is.in(project, key) {
		return nil, notFound()
	}
	return &is, nil
}

// failure maps an error of the client onto the call's reason. A refusal for permission is NOT_FOUND, like a missing issue and
// a deleted one (410), so no answer tells them apart.
func failure(ctx context.Context, err error) error {
	var ae *ghprovider.APIError
	if errors.As(err, &ae) && (ae.Status == http.StatusNotFound || ae.Status == http.StatusGone ||
		ae.Status == http.StatusUnauthorized || ae.Status == http.StatusForbidden && !strings.Contains(strings.ToLower(ae.Message), "rate limit")) {
		return notFound()
	}
	return ghprovider.Failure(ctx, err)
}

func notFound() error { return ghprovider.Fail(pluginv1.Reason_REASON_NOT_FOUND) }

func invalid() error { return ghprovider.Fail(pluginv1.Reason_REASON_INVALID_ARGUMENT) }

func upstream() error { return ghprovider.Fail(pluginv1.Reason_REASON_UPSTREAM_ERROR) }

// receipt submits the compact ticketing-action record: the verb, the project, the issue key and the result, never a title, a
// body or a comment text. A submission that fails leaves the call PARTIAL.
func receipt(ctx context.Context, c *ghprovider.Call, verb, project, key, result string) {
	if err := c.Emit(ctx, "action", RecordType, &structpb.Struct{Fields: map[string]*structpb.Value{
		"verb":    structpb.NewStringValue(verb),
		"project": structpb.NewStringValue(project),
		"key":     structpb.NewStringValue(key),
		"result":  structpb.NewStringValue(result),
	}}); err != nil {
		c.Warn(pluginv1.Reason_REASON_UPSTREAM_UNAVAILABLE)
	}
}

func getIssue(ctx context.Context, c *ghprovider.Call, m *ticketingv1.GetIssueRequest) (*ticketingv1.GetIssueResponse, error) {
	if !validProject(m.GetProject()) || !validIssueKey(m.GetIssueKey()) || m.GetMaxBodyBytes() < 1 || m.GetMaxBodyBytes() > maxBodyBound {
		return nil, invalid()
	}
	cl, err := c.Client(ctx)
	if err != nil {
		return nil, err
	}
	is, err := fetch(ctx, cl, m.GetProject(), m.GetIssueKey())
	if err != nil {
		return nil, err
	}
	return render(is, m.GetProject(), m.GetIssueKey(), int(m.GetMaxBodyBytes()))
}

// render turns the code host's issue into the port's answer, stripped and bounded. It never repairs a field the port cannot
// hold: an empty or oversized title or an unknown state ends the call UPSTREAM_ERROR. The operation ids are empty: the code host
// has no issue property, and a comment write is reconciled by its own marker.
func render(is *ghIssue, project, key string, maxBody int) (*ticketingv1.GetIssueResponse, error) {
	title := sanitize(is.Title, false)
	if title == "" || len(title) > 1024 {
		return nil, upstream()
	}
	state, ok := is.state()
	if !ok {
		return nil, upstream()
	}
	text := ""
	if is.Body != nil {
		text = plainText(*is.Body)
	}
	body, truncated := cutAt(text, maxBody)
	out := &ticketingv1.GetIssueResponse{IssueKey: key, Project: project, Title: title, Body: body, Truncated: truncated, State: state}
	if is.Type != nil {
		out.IssueType, _ = cutAt(sanitize(is.Type.Name, false), 128)
	}
	for _, l := range is.Labels {
		if n := sanitize(l.Name, false); n != "" && len(n) <= 128 && len(out.Labels) < 64 {
			out.Labels = append(out.Labels, n)
		}
	}
	return out, nil
}

func searchIssues(ctx context.Context, c *ghprovider.Call, m *ticketingv1.SearchIssuesRequest) (*ticketingv1.SearchIssuesResponse, error) {
	st := m.GetState()
	if !validProject(m.GetProject()) || !validSearchText(m.GetText()) || m.GetMaxResults() < 1 || m.GetMaxResults() > maxResults ||
		st != ticketingv1.IssueStateCategory_ISSUE_STATE_CATEGORY_UNSPECIFIED && !knownState(st) {
		return nil, invalid()
	}
	cl, err := c.Client(ctx)
	if err != nil {
		return nil, err
	}
	// The text is matched here, as plain text, on the listed issues of the one repository: it is never put into the code host's
	// search syntax, where a qualifier in it could reach another repository.
	needle := strings.ToLower(m.GetText())
	out := &ticketingv1.SearchIssuesResponse{}
	for page := 1; page <= maxSearchPages; page++ {
		var list []ghIssue
		q := ghprovider.Query("state", "all", "per_page", strconv.Itoa(pageSize), "page", strconv.Itoa(page))
		if _, err := cl.Do(ctx, http.MethodGet, repoPath(m.GetProject())+"/issues"+q, nil, &list); err != nil {
			return nil, failure(ctx, err)
		}
		for i := range list {
			is := &list[i]
			if !is.in(m.GetProject(), strconv.FormatUint(is.Number, 10)) {
				continue
			}
			cat, ok := is.state()
			if !ok || st != ticketingv1.IssueStateCategory_ISSUE_STATE_CATEGORY_UNSPECIFIED && cat != st {
				continue
			}
			title := sanitize(is.Title, false)
			body := ""
			if is.Body != nil {
				body = plainText(*is.Body)
			}
			if title == "" || len(title) > 1024 || !strings.Contains(strings.ToLower(title+"\n"+body), needle) {
				continue
			}
			if len(out.Issues) == int(m.GetMaxResults()) {
				out.Truncated = true
				return out, nil
			}
			out.Issues = append(out.Issues, &ticketingv1.IssueSummary{IssueKey: strconv.FormatUint(is.Number, 10), Title: title, State: cat})
		}
		if len(list) < pageSize {
			return out, nil
		}
	}
	out.Truncated = true
	return out, nil
}

// keyDigest names the operation of a host idempotency key on the code host: the first 16 bytes of its SHA-256, in hex. The host
// key itself is never written.
func keyDigest(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:16])
}

func commentOnIssue(ctx context.Context, c *ghprovider.Call, m *ticketingv1.CommentOnIssueRequest) (*ticketingv1.CommentOnIssueResponse, error) {
	key := c.IdempotencyKey()
	if !validProject(m.GetProject()) || !validIssueKey(m.GetIssueKey()) || !validCommentBody(m.GetBody()) || key == "" || c.DryRun() {
		return nil, invalid()
	}
	cl, err := c.Client(ctx)
	if err != nil {
		return nil, err
	}
	if _, err := fetch(ctx, cl, m.GetProject(), m.GetIssueKey()); err != nil {
		return nil, err
	}
	want := commentBody(m.GetBody(), keyDigest(key))
	path := repoPath(m.GetProject()) + "/issues/" + m.GetIssueKey() + "/comments"
	type comment struct {
		ID   uint64 `json:"id"`
		Body string `json:"body"`
	}
	for page := 1; ; page++ {
		var list []comment
		if _, err := cl.Do(ctx, http.MethodGet, path+ghprovider.Query("per_page", strconv.Itoa(pageSize), "page", strconv.Itoa(page)), nil, &list); err != nil {
			return nil, failure(ctx, err)
		}
		for _, e := range list {
			// Only a comment that says exactly what was asked, under this key's marker, is the earlier one: a planted marker on
			// other text is not, and then nothing is posted rather than a false "existing".
			if strings.Contains(e.Body, marker(keyDigest(key))) {
				if e.Body != want || e.ID == 0 {
					return nil, upstream()
				}
				id := strconv.FormatUint(e.ID, 10)
				receipt(ctx, c, "CommentOnIssue", m.GetProject(), m.GetIssueKey(), id)
				return &ticketingv1.CommentOnIssueResponse{CommentId: id, Existing: true}, nil
			}
		}
		if len(list) < pageSize {
			break
		}
		// More comments than the provider reads may hold the earlier one: fail closed rather than comment twice.
		if page == maxCommentPages {
			return nil, ghprovider.Fail(pluginv1.Reason_REASON_LIMIT_EXCEEDED)
		}
	}
	var made comment
	if _, err := cl.Do(ctx, http.MethodPost, path, map[string]string{"body": want}, &made); err != nil {
		return nil, failure(ctx, err)
	}
	if made.ID == 0 {
		return nil, upstream()
	}
	id := strconv.FormatUint(made.ID, 10)
	c.Wrote(pluginv1.SideEffect_SIDE_EFFECT_WRITE, m.GetProject())
	receipt(ctx, c, "CommentOnIssue", m.GetProject(), m.GetIssueKey(), id)
	return &ticketingv1.CommentOnIssueResponse{CommentId: id}, nil
}

// transitionIssue is not served by this build: intake and status mirroring need only reads and comments. The request is
// validated first, so a malformed one is still INVALID_ARGUMENT.
func transitionIssue(_ context.Context, _ *ghprovider.Call, m *ticketingv1.TransitionIssueRequest) (*ticketingv1.TransitionIssueResponse, error) {
	if !validProject(m.GetProject()) || !validIssueKey(m.GetIssueKey()) || !knownState(m.GetTarget()) {
		return nil, invalid()
	}
	return nil, ghprovider.Fail(pluginv1.Reason_REASON_PERMISSION_DENIED)
}

// linkIssue is not served by this build, as transitionIssue.
func linkIssue(_ context.Context, _ *ghprovider.Call, m *ticketingv1.LinkIssueRequest) (*ticketingv1.LinkIssueResponse, error) {
	if !validProject(m.GetProject()) || !validIssueKey(m.GetIssueKey()) || !validProject(m.GetBlockedProject()) ||
		!validIssueKey(m.GetBlockedIssueKey()) || m.GetLinkType() != ticketingv1.IssueLinkType_ISSUE_LINK_TYPE_BLOCKS {
		return nil, invalid()
	}
	return nil, ghprovider.Fail(pluginv1.Reason_REASON_PERMISSION_DENIED)
}
