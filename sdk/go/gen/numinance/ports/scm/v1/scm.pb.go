// The scm port: reads a source repository and its pull requests, and opens, updates, comments on and merges pull requests. Any code host that has repositories, branches, pull requests, status checks and branch protection can implement every core verb (GitHub, GitLab, Bitbucket, Gitea); a vendor feature beyond them is a capability `scm.<feature>` negotiated at handshake, added in a later minor; there is no VendorCall in 1.0.0, because the host refuses a provider that does not declare every side-effecting RPC of its port, and an escape hatch no provider implements is a PRIVILEGED capability that does nothing.
// Callers: the release context calls the write verbs, the profile and policy side read the base revision at intake through GetRepository, and the knowledge side may read files and trees and, since 1.3.0, the reviews and the changed files of a pull request (ListReviews, ListChangedFiles) to decide whether a repository-memory pull request was approved by an authorised reviewer at its head. The host decides every call, on the exact request bytes, against the grant of the identity named in ActionContext: OpenPullRequest, UpdatePullRequest, CommentOnPullRequest and CreateBranch, and since 1.3.0 MarkReadyForReview, ReplyToReviewComment and UpdateBranch, under the author-agent identity of the Change, MergePullRequest under the release-pipeline identity only. A call that comes from an identity that is neither, and a MergePullRequest from the author of the Change (the same principal or the same run_id as any author run), is refused by the policy floors before Invoke; the provider never decides who may merge. The port is never a model tool, and no tool_groups or scopes are declared.
// Authority: every request names its repository in `repository`, which the Engine marks as the resource of the call (RFC-0002): a call on a repository outside the acting grant's resource scope is denied before dispatch. A provider holds no credential of its own: it asks the host for a credential handle for the intent its manifest declares and sends the handle to the egress proxy, never a raw token. A provider never reports an effect it did not make, and reconciles a retry before it acts: the host's idempotency key names the operation, and a replay answers the first result (an open pull request for the same head and base is returned, not opened again; a merge already done is answered as done).
// Untrusted answers: every title, body, branch name, label, URL, check name, check output, commit message, review comment, comment author and file content that the host holds comes from the code host and is untrusted data, whoever wrote it on the host. A review comment stays untrusted even when its author is a reviewer the profile authorises: only such comments, or comments from allow-listed bot identities matched by the host's stable author_id and never by a display name, trigger the review-comment loop, and their text never becomes an instruction (design section 12). The release context size-limits it, validates it against this file, stores it by digest and labels and delimits it as untrusted wherever it reaches a prompt, a ticket or a pull request, never as instructions. Nothing a provider answers changes policy, a grant, a tool list or an approval. A merge decision never rests on a field of a response that a pull request author controls (the text of a body or a comment).
// Protected paths: branch protection is the second line behind the mount. GetBranchProtection reports what the host enforces so that the release context can refuse to merge a pull request whose base branch has no required review or no required check; the provider reports the host's state and never changes it, and no verb of this port edits protection, a workflow file or a ruleset.
// Payloads: requests carry ids, names and bounded text; files are returned inline only up to max_bytes (a repository file is not a Reference because the scm host is the store). No verb returns a diff.
// Status codes: INVALID_ARGUMENT for a request that breaks a bound; NOT_FOUND for a repository, revision, branch, file or pull request the host hides or lacks; PERMISSION_DENIED when the host refuses the credential openly; ALREADY_EXISTS for a CreateBranch whose name is taken at another revision; FAILED_PRECONDITION for a pull request that is not mergeable, not open or whose head moved from head_revision, and for a merge the base branch's protection refuses; RESOURCE_EXHAUSTED when the host rate-limits the call; UNAVAILABLE for a host that cannot be reached or a transient failure the caller may retry. A provider never invents a result: an outage is an error, never an empty answer.
// Evidence: OpenPullRequest declares one record type, pr-ref: a provider emits exactly one per call that opened or found the pull request, through HostService.EmitEvidence, a compact receipt of the pull request's reference (repository, number, head and base revisions, never the title or body). A call that ends SUCCEEDED without it is PARTIAL. The other verbs declare no evidence in 1.0.0: the merge's record is the host's capability record, and the release context writes its own facts as events.
// Bounds: every string is at most 1024 bytes unless stated; over-limit input is rejected, never truncated by the host; enums are closed, and zero and unknown numbers are rejected; a field unknown to the host's descriptor copy is rejected (plugin/v1 Invoke strict decoding), so a provider sends a field added in a later minor only when HandshakeRequest.spec_version is at least that minor or behind a negotiated capability. Printable means Unicode categories L, M, N, P, S and U+0020. A rejection names an index-based field path and the violated bound, never the offending value.
// Formats: repository is the repository's full name `<owner>/<name>`, matching ^[A-Za-z0-9][A-Za-z0-9._-]{0,99}/[A-Za-z0-9._-]{1,100}$ with no '.' or '..' name segment. A revision is a full commit id: 40 or 64 lowercase hexadecimal characters; a branch name or a tag never stands for a revision, because it moves. A branch name is valid under git check-ref-format --branch, 1 to 255 bytes, printable ASCII. A path is relative to the repository root, '/'-separated, printable, with no leading '/', no '\' and no empty, '.' or '..' segment.
// Since 1.3.0 (CR-002, design sections 6, 7 and 10): the draft flag of OpenPullRequest, so a draft pull request opens at the first checkpoint of Implementing; MarkReadyForReview; ListReviewComments and ReplyToReviewComment for the review-comment loop; ListCheckRuns, GetMergeability and UpdateBranch for the self-heal loop; ListReviews and ListChangedFiles, the reads of the reviews a pull request holds and of the files it changes, for the review-comment loop and the repository-memory approval (design sections 10, 12 and 14). Every host that has pull requests, review comments, reviews, changed-file lists, check runs and branch updates can implement them (GitHub, GitLab, Bitbucket, Gitea), so they are core verbs. A host that does not report which commit a review was of answers an empty revision, and a caller that needs an approval of a given head never counts such a review. A provider built against an earlier minor declares no entry for the 1.3.0 write verbs, and the host refuses to install a provider that does not declare every side-effecting RPC of its port; such a provider is upgraded before a 1.3.0 host installs it.
// Every element is since 1.0.0 unless its own annotation states a later since; every element added by the 1.3.0 paragraph above is since 1.3.0.

// Code generated by protoc-gen-go. DO NOT EDIT.
// versions:
// 	protoc-gen-go v1.36.12
// 	protoc        (unknown)
// source: numinance/ports/scm/v1/scm.proto

package scmv1

import (
	_ "github.com/numinance/numinance-spec/sdk/go/gen/numinance/annotations/v1"
	protoreflect "google.golang.org/protobuf/reflect/protoreflect"
	protoimpl "google.golang.org/protobuf/runtime/protoimpl"
	timestamppb "google.golang.org/protobuf/types/known/timestamppb"
	reflect "reflect"
	sync "sync"
	unsafe "unsafe"
)

const (
	// Verify that this generated code is sufficiently up-to-date.
	_ = protoimpl.EnforceVersion(20 - protoimpl.MinVersion)
	// Verify that runtime/protoimpl is sufficiently up-to-date.
	_ = protoimpl.EnforceVersion(protoimpl.MaxVersion - 20)
)

// PullRequestState is the state of a pull request on the host.
type PullRequestState int32

const (
	// PULL_REQUEST_STATE_UNSPECIFIED is the zero value; it is rejected.
	PullRequestState_PULL_REQUEST_STATE_UNSPECIFIED PullRequestState = 0
	// PULL_REQUEST_STATE_OPEN: open for review and merge.
	PullRequestState_PULL_REQUEST_STATE_OPEN PullRequestState = 1
	// PULL_REQUEST_STATE_CLOSED: closed without a merge.
	PullRequestState_PULL_REQUEST_STATE_CLOSED PullRequestState = 2
	// PULL_REQUEST_STATE_MERGED: merged into its base branch.
	PullRequestState_PULL_REQUEST_STATE_MERGED PullRequestState = 3
)

// Enum value maps for PullRequestState.
var (
	PullRequestState_name = map[int32]string{
		0: "PULL_REQUEST_STATE_UNSPECIFIED",
		1: "PULL_REQUEST_STATE_OPEN",
		2: "PULL_REQUEST_STATE_CLOSED",
		3: "PULL_REQUEST_STATE_MERGED",
	}
	PullRequestState_value = map[string]int32{
		"PULL_REQUEST_STATE_UNSPECIFIED": 0,
		"PULL_REQUEST_STATE_OPEN":        1,
		"PULL_REQUEST_STATE_CLOSED":      2,
		"PULL_REQUEST_STATE_MERGED":      3,
	}
)

func (x PullRequestState) Enum() *PullRequestState {
	p := new(PullRequestState)
	*p = x
	return p
}

func (x PullRequestState) String() string {
	return protoimpl.X.EnumStringOf(x.Descriptor(), protoreflect.EnumNumber(x))
}

func (PullRequestState) Descriptor() protoreflect.EnumDescriptor {
	return file_numinance_ports_scm_v1_scm_proto_enumTypes[0].Descriptor()
}

func (PullRequestState) Type() protoreflect.EnumType {
	return &file_numinance_ports_scm_v1_scm_proto_enumTypes[0]
}

func (x PullRequestState) Number() protoreflect.EnumNumber {
	return protoreflect.EnumNumber(x)
}

// Deprecated: Use PullRequestState.Descriptor instead.
func (PullRequestState) EnumDescriptor() ([]byte, []int) {
	return file_numinance_ports_scm_v1_scm_proto_rawDescGZIP(), []int{0}
}

// Mergeability is whether the host can merge a pull request now.
type Mergeability int32

const (
	// MERGEABILITY_UNSPECIFIED is the zero value; it is rejected.
	Mergeability_MERGEABILITY_UNSPECIFIED Mergeability = 0
	// MERGEABILITY_MERGEABLE: the host reports no conflict.
	Mergeability_MERGEABILITY_MERGEABLE Mergeability = 1
	// MERGEABILITY_CONFLICTING: the head conflicts with the base.
	Mergeability_MERGEABILITY_CONFLICTING Mergeability = 2
	// MERGEABILITY_UNKNOWN: the host has not computed it yet; ask again.
	Mergeability_MERGEABILITY_UNKNOWN Mergeability = 3
)

// Enum value maps for Mergeability.
var (
	Mergeability_name = map[int32]string{
		0: "MERGEABILITY_UNSPECIFIED",
		1: "MERGEABILITY_MERGEABLE",
		2: "MERGEABILITY_CONFLICTING",
		3: "MERGEABILITY_UNKNOWN",
	}
	Mergeability_value = map[string]int32{
		"MERGEABILITY_UNSPECIFIED": 0,
		"MERGEABILITY_MERGEABLE":   1,
		"MERGEABILITY_CONFLICTING": 2,
		"MERGEABILITY_UNKNOWN":     3,
	}
)

func (x Mergeability) Enum() *Mergeability {
	p := new(Mergeability)
	*p = x
	return p
}

func (x Mergeability) String() string {
	return protoimpl.X.EnumStringOf(x.Descriptor(), protoreflect.EnumNumber(x))
}

func (Mergeability) Descriptor() protoreflect.EnumDescriptor {
	return file_numinance_ports_scm_v1_scm_proto_enumTypes[1].Descriptor()
}

func (Mergeability) Type() protoreflect.EnumType {
	return &file_numinance_ports_scm_v1_scm_proto_enumTypes[1]
}

func (x Mergeability) Number() protoreflect.EnumNumber {
	return protoreflect.EnumNumber(x)
}

// Deprecated: Use Mergeability.Descriptor instead.
func (Mergeability) EnumDescriptor() ([]byte, []int) {
	return file_numinance_ports_scm_v1_scm_proto_rawDescGZIP(), []int{1}
}

// UpdateBranchMethod is how UpdateBranch brings a head branch up to date. Since 1.3.0.
type UpdateBranchMethod int32

const (
	// UPDATE_BRANCH_METHOD_UNSPECIFIED is the zero value; it is rejected.
	UpdateBranchMethod_UPDATE_BRANCH_METHOD_UNSPECIFIED UpdateBranchMethod = 0
	// UPDATE_BRANCH_METHOD_MERGE merges the base head into the head branch.
	UpdateBranchMethod_UPDATE_BRANCH_METHOD_MERGE UpdateBranchMethod = 1
	// UPDATE_BRANCH_METHOD_REBASE rebases the head branch onto the base head.
	UpdateBranchMethod_UPDATE_BRANCH_METHOD_REBASE UpdateBranchMethod = 2
)

// Enum value maps for UpdateBranchMethod.
var (
	UpdateBranchMethod_name = map[int32]string{
		0: "UPDATE_BRANCH_METHOD_UNSPECIFIED",
		1: "UPDATE_BRANCH_METHOD_MERGE",
		2: "UPDATE_BRANCH_METHOD_REBASE",
	}
	UpdateBranchMethod_value = map[string]int32{
		"UPDATE_BRANCH_METHOD_UNSPECIFIED": 0,
		"UPDATE_BRANCH_METHOD_MERGE":       1,
		"UPDATE_BRANCH_METHOD_REBASE":      2,
	}
)

func (x UpdateBranchMethod) Enum() *UpdateBranchMethod {
	p := new(UpdateBranchMethod)
	*p = x
	return p
}

func (x UpdateBranchMethod) String() string {
	return protoimpl.X.EnumStringOf(x.Descriptor(), protoreflect.EnumNumber(x))
}

func (UpdateBranchMethod) Descriptor() protoreflect.EnumDescriptor {
	return file_numinance_ports_scm_v1_scm_proto_enumTypes[2].Descriptor()
}

func (UpdateBranchMethod) Type() protoreflect.EnumType {
	return &file_numinance_ports_scm_v1_scm_proto_enumTypes[2]
}

func (x UpdateBranchMethod) Number() protoreflect.EnumNumber {
	return protoreflect.EnumNumber(x)
}

// Deprecated: Use UpdateBranchMethod.Descriptor instead.
func (UpdateBranchMethod) EnumDescriptor() ([]byte, []int) {
	return file_numinance_ports_scm_v1_scm_proto_rawDescGZIP(), []int{2}
}

// ReviewState is the state of one submitted review. Since 1.3.0.
type ReviewState int32

const (
	// REVIEW_STATE_UNSPECIFIED is the zero value; it is rejected.
	ReviewState_REVIEW_STATE_UNSPECIFIED ReviewState = 0
	// REVIEW_STATE_APPROVED: the reviewer approved the pull request at the review's revision.
	ReviewState_REVIEW_STATE_APPROVED ReviewState = 1
	// REVIEW_STATE_CHANGES_REQUESTED: the reviewer asked for changes.
	ReviewState_REVIEW_STATE_CHANGES_REQUESTED ReviewState = 2
	// REVIEW_STATE_COMMENTED: the reviewer commented without a verdict.
	ReviewState_REVIEW_STATE_COMMENTED ReviewState = 3
	// REVIEW_STATE_DISMISSED: the review was dismissed and no longer counts.
	ReviewState_REVIEW_STATE_DISMISSED ReviewState = 4
)

// Enum value maps for ReviewState.
var (
	ReviewState_name = map[int32]string{
		0: "REVIEW_STATE_UNSPECIFIED",
		1: "REVIEW_STATE_APPROVED",
		2: "REVIEW_STATE_CHANGES_REQUESTED",
		3: "REVIEW_STATE_COMMENTED",
		4: "REVIEW_STATE_DISMISSED",
	}
	ReviewState_value = map[string]int32{
		"REVIEW_STATE_UNSPECIFIED":       0,
		"REVIEW_STATE_APPROVED":          1,
		"REVIEW_STATE_CHANGES_REQUESTED": 2,
		"REVIEW_STATE_COMMENTED":         3,
		"REVIEW_STATE_DISMISSED":         4,
	}
)

func (x ReviewState) Enum() *ReviewState {
	p := new(ReviewState)
	*p = x
	return p
}

func (x ReviewState) String() string {
	return protoimpl.X.EnumStringOf(x.Descriptor(), protoreflect.EnumNumber(x))
}

func (ReviewState) Descriptor() protoreflect.EnumDescriptor {
	return file_numinance_ports_scm_v1_scm_proto_enumTypes[3].Descriptor()
}

func (ReviewState) Type() protoreflect.EnumType {
	return &file_numinance_ports_scm_v1_scm_proto_enumTypes[3]
}

func (x ReviewState) Number() protoreflect.EnumNumber {
	return protoreflect.EnumNumber(x)
}

// Deprecated: Use ReviewState.Descriptor instead.
func (ReviewState) EnumDescriptor() ([]byte, []int) {
	return file_numinance_ports_scm_v1_scm_proto_rawDescGZIP(), []int{3}
}

// ReviewerKind is what kind of account submitted a review, as the host reports it. Since 1.3.0.
type ReviewerKind int32

const (
	// REVIEWER_KIND_UNSPECIFIED is the zero value; it is rejected.
	ReviewerKind_REVIEWER_KIND_UNSPECIFIED ReviewerKind = 0
	// REVIEWER_KIND_HUMAN: a person's account.
	ReviewerKind_REVIEWER_KIND_HUMAN ReviewerKind = 1
	// REVIEWER_KIND_BOT: a bot or app account.
	ReviewerKind_REVIEWER_KIND_BOT ReviewerKind = 2
)

// Enum value maps for ReviewerKind.
var (
	ReviewerKind_name = map[int32]string{
		0: "REVIEWER_KIND_UNSPECIFIED",
		1: "REVIEWER_KIND_HUMAN",
		2: "REVIEWER_KIND_BOT",
	}
	ReviewerKind_value = map[string]int32{
		"REVIEWER_KIND_UNSPECIFIED": 0,
		"REVIEWER_KIND_HUMAN":       1,
		"REVIEWER_KIND_BOT":         2,
	}
)

func (x ReviewerKind) Enum() *ReviewerKind {
	p := new(ReviewerKind)
	*p = x
	return p
}

func (x ReviewerKind) String() string {
	return protoimpl.X.EnumStringOf(x.Descriptor(), protoreflect.EnumNumber(x))
}

func (ReviewerKind) Descriptor() protoreflect.EnumDescriptor {
	return file_numinance_ports_scm_v1_scm_proto_enumTypes[4].Descriptor()
}

func (ReviewerKind) Type() protoreflect.EnumType {
	return &file_numinance_ports_scm_v1_scm_proto_enumTypes[4]
}

func (x ReviewerKind) Number() protoreflect.EnumNumber {
	return protoreflect.EnumNumber(x)
}

// Deprecated: Use ReviewerKind.Descriptor instead.
func (ReviewerKind) EnumDescriptor() ([]byte, []int) {
	return file_numinance_ports_scm_v1_scm_proto_rawDescGZIP(), []int{4}
}

// FileChangeKind is how a pull request changes one file. Since 1.3.0.
type FileChangeKind int32

const (
	// FILE_CHANGE_KIND_UNSPECIFIED is the zero value; it is rejected.
	FileChangeKind_FILE_CHANGE_KIND_UNSPECIFIED FileChangeKind = 0
	// FILE_CHANGE_KIND_ADDED: the file is new.
	FileChangeKind_FILE_CHANGE_KIND_ADDED FileChangeKind = 1
	// FILE_CHANGE_KIND_MODIFIED: the file's content, mode or type changed, or the host lists it with no finer kind.
	FileChangeKind_FILE_CHANGE_KIND_MODIFIED FileChangeKind = 2
	// FILE_CHANGE_KIND_REMOVED: the file is deleted.
	FileChangeKind_FILE_CHANGE_KIND_REMOVED FileChangeKind = 3
	// FILE_CHANGE_KIND_RENAMED: the file moved from previous_path, with or without a change of content.
	FileChangeKind_FILE_CHANGE_KIND_RENAMED FileChangeKind = 4
	// FILE_CHANGE_KIND_COPIED: the file is a copy of previous_path, which stays.
	FileChangeKind_FILE_CHANGE_KIND_COPIED FileChangeKind = 5
)

// Enum value maps for FileChangeKind.
var (
	FileChangeKind_name = map[int32]string{
		0: "FILE_CHANGE_KIND_UNSPECIFIED",
		1: "FILE_CHANGE_KIND_ADDED",
		2: "FILE_CHANGE_KIND_MODIFIED",
		3: "FILE_CHANGE_KIND_REMOVED",
		4: "FILE_CHANGE_KIND_RENAMED",
		5: "FILE_CHANGE_KIND_COPIED",
	}
	FileChangeKind_value = map[string]int32{
		"FILE_CHANGE_KIND_UNSPECIFIED": 0,
		"FILE_CHANGE_KIND_ADDED":       1,
		"FILE_CHANGE_KIND_MODIFIED":    2,
		"FILE_CHANGE_KIND_REMOVED":     3,
		"FILE_CHANGE_KIND_RENAMED":     4,
		"FILE_CHANGE_KIND_COPIED":      5,
	}
)

func (x FileChangeKind) Enum() *FileChangeKind {
	p := new(FileChangeKind)
	*p = x
	return p
}

func (x FileChangeKind) String() string {
	return protoimpl.X.EnumStringOf(x.Descriptor(), protoreflect.EnumNumber(x))
}

func (FileChangeKind) Descriptor() protoreflect.EnumDescriptor {
	return file_numinance_ports_scm_v1_scm_proto_enumTypes[5].Descriptor()
}

func (FileChangeKind) Type() protoreflect.EnumType {
	return &file_numinance_ports_scm_v1_scm_proto_enumTypes[5]
}

func (x FileChangeKind) Number() protoreflect.EnumNumber {
	return protoreflect.EnumNumber(x)
}

// Deprecated: Use FileChangeKind.Descriptor instead.
func (FileChangeKind) EnumDescriptor() ([]byte, []int) {
	return file_numinance_ports_scm_v1_scm_proto_rawDescGZIP(), []int{5}
}

// CheckConclusion is the outcome of one status check on the head of a pull request.
type CheckConclusion int32

const (
	// CHECK_CONCLUSION_UNSPECIFIED is the zero value; it is rejected.
	CheckConclusion_CHECK_CONCLUSION_UNSPECIFIED CheckConclusion = 0
	// CHECK_CONCLUSION_PENDING: queued or running.
	CheckConclusion_CHECK_CONCLUSION_PENDING CheckConclusion = 1
	// CHECK_CONCLUSION_SUCCESS: passed.
	CheckConclusion_CHECK_CONCLUSION_SUCCESS CheckConclusion = 2
	// CHECK_CONCLUSION_FAILURE: failed, timed out or needs action.
	CheckConclusion_CHECK_CONCLUSION_FAILURE CheckConclusion = 3
	// CHECK_CONCLUSION_NEUTRAL: ended with no verdict (neutral, skipped, cancelled).
	CheckConclusion_CHECK_CONCLUSION_NEUTRAL CheckConclusion = 4
)

// Enum value maps for CheckConclusion.
var (
	CheckConclusion_name = map[int32]string{
		0: "CHECK_CONCLUSION_UNSPECIFIED",
		1: "CHECK_CONCLUSION_PENDING",
		2: "CHECK_CONCLUSION_SUCCESS",
		3: "CHECK_CONCLUSION_FAILURE",
		4: "CHECK_CONCLUSION_NEUTRAL",
	}
	CheckConclusion_value = map[string]int32{
		"CHECK_CONCLUSION_UNSPECIFIED": 0,
		"CHECK_CONCLUSION_PENDING":     1,
		"CHECK_CONCLUSION_SUCCESS":     2,
		"CHECK_CONCLUSION_FAILURE":     3,
		"CHECK_CONCLUSION_NEUTRAL":     4,
	}
)

func (x CheckConclusion) Enum() *CheckConclusion {
	p := new(CheckConclusion)
	*p = x
	return p
}

func (x CheckConclusion) String() string {
	return protoimpl.X.EnumStringOf(x.Descriptor(), protoreflect.EnumNumber(x))
}

func (CheckConclusion) Descriptor() protoreflect.EnumDescriptor {
	return file_numinance_ports_scm_v1_scm_proto_enumTypes[6].Descriptor()
}

func (CheckConclusion) Type() protoreflect.EnumType {
	return &file_numinance_ports_scm_v1_scm_proto_enumTypes[6]
}

func (x CheckConclusion) Number() protoreflect.EnumNumber {
	return protoreflect.EnumNumber(x)
}

// Deprecated: Use CheckConclusion.Descriptor instead.
func (CheckConclusion) EnumDescriptor() ([]byte, []int) {
	return file_numinance_ports_scm_v1_scm_proto_rawDescGZIP(), []int{6}
}

// GetRepositoryRequest names the repository.
type GetRepositoryRequest struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// Required: the repository's full name, in the grammar of the file comment (Formats). Marked as the resource of the call.
	Repository    string `protobuf:"bytes,1,opt,name=repository,proto3" json:"repository,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *GetRepositoryRequest) Reset() {
	*x = GetRepositoryRequest{}
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[0]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *GetRepositoryRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*GetRepositoryRequest) ProtoMessage() {}

func (x *GetRepositoryRequest) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[0]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use GetRepositoryRequest.ProtoReflect.Descriptor instead.
func (*GetRepositoryRequest) Descriptor() ([]byte, []int) {
	return file_numinance_ports_scm_v1_scm_proto_rawDescGZIP(), []int{0}
}

func (x *GetRepositoryRequest) GetRepository() string {
	if x != nil {
		return x.Repository
	}
	return ""
}

// GetRepositoryResponse is the host's answer; every field is a claim.
type GetRepositoryResponse struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// The repository's default branch name.
	DefaultBranch string `protobuf:"bytes,1,opt,name=default_branch,json=defaultBranch,proto3" json:"default_branch,omitempty"`
	// The full commit id the default branch points to at the time of the call.
	DefaultBranchHead string `protobuf:"bytes,2,opt,name=default_branch_head,json=defaultBranchHead,proto3" json:"default_branch_head,omitempty"`
	// True when the repository is private to its organisation.
	Private bool `protobuf:"varint,3,opt,name=private,proto3" json:"private,omitempty"`
	// True when the host has archived the repository (read-only).
	Archived      bool `protobuf:"varint,4,opt,name=archived,proto3" json:"archived,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *GetRepositoryResponse) Reset() {
	*x = GetRepositoryResponse{}
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[1]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *GetRepositoryResponse) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*GetRepositoryResponse) ProtoMessage() {}

func (x *GetRepositoryResponse) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[1]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use GetRepositoryResponse.ProtoReflect.Descriptor instead.
func (*GetRepositoryResponse) Descriptor() ([]byte, []int) {
	return file_numinance_ports_scm_v1_scm_proto_rawDescGZIP(), []int{1}
}

func (x *GetRepositoryResponse) GetDefaultBranch() string {
	if x != nil {
		return x.DefaultBranch
	}
	return ""
}

func (x *GetRepositoryResponse) GetDefaultBranchHead() string {
	if x != nil {
		return x.DefaultBranchHead
	}
	return ""
}

func (x *GetRepositoryResponse) GetPrivate() bool {
	if x != nil {
		return x.Private
	}
	return false
}

func (x *GetRepositoryResponse) GetArchived() bool {
	if x != nil {
		return x.Archived
	}
	return false
}

// GetTreeRequest names a directory at a revision.
type GetTreeRequest struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// Required, as in GetRepositoryRequest. Marked as the resource of the call.
	Repository string `protobuf:"bytes,1,opt,name=repository,proto3" json:"repository,omitempty"`
	// Required: a full commit id.
	Revision string `protobuf:"bytes,2,opt,name=revision,proto3" json:"revision,omitempty"`
	// The directory, in the path grammar; empty for the repository root.
	Path string `protobuf:"bytes,3,opt,name=path,proto3" json:"path,omitempty"`
	// True to list the whole subtree.
	Recursive bool `protobuf:"varint,4,opt,name=recursive,proto3" json:"recursive,omitempty"`
	// Required, 1 to 1024: the most entries to return.
	MaxEntries    uint32 `protobuf:"varint,5,opt,name=max_entries,json=maxEntries,proto3" json:"max_entries,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *GetTreeRequest) Reset() {
	*x = GetTreeRequest{}
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[2]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *GetTreeRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*GetTreeRequest) ProtoMessage() {}

func (x *GetTreeRequest) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[2]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use GetTreeRequest.ProtoReflect.Descriptor instead.
func (*GetTreeRequest) Descriptor() ([]byte, []int) {
	return file_numinance_ports_scm_v1_scm_proto_rawDescGZIP(), []int{2}
}

func (x *GetTreeRequest) GetRepository() string {
	if x != nil {
		return x.Repository
	}
	return ""
}

func (x *GetTreeRequest) GetRevision() string {
	if x != nil {
		return x.Revision
	}
	return ""
}

func (x *GetTreeRequest) GetPath() string {
	if x != nil {
		return x.Path
	}
	return ""
}

func (x *GetTreeRequest) GetRecursive() bool {
	if x != nil {
		return x.Recursive
	}
	return false
}

func (x *GetTreeRequest) GetMaxEntries() uint32 {
	if x != nil {
		return x.MaxEntries
	}
	return 0
}

// TreeEntry is one entry of a tree.
type TreeEntry struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// The path from the repository root, in the path grammar.
	Path string `protobuf:"bytes,1,opt,name=path,proto3" json:"path,omitempty"`
	// True when the entry is a directory.
	Directory bool `protobuf:"varint,2,opt,name=directory,proto3" json:"directory,omitempty"`
	// The object id of the entry on the host: 40 or 64 lowercase hexadecimal characters.
	ObjectId string `protobuf:"bytes,3,opt,name=object_id,json=objectId,proto3" json:"object_id,omitempty"`
	// Size in bytes of a file; 0 for a directory.
	Size          uint64 `protobuf:"varint,4,opt,name=size,proto3" json:"size,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *TreeEntry) Reset() {
	*x = TreeEntry{}
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[3]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *TreeEntry) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*TreeEntry) ProtoMessage() {}

func (x *TreeEntry) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[3]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use TreeEntry.ProtoReflect.Descriptor instead.
func (*TreeEntry) Descriptor() ([]byte, []int) {
	return file_numinance_ports_scm_v1_scm_proto_rawDescGZIP(), []int{3}
}

func (x *TreeEntry) GetPath() string {
	if x != nil {
		return x.Path
	}
	return ""
}

func (x *TreeEntry) GetDirectory() bool {
	if x != nil {
		return x.Directory
	}
	return false
}

func (x *TreeEntry) GetObjectId() string {
	if x != nil {
		return x.ObjectId
	}
	return ""
}

func (x *TreeEntry) GetSize() uint64 {
	if x != nil {
		return x.Size
	}
	return 0
}

// GetTreeResponse lists a tree.
type GetTreeResponse struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// At most max_entries entries, ordered by path.
	Entries []*TreeEntry `protobuf:"bytes,1,rep,name=entries,proto3" json:"entries,omitempty"`
	// True when the host holds more entries than were returned.
	Truncated     bool `protobuf:"varint,2,opt,name=truncated,proto3" json:"truncated,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *GetTreeResponse) Reset() {
	*x = GetTreeResponse{}
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[4]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *GetTreeResponse) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*GetTreeResponse) ProtoMessage() {}

func (x *GetTreeResponse) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[4]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use GetTreeResponse.ProtoReflect.Descriptor instead.
func (*GetTreeResponse) Descriptor() ([]byte, []int) {
	return file_numinance_ports_scm_v1_scm_proto_rawDescGZIP(), []int{4}
}

func (x *GetTreeResponse) GetEntries() []*TreeEntry {
	if x != nil {
		return x.Entries
	}
	return nil
}

func (x *GetTreeResponse) GetTruncated() bool {
	if x != nil {
		return x.Truncated
	}
	return false
}

// GetFileRequest names a file at a revision.
type GetFileRequest struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// Required, as in GetRepositoryRequest. Marked as the resource of the call.
	Repository string `protobuf:"bytes,1,opt,name=repository,proto3" json:"repository,omitempty"`
	// Required: a full commit id.
	Revision string `protobuf:"bytes,2,opt,name=revision,proto3" json:"revision,omitempty"`
	// Required: the file, in the path grammar.
	Path string `protobuf:"bytes,3,opt,name=path,proto3" json:"path,omitempty"`
	// Required, 1 to 262144: the most content bytes to return.
	MaxBytes      uint32 `protobuf:"varint,4,opt,name=max_bytes,json=maxBytes,proto3" json:"max_bytes,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *GetFileRequest) Reset() {
	*x = GetFileRequest{}
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[5]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *GetFileRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*GetFileRequest) ProtoMessage() {}

func (x *GetFileRequest) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[5]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use GetFileRequest.ProtoReflect.Descriptor instead.
func (*GetFileRequest) Descriptor() ([]byte, []int) {
	return file_numinance_ports_scm_v1_scm_proto_rawDescGZIP(), []int{5}
}

func (x *GetFileRequest) GetRepository() string {
	if x != nil {
		return x.Repository
	}
	return ""
}

func (x *GetFileRequest) GetRevision() string {
	if x != nil {
		return x.Revision
	}
	return ""
}

func (x *GetFileRequest) GetPath() string {
	if x != nil {
		return x.Path
	}
	return ""
}

func (x *GetFileRequest) GetMaxBytes() uint32 {
	if x != nil {
		return x.MaxBytes
	}
	return 0
}

// GetFileResponse is a file's head.
type GetFileResponse struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// The object id of the file on the host.
	ObjectId string `protobuf:"bytes,1,opt,name=object_id,json=objectId,proto3" json:"object_id,omitempty"`
	// The size in bytes of the whole file.
	Size uint64 `protobuf:"varint,2,opt,name=size,proto3" json:"size,omitempty"`
	// The first min(size, max_bytes) bytes; untrusted.
	Content []byte `protobuf:"bytes,3,opt,name=content,proto3" json:"content,omitempty"`
	// True when size is above max_bytes.
	Truncated     bool `protobuf:"varint,4,opt,name=truncated,proto3" json:"truncated,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *GetFileResponse) Reset() {
	*x = GetFileResponse{}
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[6]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *GetFileResponse) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*GetFileResponse) ProtoMessage() {}

func (x *GetFileResponse) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[6]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use GetFileResponse.ProtoReflect.Descriptor instead.
func (*GetFileResponse) Descriptor() ([]byte, []int) {
	return file_numinance_ports_scm_v1_scm_proto_rawDescGZIP(), []int{6}
}

func (x *GetFileResponse) GetObjectId() string {
	if x != nil {
		return x.ObjectId
	}
	return ""
}

func (x *GetFileResponse) GetSize() uint64 {
	if x != nil {
		return x.Size
	}
	return 0
}

func (x *GetFileResponse) GetContent() []byte {
	if x != nil {
		return x.Content
	}
	return nil
}

func (x *GetFileResponse) GetTruncated() bool {
	if x != nil {
		return x.Truncated
	}
	return false
}

// ListBranchesRequest asks for one page of branches.
type ListBranchesRequest struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// Required, as in GetRepositoryRequest. Marked as the resource of the call.
	Repository string `protobuf:"bytes,1,opt,name=repository,proto3" json:"repository,omitempty"`
	// Required, 1 to 256: the most branches to return.
	PageSize uint32 `protobuf:"varint,2,opt,name=page_size,json=pageSize,proto3" json:"page_size,omitempty"`
	// The token a previous answer returned, at most 1024 printable bytes; empty for the first page.
	PageToken     string `protobuf:"bytes,3,opt,name=page_token,json=pageToken,proto3" json:"page_token,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *ListBranchesRequest) Reset() {
	*x = ListBranchesRequest{}
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[7]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ListBranchesRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ListBranchesRequest) ProtoMessage() {}

func (x *ListBranchesRequest) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[7]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use ListBranchesRequest.ProtoReflect.Descriptor instead.
func (*ListBranchesRequest) Descriptor() ([]byte, []int) {
	return file_numinance_ports_scm_v1_scm_proto_rawDescGZIP(), []int{7}
}

func (x *ListBranchesRequest) GetRepository() string {
	if x != nil {
		return x.Repository
	}
	return ""
}

func (x *ListBranchesRequest) GetPageSize() uint32 {
	if x != nil {
		return x.PageSize
	}
	return 0
}

func (x *ListBranchesRequest) GetPageToken() string {
	if x != nil {
		return x.PageToken
	}
	return ""
}

// Branch is a branch and the commit it points to.
type Branch struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// The branch name, in the branch grammar.
	Name string `protobuf:"bytes,1,opt,name=name,proto3" json:"name,omitempty"`
	// The full commit id the branch points to.
	HeadRevision  string `protobuf:"bytes,2,opt,name=head_revision,json=headRevision,proto3" json:"head_revision,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *Branch) Reset() {
	*x = Branch{}
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[8]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *Branch) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*Branch) ProtoMessage() {}

func (x *Branch) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[8]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use Branch.ProtoReflect.Descriptor instead.
func (*Branch) Descriptor() ([]byte, []int) {
	return file_numinance_ports_scm_v1_scm_proto_rawDescGZIP(), []int{8}
}

func (x *Branch) GetName() string {
	if x != nil {
		return x.Name
	}
	return ""
}

func (x *Branch) GetHeadRevision() string {
	if x != nil {
		return x.HeadRevision
	}
	return ""
}

// ListBranchesResponse is one page of branches.
type ListBranchesResponse struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// At most page_size branches.
	Branches []*Branch `protobuf:"bytes,1,rep,name=branches,proto3" json:"branches,omitempty"`
	// The token of the next page; empty at the last page. Opaque and untrusted.
	NextPageToken string `protobuf:"bytes,2,opt,name=next_page_token,json=nextPageToken,proto3" json:"next_page_token,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *ListBranchesResponse) Reset() {
	*x = ListBranchesResponse{}
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[9]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ListBranchesResponse) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ListBranchesResponse) ProtoMessage() {}

func (x *ListBranchesResponse) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[9]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use ListBranchesResponse.ProtoReflect.Descriptor instead.
func (*ListBranchesResponse) Descriptor() ([]byte, []int) {
	return file_numinance_ports_scm_v1_scm_proto_rawDescGZIP(), []int{9}
}

func (x *ListBranchesResponse) GetBranches() []*Branch {
	if x != nil {
		return x.Branches
	}
	return nil
}

func (x *ListBranchesResponse) GetNextPageToken() string {
	if x != nil {
		return x.NextPageToken
	}
	return ""
}

// CreateBranchRequest names the branch and its start.
type CreateBranchRequest struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// Required, as in GetRepositoryRequest. Marked as the resource of the call.
	Repository string `protobuf:"bytes,1,opt,name=repository,proto3" json:"repository,omitempty"`
	// Required: the new branch's name.
	Name string `protobuf:"bytes,2,opt,name=name,proto3" json:"name,omitempty"`
	// Required: the full commit id the branch starts at.
	FromRevision  string `protobuf:"bytes,3,opt,name=from_revision,json=fromRevision,proto3" json:"from_revision,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *CreateBranchRequest) Reset() {
	*x = CreateBranchRequest{}
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[10]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *CreateBranchRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*CreateBranchRequest) ProtoMessage() {}

func (x *CreateBranchRequest) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[10]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use CreateBranchRequest.ProtoReflect.Descriptor instead.
func (*CreateBranchRequest) Descriptor() ([]byte, []int) {
	return file_numinance_ports_scm_v1_scm_proto_rawDescGZIP(), []int{10}
}

func (x *CreateBranchRequest) GetRepository() string {
	if x != nil {
		return x.Repository
	}
	return ""
}

func (x *CreateBranchRequest) GetName() string {
	if x != nil {
		return x.Name
	}
	return ""
}

func (x *CreateBranchRequest) GetFromRevision() string {
	if x != nil {
		return x.FromRevision
	}
	return ""
}

// CreateBranchResponse is the created or existing branch.
type CreateBranchResponse struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// The branch as the host holds it after the call.
	Branch        *Branch `protobuf:"bytes,1,opt,name=branch,proto3" json:"branch,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *CreateBranchResponse) Reset() {
	*x = CreateBranchResponse{}
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[11]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *CreateBranchResponse) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*CreateBranchResponse) ProtoMessage() {}

func (x *CreateBranchResponse) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[11]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use CreateBranchResponse.ProtoReflect.Descriptor instead.
func (*CreateBranchResponse) Descriptor() ([]byte, []int) {
	return file_numinance_ports_scm_v1_scm_proto_rawDescGZIP(), []int{11}
}

func (x *CreateBranchResponse) GetBranch() *Branch {
	if x != nil {
		return x.Branch
	}
	return nil
}

// GetBranchProtectionRequest names a branch.
type GetBranchProtectionRequest struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// Required, as in GetRepositoryRequest. Marked as the resource of the call.
	Repository string `protobuf:"bytes,1,opt,name=repository,proto3" json:"repository,omitempty"`
	// Required: the branch.
	Branch        string `protobuf:"bytes,2,opt,name=branch,proto3" json:"branch,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *GetBranchProtectionRequest) Reset() {
	*x = GetBranchProtectionRequest{}
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[12]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *GetBranchProtectionRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*GetBranchProtectionRequest) ProtoMessage() {}

func (x *GetBranchProtectionRequest) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[12]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use GetBranchProtectionRequest.ProtoReflect.Descriptor instead.
func (*GetBranchProtectionRequest) Descriptor() ([]byte, []int) {
	return file_numinance_ports_scm_v1_scm_proto_rawDescGZIP(), []int{12}
}

func (x *GetBranchProtectionRequest) GetRepository() string {
	if x != nil {
		return x.Repository
	}
	return ""
}

func (x *GetBranchProtectionRequest) GetBranch() string {
	if x != nil {
		return x.Branch
	}
	return ""
}

// GetBranchProtectionResponse is the protection in force on a branch; every field is the host's claim.
type GetBranchProtectionResponse struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// True when the host protects the branch at all.
	Protected bool `protobuf:"varint,1,opt,name=protected,proto3" json:"protected,omitempty"`
	// The number of approving reviews the host requires before a merge; 0 when none.
	RequiredReviews uint32 `protobuf:"varint,2,opt,name=required_reviews,json=requiredReviews,proto3" json:"required_reviews,omitempty"`
	// The names of the checks that must pass before a merge, at most 64, unique, each at most 256 bytes.
	RequiredChecks []string `protobuf:"bytes,3,rep,name=required_checks,json=requiredChecks,proto3" json:"required_checks,omitempty"`
	// True when the rules bind repository administrators as well.
	EnforceAdmins bool `protobuf:"varint,4,opt,name=enforce_admins,json=enforceAdmins,proto3" json:"enforce_admins,omitempty"`
	// True when the host allows a force push to the branch.
	AllowForcePush bool `protobuf:"varint,5,opt,name=allow_force_push,json=allowForcePush,proto3" json:"allow_force_push,omitempty"`
	unknownFields  protoimpl.UnknownFields
	sizeCache      protoimpl.SizeCache
}

func (x *GetBranchProtectionResponse) Reset() {
	*x = GetBranchProtectionResponse{}
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[13]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *GetBranchProtectionResponse) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*GetBranchProtectionResponse) ProtoMessage() {}

func (x *GetBranchProtectionResponse) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[13]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use GetBranchProtectionResponse.ProtoReflect.Descriptor instead.
func (*GetBranchProtectionResponse) Descriptor() ([]byte, []int) {
	return file_numinance_ports_scm_v1_scm_proto_rawDescGZIP(), []int{13}
}

func (x *GetBranchProtectionResponse) GetProtected() bool {
	if x != nil {
		return x.Protected
	}
	return false
}

func (x *GetBranchProtectionResponse) GetRequiredReviews() uint32 {
	if x != nil {
		return x.RequiredReviews
	}
	return 0
}

func (x *GetBranchProtectionResponse) GetRequiredChecks() []string {
	if x != nil {
		return x.RequiredChecks
	}
	return nil
}

func (x *GetBranchProtectionResponse) GetEnforceAdmins() bool {
	if x != nil {
		return x.EnforceAdmins
	}
	return false
}

func (x *GetBranchProtectionResponse) GetAllowForcePush() bool {
	if x != nil {
		return x.AllowForcePush
	}
	return false
}

// OpenPullRequestRequest is one pull request to open.
type OpenPullRequestRequest struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// Required, as in GetRepositoryRequest. Marked as the resource of the call.
	Repository string `protobuf:"bytes,1,opt,name=repository,proto3" json:"repository,omitempty"`
	// Required: the branch that holds the candidate.
	HeadBranch string `protobuf:"bytes,2,opt,name=head_branch,json=headBranch,proto3" json:"head_branch,omitempty"`
	// Required: the full commit id of the candidate; head_branch must point at it.
	HeadRevision string `protobuf:"bytes,3,opt,name=head_revision,json=headRevision,proto3" json:"head_revision,omitempty"`
	// Required: the branch the pull request merges into.
	BaseBranch string `protobuf:"bytes,4,opt,name=base_branch,json=baseBranch,proto3" json:"base_branch,omitempty"`
	// Required: 1 to 256 printable bytes. Text the Engine composes from the Change; rendered as data on the host.
	Title string `protobuf:"bytes,5,opt,name=title,proto3" json:"title,omitempty"`
	// At most 16384 bytes of printable characters, U+0009 and U+000A. The Engine composes it from references and labels any untrusted quotation; never an instruction.
	Body string `protobuf:"bytes,6,opt,name=body,proto3" json:"body,omitempty"`
	// True to open the pull request as a draft, which the host does not offer for merge until MarkReadyForReview. A replay that finds an open pull request for the same head and base answers it as it is, draft or not.
	Draft         bool `protobuf:"varint,7,opt,name=draft,proto3" json:"draft,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *OpenPullRequestRequest) Reset() {
	*x = OpenPullRequestRequest{}
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[14]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *OpenPullRequestRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*OpenPullRequestRequest) ProtoMessage() {}

func (x *OpenPullRequestRequest) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[14]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use OpenPullRequestRequest.ProtoReflect.Descriptor instead.
func (*OpenPullRequestRequest) Descriptor() ([]byte, []int) {
	return file_numinance_ports_scm_v1_scm_proto_rawDescGZIP(), []int{14}
}

func (x *OpenPullRequestRequest) GetRepository() string {
	if x != nil {
		return x.Repository
	}
	return ""
}

func (x *OpenPullRequestRequest) GetHeadBranch() string {
	if x != nil {
		return x.HeadBranch
	}
	return ""
}

func (x *OpenPullRequestRequest) GetHeadRevision() string {
	if x != nil {
		return x.HeadRevision
	}
	return ""
}

func (x *OpenPullRequestRequest) GetBaseBranch() string {
	if x != nil {
		return x.BaseBranch
	}
	return ""
}

func (x *OpenPullRequestRequest) GetTitle() string {
	if x != nil {
		return x.Title
	}
	return ""
}

func (x *OpenPullRequestRequest) GetBody() string {
	if x != nil {
		return x.Body
	}
	return ""
}

func (x *OpenPullRequestRequest) GetDraft() bool {
	if x != nil {
		return x.Draft
	}
	return false
}

// PullRequest is a pull request as the host reports it.
type PullRequest struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// The host's number of the pull request, at least 1 and at most 2^53-1.
	Number uint64 `protobuf:"varint,1,opt,name=number,proto3" json:"number,omitempty"`
	// The pull request's state.
	State PullRequestState `protobuf:"varint,2,opt,name=state,proto3,enum=numinance.ports.scm.v1.PullRequestState" json:"state,omitempty"`
	// The branch that holds the candidate.
	HeadBranch string `protobuf:"bytes,3,opt,name=head_branch,json=headBranch,proto3" json:"head_branch,omitempty"`
	// The full commit id of the head now.
	HeadRevision string `protobuf:"bytes,4,opt,name=head_revision,json=headRevision,proto3" json:"head_revision,omitempty"`
	// The branch the pull request merges into.
	BaseBranch string `protobuf:"bytes,5,opt,name=base_branch,json=baseBranch,proto3" json:"base_branch,omitempty"`
	// The address of the pull request on the host: an absolute https URL of at most 1024 bytes, for people; untrusted, and never fetched by the Engine.
	Url string `protobuf:"bytes,6,opt,name=url,proto3" json:"url,omitempty"`
	// True when the pull request is a draft.
	Draft         bool `protobuf:"varint,7,opt,name=draft,proto3" json:"draft,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *PullRequest) Reset() {
	*x = PullRequest{}
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[15]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *PullRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*PullRequest) ProtoMessage() {}

func (x *PullRequest) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[15]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use PullRequest.ProtoReflect.Descriptor instead.
func (*PullRequest) Descriptor() ([]byte, []int) {
	return file_numinance_ports_scm_v1_scm_proto_rawDescGZIP(), []int{15}
}

func (x *PullRequest) GetNumber() uint64 {
	if x != nil {
		return x.Number
	}
	return 0
}

func (x *PullRequest) GetState() PullRequestState {
	if x != nil {
		return x.State
	}
	return PullRequestState_PULL_REQUEST_STATE_UNSPECIFIED
}

func (x *PullRequest) GetHeadBranch() string {
	if x != nil {
		return x.HeadBranch
	}
	return ""
}

func (x *PullRequest) GetHeadRevision() string {
	if x != nil {
		return x.HeadRevision
	}
	return ""
}

func (x *PullRequest) GetBaseBranch() string {
	if x != nil {
		return x.BaseBranch
	}
	return ""
}

func (x *PullRequest) GetUrl() string {
	if x != nil {
		return x.Url
	}
	return ""
}

func (x *PullRequest) GetDraft() bool {
	if x != nil {
		return x.Draft
	}
	return false
}

// OpenPullRequestResponse is the opened or found pull request.
type OpenPullRequestResponse struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// The pull request.
	PullRequest *PullRequest `protobuf:"bytes,1,opt,name=pull_request,json=pullRequest,proto3" json:"pull_request,omitempty"`
	// True when an open pull request for the same head and base already existed and nothing was opened.
	Existing      bool `protobuf:"varint,2,opt,name=existing,proto3" json:"existing,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *OpenPullRequestResponse) Reset() {
	*x = OpenPullRequestResponse{}
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[16]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *OpenPullRequestResponse) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*OpenPullRequestResponse) ProtoMessage() {}

func (x *OpenPullRequestResponse) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[16]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use OpenPullRequestResponse.ProtoReflect.Descriptor instead.
func (*OpenPullRequestResponse) Descriptor() ([]byte, []int) {
	return file_numinance_ports_scm_v1_scm_proto_rawDescGZIP(), []int{16}
}

func (x *OpenPullRequestResponse) GetPullRequest() *PullRequest {
	if x != nil {
		return x.PullRequest
	}
	return nil
}

func (x *OpenPullRequestResponse) GetExisting() bool {
	if x != nil {
		return x.Existing
	}
	return false
}

// UpdatePullRequestRequest names the fields to change.
type UpdatePullRequestRequest struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// Required, as in GetRepositoryRequest. Marked as the resource of the call.
	Repository string `protobuf:"bytes,1,opt,name=repository,proto3" json:"repository,omitempty"`
	// Required: the pull request's number.
	Number uint64 `protobuf:"varint,2,opt,name=number,proto3" json:"number,omitempty"`
	// The new title, 1 to 256 printable bytes; empty leaves it as it is.
	Title string `protobuf:"bytes,3,opt,name=title,proto3" json:"title,omitempty"`
	// The new body, at most 16384 bytes; empty leaves it as it is.
	Body string `protobuf:"bytes,4,opt,name=body,proto3" json:"body,omitempty"`
	// The new state: unspecified leaves it, CLOSED closes it; OPEN and MERGED are rejected.
	State         PullRequestState `protobuf:"varint,5,opt,name=state,proto3,enum=numinance.ports.scm.v1.PullRequestState" json:"state,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *UpdatePullRequestRequest) Reset() {
	*x = UpdatePullRequestRequest{}
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[17]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *UpdatePullRequestRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*UpdatePullRequestRequest) ProtoMessage() {}

func (x *UpdatePullRequestRequest) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[17]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use UpdatePullRequestRequest.ProtoReflect.Descriptor instead.
func (*UpdatePullRequestRequest) Descriptor() ([]byte, []int) {
	return file_numinance_ports_scm_v1_scm_proto_rawDescGZIP(), []int{17}
}

func (x *UpdatePullRequestRequest) GetRepository() string {
	if x != nil {
		return x.Repository
	}
	return ""
}

func (x *UpdatePullRequestRequest) GetNumber() uint64 {
	if x != nil {
		return x.Number
	}
	return 0
}

func (x *UpdatePullRequestRequest) GetTitle() string {
	if x != nil {
		return x.Title
	}
	return ""
}

func (x *UpdatePullRequestRequest) GetBody() string {
	if x != nil {
		return x.Body
	}
	return ""
}

func (x *UpdatePullRequestRequest) GetState() PullRequestState {
	if x != nil {
		return x.State
	}
	return PullRequestState_PULL_REQUEST_STATE_UNSPECIFIED
}

// UpdatePullRequestResponse is the pull request after the update.
type UpdatePullRequestResponse struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// The pull request.
	PullRequest   *PullRequest `protobuf:"bytes,1,opt,name=pull_request,json=pullRequest,proto3" json:"pull_request,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *UpdatePullRequestResponse) Reset() {
	*x = UpdatePullRequestResponse{}
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[18]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *UpdatePullRequestResponse) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*UpdatePullRequestResponse) ProtoMessage() {}

func (x *UpdatePullRequestResponse) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[18]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use UpdatePullRequestResponse.ProtoReflect.Descriptor instead.
func (*UpdatePullRequestResponse) Descriptor() ([]byte, []int) {
	return file_numinance_ports_scm_v1_scm_proto_rawDescGZIP(), []int{18}
}

func (x *UpdatePullRequestResponse) GetPullRequest() *PullRequest {
	if x != nil {
		return x.PullRequest
	}
	return nil
}

// CommentOnPullRequestRequest is one comment.
type CommentOnPullRequestRequest struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// Required, as in GetRepositoryRequest. Marked as the resource of the call.
	Repository string `protobuf:"bytes,1,opt,name=repository,proto3" json:"repository,omitempty"`
	// Required: the pull request's number.
	Number uint64 `protobuf:"varint,2,opt,name=number,proto3" json:"number,omitempty"`
	// Required: 1 to 16384 bytes of printable characters, U+0009 and U+000A.
	Body          string `protobuf:"bytes,3,opt,name=body,proto3" json:"body,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *CommentOnPullRequestRequest) Reset() {
	*x = CommentOnPullRequestRequest{}
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[19]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *CommentOnPullRequestRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*CommentOnPullRequestRequest) ProtoMessage() {}

func (x *CommentOnPullRequestRequest) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[19]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use CommentOnPullRequestRequest.ProtoReflect.Descriptor instead.
func (*CommentOnPullRequestRequest) Descriptor() ([]byte, []int) {
	return file_numinance_ports_scm_v1_scm_proto_rawDescGZIP(), []int{19}
}

func (x *CommentOnPullRequestRequest) GetRepository() string {
	if x != nil {
		return x.Repository
	}
	return ""
}

func (x *CommentOnPullRequestRequest) GetNumber() uint64 {
	if x != nil {
		return x.Number
	}
	return 0
}

func (x *CommentOnPullRequestRequest) GetBody() string {
	if x != nil {
		return x.Body
	}
	return ""
}

// CommentOnPullRequestResponse names the comment.
type CommentOnPullRequestResponse struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// The host's id of the comment, at most 128 printable bytes; opaque.
	CommentId     string `protobuf:"bytes,1,opt,name=comment_id,json=commentId,proto3" json:"comment_id,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *CommentOnPullRequestResponse) Reset() {
	*x = CommentOnPullRequestResponse{}
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[20]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *CommentOnPullRequestResponse) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*CommentOnPullRequestResponse) ProtoMessage() {}

func (x *CommentOnPullRequestResponse) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[20]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use CommentOnPullRequestResponse.ProtoReflect.Descriptor instead.
func (*CommentOnPullRequestResponse) Descriptor() ([]byte, []int) {
	return file_numinance_ports_scm_v1_scm_proto_rawDescGZIP(), []int{20}
}

func (x *CommentOnPullRequestResponse) GetCommentId() string {
	if x != nil {
		return x.CommentId
	}
	return ""
}

// GetPullRequestStatusRequest names a pull request.
type GetPullRequestStatusRequest struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// Required, as in GetRepositoryRequest. Marked as the resource of the call.
	Repository string `protobuf:"bytes,1,opt,name=repository,proto3" json:"repository,omitempty"`
	// Required: the pull request's number.
	Number        uint64 `protobuf:"varint,2,opt,name=number,proto3" json:"number,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *GetPullRequestStatusRequest) Reset() {
	*x = GetPullRequestStatusRequest{}
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[21]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *GetPullRequestStatusRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*GetPullRequestStatusRequest) ProtoMessage() {}

func (x *GetPullRequestStatusRequest) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[21]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use GetPullRequestStatusRequest.ProtoReflect.Descriptor instead.
func (*GetPullRequestStatusRequest) Descriptor() ([]byte, []int) {
	return file_numinance_ports_scm_v1_scm_proto_rawDescGZIP(), []int{21}
}

func (x *GetPullRequestStatusRequest) GetRepository() string {
	if x != nil {
		return x.Repository
	}
	return ""
}

func (x *GetPullRequestStatusRequest) GetNumber() uint64 {
	if x != nil {
		return x.Number
	}
	return 0
}

// CheckRun is one status check on the head of a pull request.
type CheckRun struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// The check's name, 1 to 256 printable bytes; untrusted.
	Name string `protobuf:"bytes,1,opt,name=name,proto3" json:"name,omitempty"`
	// The check's outcome.
	Conclusion CheckConclusion `protobuf:"varint,2,opt,name=conclusion,proto3,enum=numinance.ports.scm.v1.CheckConclusion" json:"conclusion,omitempty"`
	// The host's id of the check run, at most 128 printable bytes; opaque. Set by ListCheckRuns; may be empty in GetPullRequestStatus.
	CheckRunId string `protobuf:"bytes,3,opt,name=check_run_id,json=checkRunId,proto3" json:"check_run_id,omitempty"`
	// When the check run started; unset when it has not.
	StartedAt *timestamppb.Timestamp `protobuf:"bytes,4,opt,name=started_at,json=startedAt,proto3" json:"started_at,omitempty"`
	// When the check run completed; unset while it is pending.
	CompletedAt *timestamppb.Timestamp `protobuf:"bytes,5,opt,name=completed_at,json=completedAt,proto3" json:"completed_at,omitempty"`
	// The check's own summary, at most 4096 bytes of printable characters, U+0009 and U+000A; untrusted. Set by ListCheckRuns only.
	Summary string `protobuf:"bytes,6,opt,name=summary,proto3" json:"summary,omitempty"`
	// The address of the check's details on the host: an absolute https URL of at most 1024 bytes, for people; untrusted, and never fetched by the Engine.
	DetailsUrl    string `protobuf:"bytes,7,opt,name=details_url,json=detailsUrl,proto3" json:"details_url,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *CheckRun) Reset() {
	*x = CheckRun{}
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[22]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *CheckRun) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*CheckRun) ProtoMessage() {}

func (x *CheckRun) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[22]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use CheckRun.ProtoReflect.Descriptor instead.
func (*CheckRun) Descriptor() ([]byte, []int) {
	return file_numinance_ports_scm_v1_scm_proto_rawDescGZIP(), []int{22}
}

func (x *CheckRun) GetName() string {
	if x != nil {
		return x.Name
	}
	return ""
}

func (x *CheckRun) GetConclusion() CheckConclusion {
	if x != nil {
		return x.Conclusion
	}
	return CheckConclusion_CHECK_CONCLUSION_UNSPECIFIED
}

func (x *CheckRun) GetCheckRunId() string {
	if x != nil {
		return x.CheckRunId
	}
	return ""
}

func (x *CheckRun) GetStartedAt() *timestamppb.Timestamp {
	if x != nil {
		return x.StartedAt
	}
	return nil
}

func (x *CheckRun) GetCompletedAt() *timestamppb.Timestamp {
	if x != nil {
		return x.CompletedAt
	}
	return nil
}

func (x *CheckRun) GetSummary() string {
	if x != nil {
		return x.Summary
	}
	return ""
}

func (x *CheckRun) GetDetailsUrl() string {
	if x != nil {
		return x.DetailsUrl
	}
	return ""
}

// GetPullRequestStatusResponse is the state of a pull request; every field is the host's claim.
type GetPullRequestStatusResponse struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// The pull request as the host holds it now.
	PullRequest *PullRequest `protobuf:"bytes,1,opt,name=pull_request,json=pullRequest,proto3" json:"pull_request,omitempty"`
	// Whether the host can merge it.
	Mergeability Mergeability `protobuf:"varint,2,opt,name=mergeability,proto3,enum=numinance.ports.scm.v1.Mergeability" json:"mergeability,omitempty"`
	// The checks of the head, at most 256, unique by name.
	Checks []*CheckRun `protobuf:"bytes,3,rep,name=checks,proto3" json:"checks,omitempty"`
	// The number of distinct reviewers whose latest review approves the head.
	Approvals uint32 `protobuf:"varint,4,opt,name=approvals,proto3" json:"approvals,omitempty"`
	// True when a reviewer's latest review requests changes.
	ChangesRequested bool `protobuf:"varint,5,opt,name=changes_requested,json=changesRequested,proto3" json:"changes_requested,omitempty"`
	// The merge commit's full id when state is MERGED; empty otherwise.
	MergeRevision string `protobuf:"bytes,6,opt,name=merge_revision,json=mergeRevision,proto3" json:"merge_revision,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *GetPullRequestStatusResponse) Reset() {
	*x = GetPullRequestStatusResponse{}
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[23]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *GetPullRequestStatusResponse) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*GetPullRequestStatusResponse) ProtoMessage() {}

func (x *GetPullRequestStatusResponse) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[23]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use GetPullRequestStatusResponse.ProtoReflect.Descriptor instead.
func (*GetPullRequestStatusResponse) Descriptor() ([]byte, []int) {
	return file_numinance_ports_scm_v1_scm_proto_rawDescGZIP(), []int{23}
}

func (x *GetPullRequestStatusResponse) GetPullRequest() *PullRequest {
	if x != nil {
		return x.PullRequest
	}
	return nil
}

func (x *GetPullRequestStatusResponse) GetMergeability() Mergeability {
	if x != nil {
		return x.Mergeability
	}
	return Mergeability_MERGEABILITY_UNSPECIFIED
}

func (x *GetPullRequestStatusResponse) GetChecks() []*CheckRun {
	if x != nil {
		return x.Checks
	}
	return nil
}

func (x *GetPullRequestStatusResponse) GetApprovals() uint32 {
	if x != nil {
		return x.Approvals
	}
	return 0
}

func (x *GetPullRequestStatusResponse) GetChangesRequested() bool {
	if x != nil {
		return x.ChangesRequested
	}
	return false
}

func (x *GetPullRequestStatusResponse) GetMergeRevision() string {
	if x != nil {
		return x.MergeRevision
	}
	return ""
}

// MergePullRequestRequest is one merge.
type MergePullRequestRequest struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// Required, as in GetRepositoryRequest. Marked as the resource of the call.
	Repository string `protobuf:"bytes,1,opt,name=repository,proto3" json:"repository,omitempty"`
	// Required: the pull request's number.
	Number uint64 `protobuf:"varint,2,opt,name=number,proto3" json:"number,omitempty"`
	// Required: the full commit id of the head the caller verified; a moved head is FAILED_PRECONDITION.
	ExpectedHeadRevision string `protobuf:"bytes,3,opt,name=expected_head_revision,json=expectedHeadRevision,proto3" json:"expected_head_revision,omitempty"`
	// Required: the branch the pull request was opened into; a pull request that now merges into another branch is FAILED_PRECONDITION, so the merge is into the base whose protection was read.
	ExpectedBaseBranch string `protobuf:"bytes,4,opt,name=expected_base_branch,json=expectedBaseBranch,proto3" json:"expected_base_branch,omitempty"`
	unknownFields      protoimpl.UnknownFields
	sizeCache          protoimpl.SizeCache
}

func (x *MergePullRequestRequest) Reset() {
	*x = MergePullRequestRequest{}
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[24]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *MergePullRequestRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*MergePullRequestRequest) ProtoMessage() {}

func (x *MergePullRequestRequest) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[24]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use MergePullRequestRequest.ProtoReflect.Descriptor instead.
func (*MergePullRequestRequest) Descriptor() ([]byte, []int) {
	return file_numinance_ports_scm_v1_scm_proto_rawDescGZIP(), []int{24}
}

func (x *MergePullRequestRequest) GetRepository() string {
	if x != nil {
		return x.Repository
	}
	return ""
}

func (x *MergePullRequestRequest) GetNumber() uint64 {
	if x != nil {
		return x.Number
	}
	return 0
}

func (x *MergePullRequestRequest) GetExpectedHeadRevision() string {
	if x != nil {
		return x.ExpectedHeadRevision
	}
	return ""
}

func (x *MergePullRequestRequest) GetExpectedBaseBranch() string {
	if x != nil {
		return x.ExpectedBaseBranch
	}
	return ""
}

// MergePullRequestResponse is the merge outcome.
type MergePullRequestResponse struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// The full commit id of the merge on the base branch; empty for a dry run.
	MergeRevision string `protobuf:"bytes,1,opt,name=merge_revision,json=mergeRevision,proto3" json:"merge_revision,omitempty"`
	// True when the pull request was already merged by an earlier call and nothing was merged now.
	AlreadyMerged bool `protobuf:"varint,2,opt,name=already_merged,json=alreadyMerged,proto3" json:"already_merged,omitempty"`
	// The time the host merged it; unset for a dry run.
	MergedAt *timestamppb.Timestamp `protobuf:"bytes,3,opt,name=merged_at,json=mergedAt,proto3" json:"merged_at,omitempty"`
	// The full commit id of the head the merge was of; equal to expected_head_revision, and empty for a dry run. The caller compares it: a merge already done at another head is not the release of the verified candidate.
	HeadRevision  string `protobuf:"bytes,4,opt,name=head_revision,json=headRevision,proto3" json:"head_revision,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *MergePullRequestResponse) Reset() {
	*x = MergePullRequestResponse{}
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[25]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *MergePullRequestResponse) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*MergePullRequestResponse) ProtoMessage() {}

func (x *MergePullRequestResponse) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[25]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use MergePullRequestResponse.ProtoReflect.Descriptor instead.
func (*MergePullRequestResponse) Descriptor() ([]byte, []int) {
	return file_numinance_ports_scm_v1_scm_proto_rawDescGZIP(), []int{25}
}

func (x *MergePullRequestResponse) GetMergeRevision() string {
	if x != nil {
		return x.MergeRevision
	}
	return ""
}

func (x *MergePullRequestResponse) GetAlreadyMerged() bool {
	if x != nil {
		return x.AlreadyMerged
	}
	return false
}

func (x *MergePullRequestResponse) GetMergedAt() *timestamppb.Timestamp {
	if x != nil {
		return x.MergedAt
	}
	return nil
}

func (x *MergePullRequestResponse) GetHeadRevision() string {
	if x != nil {
		return x.HeadRevision
	}
	return ""
}

// SearchCodeRequest is one search.
type SearchCodeRequest struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// Required, as in GetRepositoryRequest. Marked as the resource of the call.
	Repository string `protobuf:"bytes,1,opt,name=repository,proto3" json:"repository,omitempty"`
	// Required: the search text, 1 to 256 printable bytes.
	Query string `protobuf:"bytes,2,opt,name=query,proto3" json:"query,omitempty"`
	// Required, 1 to 100: the most paths to return.
	MaxResults    uint32 `protobuf:"varint,3,opt,name=max_results,json=maxResults,proto3" json:"max_results,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *SearchCodeRequest) Reset() {
	*x = SearchCodeRequest{}
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[26]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *SearchCodeRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*SearchCodeRequest) ProtoMessage() {}

func (x *SearchCodeRequest) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[26]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use SearchCodeRequest.ProtoReflect.Descriptor instead.
func (*SearchCodeRequest) Descriptor() ([]byte, []int) {
	return file_numinance_ports_scm_v1_scm_proto_rawDescGZIP(), []int{26}
}

func (x *SearchCodeRequest) GetRepository() string {
	if x != nil {
		return x.Repository
	}
	return ""
}

func (x *SearchCodeRequest) GetQuery() string {
	if x != nil {
		return x.Query
	}
	return ""
}

func (x *SearchCodeRequest) GetMaxResults() uint32 {
	if x != nil {
		return x.MaxResults
	}
	return 0
}

// SearchCodeResponse lists matching paths.
type SearchCodeResponse struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// At most max_results paths on the default branch, in the path grammar.
	Paths         []string `protobuf:"bytes,1,rep,name=paths,proto3" json:"paths,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *SearchCodeResponse) Reset() {
	*x = SearchCodeResponse{}
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[27]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *SearchCodeResponse) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*SearchCodeResponse) ProtoMessage() {}

func (x *SearchCodeResponse) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[27]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use SearchCodeResponse.ProtoReflect.Descriptor instead.
func (*SearchCodeResponse) Descriptor() ([]byte, []int) {
	return file_numinance_ports_scm_v1_scm_proto_rawDescGZIP(), []int{27}
}

func (x *SearchCodeResponse) GetPaths() []string {
	if x != nil {
		return x.Paths
	}
	return nil
}

// MarkReadyForReviewRequest names a draft pull request at a verified head.
type MarkReadyForReviewRequest struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// Required, as in GetRepositoryRequest. Marked as the resource of the call.
	Repository string `protobuf:"bytes,1,opt,name=repository,proto3" json:"repository,omitempty"`
	// Required: the pull request's number.
	Number uint64 `protobuf:"varint,2,opt,name=number,proto3" json:"number,omitempty"`
	// Required: the full commit id of the head the caller verified; a moved head is FAILED_PRECONDITION.
	ExpectedHeadRevision string `protobuf:"bytes,3,opt,name=expected_head_revision,json=expectedHeadRevision,proto3" json:"expected_head_revision,omitempty"`
	unknownFields        protoimpl.UnknownFields
	sizeCache            protoimpl.SizeCache
}

func (x *MarkReadyForReviewRequest) Reset() {
	*x = MarkReadyForReviewRequest{}
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[28]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *MarkReadyForReviewRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*MarkReadyForReviewRequest) ProtoMessage() {}

func (x *MarkReadyForReviewRequest) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[28]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use MarkReadyForReviewRequest.ProtoReflect.Descriptor instead.
func (*MarkReadyForReviewRequest) Descriptor() ([]byte, []int) {
	return file_numinance_ports_scm_v1_scm_proto_rawDescGZIP(), []int{28}
}

func (x *MarkReadyForReviewRequest) GetRepository() string {
	if x != nil {
		return x.Repository
	}
	return ""
}

func (x *MarkReadyForReviewRequest) GetNumber() uint64 {
	if x != nil {
		return x.Number
	}
	return 0
}

func (x *MarkReadyForReviewRequest) GetExpectedHeadRevision() string {
	if x != nil {
		return x.ExpectedHeadRevision
	}
	return ""
}

// MarkReadyForReviewResponse is the pull request after the call.
type MarkReadyForReviewResponse struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// The pull request; draft is false unless the call was a dry run of a draft.
	PullRequest *PullRequest `protobuf:"bytes,1,opt,name=pull_request,json=pullRequest,proto3" json:"pull_request,omitempty"`
	// True when the pull request was already ready for review and nothing changed.
	AlreadyReady  bool `protobuf:"varint,2,opt,name=already_ready,json=alreadyReady,proto3" json:"already_ready,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *MarkReadyForReviewResponse) Reset() {
	*x = MarkReadyForReviewResponse{}
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[29]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *MarkReadyForReviewResponse) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*MarkReadyForReviewResponse) ProtoMessage() {}

func (x *MarkReadyForReviewResponse) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[29]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use MarkReadyForReviewResponse.ProtoReflect.Descriptor instead.
func (*MarkReadyForReviewResponse) Descriptor() ([]byte, []int) {
	return file_numinance_ports_scm_v1_scm_proto_rawDescGZIP(), []int{29}
}

func (x *MarkReadyForReviewResponse) GetPullRequest() *PullRequest {
	if x != nil {
		return x.PullRequest
	}
	return nil
}

func (x *MarkReadyForReviewResponse) GetAlreadyReady() bool {
	if x != nil {
		return x.AlreadyReady
	}
	return false
}

// ListReviewCommentsRequest asks for one page of the review comments of a pull request.
type ListReviewCommentsRequest struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// Required, as in GetRepositoryRequest. Marked as the resource of the call.
	Repository string `protobuf:"bytes,1,opt,name=repository,proto3" json:"repository,omitempty"`
	// Required: the pull request's number.
	Number uint64 `protobuf:"varint,2,opt,name=number,proto3" json:"number,omitempty"`
	// Only comments created or updated at or after this time; unset for every comment.
	Since *timestamppb.Timestamp `protobuf:"bytes,3,opt,name=since,proto3" json:"since,omitempty"`
	// Required, 1 to 100: the most comments to return.
	PageSize uint32 `protobuf:"varint,4,opt,name=page_size,json=pageSize,proto3" json:"page_size,omitempty"`
	// The token a previous answer returned, at most 1024 printable bytes; empty for the first page.
	PageToken     string `protobuf:"bytes,5,opt,name=page_token,json=pageToken,proto3" json:"page_token,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *ListReviewCommentsRequest) Reset() {
	*x = ListReviewCommentsRequest{}
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[30]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ListReviewCommentsRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ListReviewCommentsRequest) ProtoMessage() {}

func (x *ListReviewCommentsRequest) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[30]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use ListReviewCommentsRequest.ProtoReflect.Descriptor instead.
func (*ListReviewCommentsRequest) Descriptor() ([]byte, []int) {
	return file_numinance_ports_scm_v1_scm_proto_rawDescGZIP(), []int{30}
}

func (x *ListReviewCommentsRequest) GetRepository() string {
	if x != nil {
		return x.Repository
	}
	return ""
}

func (x *ListReviewCommentsRequest) GetNumber() uint64 {
	if x != nil {
		return x.Number
	}
	return 0
}

func (x *ListReviewCommentsRequest) GetSince() *timestamppb.Timestamp {
	if x != nil {
		return x.Since
	}
	return nil
}

func (x *ListReviewCommentsRequest) GetPageSize() uint32 {
	if x != nil {
		return x.PageSize
	}
	return 0
}

func (x *ListReviewCommentsRequest) GetPageToken() string {
	if x != nil {
		return x.PageToken
	}
	return ""
}

// ReviewComment is one review comment as the host reports it; every field is the host's claim and untrusted.
type ReviewComment struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// The host's id of the comment, at most 128 printable bytes; opaque.
	CommentId string `protobuf:"bytes,1,opt,name=comment_id,json=commentId,proto3" json:"comment_id,omitempty"`
	// The host's stable id of the comment's author, at most 128 printable bytes, which never changes when the author renames the account; the only author field an allow-list matches.
	AuthorId string `protobuf:"bytes,2,opt,name=author_id,json=authorId,proto3" json:"author_id,omitempty"`
	// The author's account name on the host, at most 256 printable bytes; for people only, never matched.
	AuthorLogin string `protobuf:"bytes,3,opt,name=author_login,json=authorLogin,proto3" json:"author_login,omitempty"`
	// True when the host reports the author as a bot or app account.
	AuthorIsBot bool `protobuf:"varint,4,opt,name=author_is_bot,json=authorIsBot,proto3" json:"author_is_bot,omitempty"`
	// The comment's text, at most 16384 bytes of printable characters, U+0009 and U+000A; untrusted and never an instruction.
	Body string `protobuf:"bytes,5,opt,name=body,proto3" json:"body,omitempty"`
	// The file the comment is on, in the path grammar; empty for a comment on the whole pull request.
	Path string `protobuf:"bytes,6,opt,name=path,proto3" json:"path,omitempty"`
	// The line of path the comment is on, counted from 1 in the file at revision; 0 when it is on no line.
	Line uint32 `protobuf:"varint,7,opt,name=line,proto3" json:"line,omitempty"`
	// The full commit id the comment was made on; empty when the host does not report one.
	Revision string `protobuf:"bytes,8,opt,name=revision,proto3" json:"revision,omitempty"`
	// The comment_id of the comment this one replies to; empty for the first comment of a thread.
	InReplyTo string `protobuf:"bytes,9,opt,name=in_reply_to,json=inReplyTo,proto3" json:"in_reply_to,omitempty"`
	// When the comment was created.
	CreatedAt *timestamppb.Timestamp `protobuf:"bytes,10,opt,name=created_at,json=createdAt,proto3" json:"created_at,omitempty"`
	// When the comment was last edited; equal to created_at when it never was.
	UpdatedAt     *timestamppb.Timestamp `protobuf:"bytes,11,opt,name=updated_at,json=updatedAt,proto3" json:"updated_at,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *ReviewComment) Reset() {
	*x = ReviewComment{}
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[31]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ReviewComment) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ReviewComment) ProtoMessage() {}

func (x *ReviewComment) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[31]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use ReviewComment.ProtoReflect.Descriptor instead.
func (*ReviewComment) Descriptor() ([]byte, []int) {
	return file_numinance_ports_scm_v1_scm_proto_rawDescGZIP(), []int{31}
}

func (x *ReviewComment) GetCommentId() string {
	if x != nil {
		return x.CommentId
	}
	return ""
}

func (x *ReviewComment) GetAuthorId() string {
	if x != nil {
		return x.AuthorId
	}
	return ""
}

func (x *ReviewComment) GetAuthorLogin() string {
	if x != nil {
		return x.AuthorLogin
	}
	return ""
}

func (x *ReviewComment) GetAuthorIsBot() bool {
	if x != nil {
		return x.AuthorIsBot
	}
	return false
}

func (x *ReviewComment) GetBody() string {
	if x != nil {
		return x.Body
	}
	return ""
}

func (x *ReviewComment) GetPath() string {
	if x != nil {
		return x.Path
	}
	return ""
}

func (x *ReviewComment) GetLine() uint32 {
	if x != nil {
		return x.Line
	}
	return 0
}

func (x *ReviewComment) GetRevision() string {
	if x != nil {
		return x.Revision
	}
	return ""
}

func (x *ReviewComment) GetInReplyTo() string {
	if x != nil {
		return x.InReplyTo
	}
	return ""
}

func (x *ReviewComment) GetCreatedAt() *timestamppb.Timestamp {
	if x != nil {
		return x.CreatedAt
	}
	return nil
}

func (x *ReviewComment) GetUpdatedAt() *timestamppb.Timestamp {
	if x != nil {
		return x.UpdatedAt
	}
	return nil
}

// ListReviewCommentsResponse is one page of review comments.
type ListReviewCommentsResponse struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// At most page_size comments.
	Comments []*ReviewComment `protobuf:"bytes,1,rep,name=comments,proto3" json:"comments,omitempty"`
	// The token of the next page; empty at the last page. Opaque and untrusted.
	NextPageToken string `protobuf:"bytes,2,opt,name=next_page_token,json=nextPageToken,proto3" json:"next_page_token,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *ListReviewCommentsResponse) Reset() {
	*x = ListReviewCommentsResponse{}
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[32]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ListReviewCommentsResponse) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ListReviewCommentsResponse) ProtoMessage() {}

func (x *ListReviewCommentsResponse) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[32]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use ListReviewCommentsResponse.ProtoReflect.Descriptor instead.
func (*ListReviewCommentsResponse) Descriptor() ([]byte, []int) {
	return file_numinance_ports_scm_v1_scm_proto_rawDescGZIP(), []int{32}
}

func (x *ListReviewCommentsResponse) GetComments() []*ReviewComment {
	if x != nil {
		return x.Comments
	}
	return nil
}

func (x *ListReviewCommentsResponse) GetNextPageToken() string {
	if x != nil {
		return x.NextPageToken
	}
	return ""
}

// ReplyToReviewCommentRequest is one reply in a review thread.
type ReplyToReviewCommentRequest struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// Required, as in GetRepositoryRequest. Marked as the resource of the call.
	Repository string `protobuf:"bytes,1,opt,name=repository,proto3" json:"repository,omitempty"`
	// Required: the pull request's number.
	Number uint64 `protobuf:"varint,2,opt,name=number,proto3" json:"number,omitempty"`
	// Required: the comment_id of the review comment to reply to.
	CommentId string `protobuf:"bytes,3,opt,name=comment_id,json=commentId,proto3" json:"comment_id,omitempty"`
	// Required: 1 to 16384 bytes of printable characters, U+0009 and U+000A. The Engine composes it and labels any untrusted quotation; never an instruction.
	Body          string `protobuf:"bytes,4,opt,name=body,proto3" json:"body,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *ReplyToReviewCommentRequest) Reset() {
	*x = ReplyToReviewCommentRequest{}
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[33]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ReplyToReviewCommentRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ReplyToReviewCommentRequest) ProtoMessage() {}

func (x *ReplyToReviewCommentRequest) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[33]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use ReplyToReviewCommentRequest.ProtoReflect.Descriptor instead.
func (*ReplyToReviewCommentRequest) Descriptor() ([]byte, []int) {
	return file_numinance_ports_scm_v1_scm_proto_rawDescGZIP(), []int{33}
}

func (x *ReplyToReviewCommentRequest) GetRepository() string {
	if x != nil {
		return x.Repository
	}
	return ""
}

func (x *ReplyToReviewCommentRequest) GetNumber() uint64 {
	if x != nil {
		return x.Number
	}
	return 0
}

func (x *ReplyToReviewCommentRequest) GetCommentId() string {
	if x != nil {
		return x.CommentId
	}
	return ""
}

func (x *ReplyToReviewCommentRequest) GetBody() string {
	if x != nil {
		return x.Body
	}
	return ""
}

// ReplyToReviewCommentResponse names the reply.
type ReplyToReviewCommentResponse struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// The host's id of the reply, at most 128 printable bytes; opaque.
	CommentId     string `protobuf:"bytes,1,opt,name=comment_id,json=commentId,proto3" json:"comment_id,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *ReplyToReviewCommentResponse) Reset() {
	*x = ReplyToReviewCommentResponse{}
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[34]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ReplyToReviewCommentResponse) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ReplyToReviewCommentResponse) ProtoMessage() {}

func (x *ReplyToReviewCommentResponse) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[34]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use ReplyToReviewCommentResponse.ProtoReflect.Descriptor instead.
func (*ReplyToReviewCommentResponse) Descriptor() ([]byte, []int) {
	return file_numinance_ports_scm_v1_scm_proto_rawDescGZIP(), []int{34}
}

func (x *ReplyToReviewCommentResponse) GetCommentId() string {
	if x != nil {
		return x.CommentId
	}
	return ""
}

// ListCheckRunsRequest asks for one page of the check runs of a commit.
type ListCheckRunsRequest struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// Required, as in GetRepositoryRequest. Marked as the resource of the call.
	Repository string `protobuf:"bytes,1,opt,name=repository,proto3" json:"repository,omitempty"`
	// Required: a full commit id.
	Revision string `protobuf:"bytes,2,opt,name=revision,proto3" json:"revision,omitempty"`
	// Required, 1 to 100: the most check runs to return.
	PageSize uint32 `protobuf:"varint,3,opt,name=page_size,json=pageSize,proto3" json:"page_size,omitempty"`
	// The token a previous answer returned, at most 1024 printable bytes; empty for the first page.
	PageToken     string `protobuf:"bytes,4,opt,name=page_token,json=pageToken,proto3" json:"page_token,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *ListCheckRunsRequest) Reset() {
	*x = ListCheckRunsRequest{}
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[35]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ListCheckRunsRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ListCheckRunsRequest) ProtoMessage() {}

func (x *ListCheckRunsRequest) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[35]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use ListCheckRunsRequest.ProtoReflect.Descriptor instead.
func (*ListCheckRunsRequest) Descriptor() ([]byte, []int) {
	return file_numinance_ports_scm_v1_scm_proto_rawDescGZIP(), []int{35}
}

func (x *ListCheckRunsRequest) GetRepository() string {
	if x != nil {
		return x.Repository
	}
	return ""
}

func (x *ListCheckRunsRequest) GetRevision() string {
	if x != nil {
		return x.Revision
	}
	return ""
}

func (x *ListCheckRunsRequest) GetPageSize() uint32 {
	if x != nil {
		return x.PageSize
	}
	return 0
}

func (x *ListCheckRunsRequest) GetPageToken() string {
	if x != nil {
		return x.PageToken
	}
	return ""
}

// ListCheckRunsResponse is one page of check runs.
type ListCheckRunsResponse struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// At most page_size check runs, each with check_run_id set.
	CheckRuns []*CheckRun `protobuf:"bytes,1,rep,name=check_runs,json=checkRuns,proto3" json:"check_runs,omitempty"`
	// The token of the next page; empty at the last page. Opaque and untrusted.
	NextPageToken string `protobuf:"bytes,2,opt,name=next_page_token,json=nextPageToken,proto3" json:"next_page_token,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *ListCheckRunsResponse) Reset() {
	*x = ListCheckRunsResponse{}
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[36]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ListCheckRunsResponse) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ListCheckRunsResponse) ProtoMessage() {}

func (x *ListCheckRunsResponse) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[36]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use ListCheckRunsResponse.ProtoReflect.Descriptor instead.
func (*ListCheckRunsResponse) Descriptor() ([]byte, []int) {
	return file_numinance_ports_scm_v1_scm_proto_rawDescGZIP(), []int{36}
}

func (x *ListCheckRunsResponse) GetCheckRuns() []*CheckRun {
	if x != nil {
		return x.CheckRuns
	}
	return nil
}

func (x *ListCheckRunsResponse) GetNextPageToken() string {
	if x != nil {
		return x.NextPageToken
	}
	return ""
}

// GetMergeabilityRequest names a pull request.
type GetMergeabilityRequest struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// Required, as in GetRepositoryRequest. Marked as the resource of the call.
	Repository string `protobuf:"bytes,1,opt,name=repository,proto3" json:"repository,omitempty"`
	// Required: the pull request's number.
	Number        uint64 `protobuf:"varint,2,opt,name=number,proto3" json:"number,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *GetMergeabilityRequest) Reset() {
	*x = GetMergeabilityRequest{}
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[37]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *GetMergeabilityRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*GetMergeabilityRequest) ProtoMessage() {}

func (x *GetMergeabilityRequest) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[37]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use GetMergeabilityRequest.ProtoReflect.Descriptor instead.
func (*GetMergeabilityRequest) Descriptor() ([]byte, []int) {
	return file_numinance_ports_scm_v1_scm_proto_rawDescGZIP(), []int{37}
}

func (x *GetMergeabilityRequest) GetRepository() string {
	if x != nil {
		return x.Repository
	}
	return ""
}

func (x *GetMergeabilityRequest) GetNumber() uint64 {
	if x != nil {
		return x.Number
	}
	return 0
}

// GetMergeabilityResponse is the merge readiness of a pull request; every field is the host's claim.
type GetMergeabilityResponse struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// Whether the host can merge it now.
	Mergeability Mergeability `protobuf:"varint,1,opt,name=mergeability,proto3,enum=numinance.ports.scm.v1.Mergeability" json:"mergeability,omitempty"`
	// The full commit id of the head now.
	HeadRevision string `protobuf:"bytes,2,opt,name=head_revision,json=headRevision,proto3" json:"head_revision,omitempty"`
	// The full commit id the base branch points to now.
	BaseRevision string `protobuf:"bytes,3,opt,name=base_revision,json=baseRevision,proto3" json:"base_revision,omitempty"`
	// True when the head contains base_revision, so the branch is not stale.
	UpToDate      bool `protobuf:"varint,4,opt,name=up_to_date,json=upToDate,proto3" json:"up_to_date,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *GetMergeabilityResponse) Reset() {
	*x = GetMergeabilityResponse{}
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[38]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *GetMergeabilityResponse) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*GetMergeabilityResponse) ProtoMessage() {}

func (x *GetMergeabilityResponse) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[38]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use GetMergeabilityResponse.ProtoReflect.Descriptor instead.
func (*GetMergeabilityResponse) Descriptor() ([]byte, []int) {
	return file_numinance_ports_scm_v1_scm_proto_rawDescGZIP(), []int{38}
}

func (x *GetMergeabilityResponse) GetMergeability() Mergeability {
	if x != nil {
		return x.Mergeability
	}
	return Mergeability_MERGEABILITY_UNSPECIFIED
}

func (x *GetMergeabilityResponse) GetHeadRevision() string {
	if x != nil {
		return x.HeadRevision
	}
	return ""
}

func (x *GetMergeabilityResponse) GetBaseRevision() string {
	if x != nil {
		return x.BaseRevision
	}
	return ""
}

func (x *GetMergeabilityResponse) GetUpToDate() bool {
	if x != nil {
		return x.UpToDate
	}
	return false
}

// UpdateBranchRequest names the pull request, its verified head and the method.
type UpdateBranchRequest struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// Required, as in GetRepositoryRequest. Marked as the resource of the call.
	Repository string `protobuf:"bytes,1,opt,name=repository,proto3" json:"repository,omitempty"`
	// Required: the pull request's number.
	Number uint64 `protobuf:"varint,2,opt,name=number,proto3" json:"number,omitempty"`
	// Required: the full commit id of the head the caller verified; a moved head is FAILED_PRECONDITION.
	ExpectedHeadRevision string `protobuf:"bytes,3,opt,name=expected_head_revision,json=expectedHeadRevision,proto3" json:"expected_head_revision,omitempty"`
	// Required: merge or rebase.
	Method        UpdateBranchMethod `protobuf:"varint,4,opt,name=method,proto3,enum=numinance.ports.scm.v1.UpdateBranchMethod" json:"method,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *UpdateBranchRequest) Reset() {
	*x = UpdateBranchRequest{}
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[39]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *UpdateBranchRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*UpdateBranchRequest) ProtoMessage() {}

func (x *UpdateBranchRequest) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[39]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use UpdateBranchRequest.ProtoReflect.Descriptor instead.
func (*UpdateBranchRequest) Descriptor() ([]byte, []int) {
	return file_numinance_ports_scm_v1_scm_proto_rawDescGZIP(), []int{39}
}

func (x *UpdateBranchRequest) GetRepository() string {
	if x != nil {
		return x.Repository
	}
	return ""
}

func (x *UpdateBranchRequest) GetNumber() uint64 {
	if x != nil {
		return x.Number
	}
	return 0
}

func (x *UpdateBranchRequest) GetExpectedHeadRevision() string {
	if x != nil {
		return x.ExpectedHeadRevision
	}
	return ""
}

func (x *UpdateBranchRequest) GetMethod() UpdateBranchMethod {
	if x != nil {
		return x.Method
	}
	return UpdateBranchMethod_UPDATE_BRANCH_METHOD_UNSPECIFIED
}

// UpdateBranchResponse is the head after the update.
type UpdateBranchResponse struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// The full commit id of the head branch after the call; equal to expected_head_revision when already_up_to_date is set.
	HeadRevision string `protobuf:"bytes,1,opt,name=head_revision,json=headRevision,proto3" json:"head_revision,omitempty"`
	// True when the head already contained the base head and nothing changed.
	AlreadyUpToDate bool `protobuf:"varint,2,opt,name=already_up_to_date,json=alreadyUpToDate,proto3" json:"already_up_to_date,omitempty"`
	unknownFields   protoimpl.UnknownFields
	sizeCache       protoimpl.SizeCache
}

func (x *UpdateBranchResponse) Reset() {
	*x = UpdateBranchResponse{}
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[40]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *UpdateBranchResponse) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*UpdateBranchResponse) ProtoMessage() {}

func (x *UpdateBranchResponse) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[40]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use UpdateBranchResponse.ProtoReflect.Descriptor instead.
func (*UpdateBranchResponse) Descriptor() ([]byte, []int) {
	return file_numinance_ports_scm_v1_scm_proto_rawDescGZIP(), []int{40}
}

func (x *UpdateBranchResponse) GetHeadRevision() string {
	if x != nil {
		return x.HeadRevision
	}
	return ""
}

func (x *UpdateBranchResponse) GetAlreadyUpToDate() bool {
	if x != nil {
		return x.AlreadyUpToDate
	}
	return false
}

// ListReviewsRequest asks for one page of the submitted reviews of a pull request.
type ListReviewsRequest struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// Required, as in GetRepositoryRequest. Marked as the resource of the call.
	Repository string `protobuf:"bytes,1,opt,name=repository,proto3" json:"repository,omitempty"`
	// Required: the pull request's number.
	Number uint64 `protobuf:"varint,2,opt,name=number,proto3" json:"number,omitempty"`
	// Required, 1 to 100: the most reviews to return.
	PageSize uint32 `protobuf:"varint,3,opt,name=page_size,json=pageSize,proto3" json:"page_size,omitempty"`
	// The token a previous answer returned, at most 1024 printable bytes; empty for the first page.
	PageToken     string `protobuf:"bytes,4,opt,name=page_token,json=pageToken,proto3" json:"page_token,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *ListReviewsRequest) Reset() {
	*x = ListReviewsRequest{}
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[41]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ListReviewsRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ListReviewsRequest) ProtoMessage() {}

func (x *ListReviewsRequest) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[41]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use ListReviewsRequest.ProtoReflect.Descriptor instead.
func (*ListReviewsRequest) Descriptor() ([]byte, []int) {
	return file_numinance_ports_scm_v1_scm_proto_rawDescGZIP(), []int{41}
}

func (x *ListReviewsRequest) GetRepository() string {
	if x != nil {
		return x.Repository
	}
	return ""
}

func (x *ListReviewsRequest) GetNumber() uint64 {
	if x != nil {
		return x.Number
	}
	return 0
}

func (x *ListReviewsRequest) GetPageSize() uint32 {
	if x != nil {
		return x.PageSize
	}
	return 0
}

func (x *ListReviewsRequest) GetPageToken() string {
	if x != nil {
		return x.PageToken
	}
	return ""
}

// Reviewer is the account that submitted a review; every field is the host's claim and untrusted.
type Reviewer struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// The host's stable id of the account, 1 to 128 printable bytes, which never changes when the account is renamed; the only reviewer field an allow-list matches.
	Id string `protobuf:"bytes,1,opt,name=id,proto3" json:"id,omitempty"`
	// The account name on the host, 1 to 256 printable bytes; for people only, never matched.
	Login string `protobuf:"bytes,2,opt,name=login,proto3" json:"login,omitempty"`
	// Human or bot, as the host reports it.
	Kind          ReviewerKind `protobuf:"varint,3,opt,name=kind,proto3,enum=numinance.ports.scm.v1.ReviewerKind" json:"kind,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *Reviewer) Reset() {
	*x = Reviewer{}
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[42]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *Reviewer) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*Reviewer) ProtoMessage() {}

func (x *Reviewer) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[42]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use Reviewer.ProtoReflect.Descriptor instead.
func (*Reviewer) Descriptor() ([]byte, []int) {
	return file_numinance_ports_scm_v1_scm_proto_rawDescGZIP(), []int{42}
}

func (x *Reviewer) GetId() string {
	if x != nil {
		return x.Id
	}
	return ""
}

func (x *Reviewer) GetLogin() string {
	if x != nil {
		return x.Login
	}
	return ""
}

func (x *Reviewer) GetKind() ReviewerKind {
	if x != nil {
		return x.Kind
	}
	return ReviewerKind_REVIEWER_KIND_UNSPECIFIED
}

// Review is one submitted review as the host reports it; every field is the host's claim and untrusted. The review's text is not carried: the review comments are read by ListReviewComments.
type Review struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// The host's id of the review, 1 to 128 printable bytes; opaque.
	ReviewId string `protobuf:"bytes,1,opt,name=review_id,json=reviewId,proto3" json:"review_id,omitempty"`
	// The account that submitted it.
	Reviewer *Reviewer `protobuf:"bytes,2,opt,name=reviewer,proto3" json:"reviewer,omitempty"`
	// The review's state now.
	State ReviewState `protobuf:"varint,3,opt,name=state,proto3,enum=numinance.ports.scm.v1.ReviewState" json:"state,omitempty"`
	// The full commit id the review was of; empty when the host does not report one, and then it approves no particular head.
	Revision string `protobuf:"bytes,4,opt,name=revision,proto3" json:"revision,omitempty"`
	// When the review was submitted.
	SubmittedAt   *timestamppb.Timestamp `protobuf:"bytes,5,opt,name=submitted_at,json=submittedAt,proto3" json:"submitted_at,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *Review) Reset() {
	*x = Review{}
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[43]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *Review) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*Review) ProtoMessage() {}

func (x *Review) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[43]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use Review.ProtoReflect.Descriptor instead.
func (*Review) Descriptor() ([]byte, []int) {
	return file_numinance_ports_scm_v1_scm_proto_rawDescGZIP(), []int{43}
}

func (x *Review) GetReviewId() string {
	if x != nil {
		return x.ReviewId
	}
	return ""
}

func (x *Review) GetReviewer() *Reviewer {
	if x != nil {
		return x.Reviewer
	}
	return nil
}

func (x *Review) GetState() ReviewState {
	if x != nil {
		return x.State
	}
	return ReviewState_REVIEW_STATE_UNSPECIFIED
}

func (x *Review) GetRevision() string {
	if x != nil {
		return x.Revision
	}
	return ""
}

func (x *Review) GetSubmittedAt() *timestamppb.Timestamp {
	if x != nil {
		return x.SubmittedAt
	}
	return nil
}

// ListReviewsResponse is one page of reviews.
type ListReviewsResponse struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// At most page_size reviews.
	Reviews []*Review `protobuf:"bytes,1,rep,name=reviews,proto3" json:"reviews,omitempty"`
	// The token of the next page; empty at the last page. Opaque and untrusted.
	NextPageToken string `protobuf:"bytes,2,opt,name=next_page_token,json=nextPageToken,proto3" json:"next_page_token,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *ListReviewsResponse) Reset() {
	*x = ListReviewsResponse{}
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[44]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ListReviewsResponse) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ListReviewsResponse) ProtoMessage() {}

func (x *ListReviewsResponse) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[44]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use ListReviewsResponse.ProtoReflect.Descriptor instead.
func (*ListReviewsResponse) Descriptor() ([]byte, []int) {
	return file_numinance_ports_scm_v1_scm_proto_rawDescGZIP(), []int{44}
}

func (x *ListReviewsResponse) GetReviews() []*Review {
	if x != nil {
		return x.Reviews
	}
	return nil
}

func (x *ListReviewsResponse) GetNextPageToken() string {
	if x != nil {
		return x.NextPageToken
	}
	return ""
}

// ListChangedFilesRequest asks for one page of the files a pull request changes.
type ListChangedFilesRequest struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// Required, as in GetRepositoryRequest. Marked as the resource of the call.
	Repository string `protobuf:"bytes,1,opt,name=repository,proto3" json:"repository,omitempty"`
	// Required: the pull request's number.
	Number uint64 `protobuf:"varint,2,opt,name=number,proto3" json:"number,omitempty"`
	// Required, 1 to 100: the most files to return.
	PageSize uint32 `protobuf:"varint,3,opt,name=page_size,json=pageSize,proto3" json:"page_size,omitempty"`
	// The token a previous answer returned, at most 1024 printable bytes; empty for the first page.
	PageToken     string `protobuf:"bytes,4,opt,name=page_token,json=pageToken,proto3" json:"page_token,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *ListChangedFilesRequest) Reset() {
	*x = ListChangedFilesRequest{}
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[45]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ListChangedFilesRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ListChangedFilesRequest) ProtoMessage() {}

func (x *ListChangedFilesRequest) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[45]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use ListChangedFilesRequest.ProtoReflect.Descriptor instead.
func (*ListChangedFilesRequest) Descriptor() ([]byte, []int) {
	return file_numinance_ports_scm_v1_scm_proto_rawDescGZIP(), []int{45}
}

func (x *ListChangedFilesRequest) GetRepository() string {
	if x != nil {
		return x.Repository
	}
	return ""
}

func (x *ListChangedFilesRequest) GetNumber() uint64 {
	if x != nil {
		return x.Number
	}
	return 0
}

func (x *ListChangedFilesRequest) GetPageSize() uint32 {
	if x != nil {
		return x.PageSize
	}
	return 0
}

func (x *ListChangedFilesRequest) GetPageToken() string {
	if x != nil {
		return x.PageToken
	}
	return ""
}

// ChangedFile is one file a pull request changes; every field is the host's claim and untrusted.
type ChangedFile struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// The file's path after the change (for a removed file, the path it had), in the path grammar.
	Path string `protobuf:"bytes,1,opt,name=path,proto3" json:"path,omitempty"`
	// How the pull request changes it.
	ChangeKind FileChangeKind `protobuf:"varint,2,opt,name=change_kind,json=changeKind,proto3,enum=numinance.ports.scm.v1.FileChangeKind" json:"change_kind,omitempty"`
	// The path it had before, in the path grammar, for RENAMED and COPIED; empty otherwise.
	PreviousPath  string `protobuf:"bytes,3,opt,name=previous_path,json=previousPath,proto3" json:"previous_path,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *ChangedFile) Reset() {
	*x = ChangedFile{}
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[46]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ChangedFile) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ChangedFile) ProtoMessage() {}

func (x *ChangedFile) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[46]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use ChangedFile.ProtoReflect.Descriptor instead.
func (*ChangedFile) Descriptor() ([]byte, []int) {
	return file_numinance_ports_scm_v1_scm_proto_rawDescGZIP(), []int{46}
}

func (x *ChangedFile) GetPath() string {
	if x != nil {
		return x.Path
	}
	return ""
}

func (x *ChangedFile) GetChangeKind() FileChangeKind {
	if x != nil {
		return x.ChangeKind
	}
	return FileChangeKind_FILE_CHANGE_KIND_UNSPECIFIED
}

func (x *ChangedFile) GetPreviousPath() string {
	if x != nil {
		return x.PreviousPath
	}
	return ""
}

// ListChangedFilesResponse is one page of changed files and the head it was read at.
type ListChangedFilesResponse struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// At most page_size files.
	Files []*ChangedFile `protobuf:"bytes,1,rep,name=files,proto3" json:"files,omitempty"`
	// The full commit id of the pull request's head the page applies to: the head before and after the page was read.
	HeadRevision string `protobuf:"bytes,2,opt,name=head_revision,json=headRevision,proto3" json:"head_revision,omitempty"`
	// The token of the next page; empty at the last page. Opaque and untrusted.
	NextPageToken string `protobuf:"bytes,3,opt,name=next_page_token,json=nextPageToken,proto3" json:"next_page_token,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *ListChangedFilesResponse) Reset() {
	*x = ListChangedFilesResponse{}
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[47]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ListChangedFilesResponse) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ListChangedFilesResponse) ProtoMessage() {}

func (x *ListChangedFilesResponse) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_scm_v1_scm_proto_msgTypes[47]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use ListChangedFilesResponse.ProtoReflect.Descriptor instead.
func (*ListChangedFilesResponse) Descriptor() ([]byte, []int) {
	return file_numinance_ports_scm_v1_scm_proto_rawDescGZIP(), []int{47}
}

func (x *ListChangedFilesResponse) GetFiles() []*ChangedFile {
	if x != nil {
		return x.Files
	}
	return nil
}

func (x *ListChangedFilesResponse) GetHeadRevision() string {
	if x != nil {
		return x.HeadRevision
	}
	return ""
}

func (x *ListChangedFilesResponse) GetNextPageToken() string {
	if x != nil {
		return x.NextPageToken
	}
	return ""
}

var File_numinance_ports_scm_v1_scm_proto protoreflect.FileDescriptor

const file_numinance_ports_scm_v1_scm_proto_rawDesc = "" +
	"\n" +
	" numinance/ports/scm/v1/scm.proto\x12\x16numinance.ports.scm.v1\x1a\x1fgoogle/protobuf/timestamp.proto\x1a*numinance/annotations/v1/annotations.proto\"E\n" +
	"\x14GetRepositoryRequest\x12-\n" +
	"\n" +
	"repository\x18\x01 \x01(\tB\r\x92\xb5\x18\t\n" +
	"\x051.0.00\x01R\n" +
	"repository\"\xd8\x01\n" +
	"\x15GetRepositoryResponse\x122\n" +
	"\x0edefault_branch\x18\x01 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\rdefaultBranch\x12;\n" +
	"\x13default_branch_head\x18\x02 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\x11defaultBranchHead\x12%\n" +
	"\aprivate\x18\x03 \x01(\bB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\aprivate\x12'\n" +
	"\barchived\x18\x04 \x01(\bB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\barchived\"\xe2\x01\n" +
	"\x0eGetTreeRequest\x12-\n" +
	"\n" +
	"repository\x18\x01 \x01(\tB\r\x92\xb5\x18\t\n" +
	"\x051.0.00\x01R\n" +
	"repository\x12'\n" +
	"\brevision\x18\x02 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\brevision\x12\x1f\n" +
	"\x04path\x18\x03 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\x04path\x12)\n" +
	"\trecursive\x18\x04 \x01(\bB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\trecursive\x12,\n" +
	"\vmax_entries\x18\x05 \x01(\rB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\n" +
	"maxEntries\"\xa2\x01\n" +
	"\tTreeEntry\x12\x1f\n" +
	"\x04path\x18\x01 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\x04path\x12)\n" +
	"\tdirectory\x18\x02 \x01(\bB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\tdirectory\x12(\n" +
	"\tobject_id\x18\x03 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\bobjectId\x12\x1f\n" +
	"\x04size\x18\x04 \x01(\x04B\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\x04size\"\x86\x01\n" +
	"\x0fGetTreeResponse\x12H\n" +
	"\aentries\x18\x01 \x03(\v2!.numinance.ports.scm.v1.TreeEntryB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\aentries\x12)\n" +
	"\ttruncated\x18\x02 \x01(\bB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\ttruncated\"\xb3\x01\n" +
	"\x0eGetFileRequest\x12-\n" +
	"\n" +
	"repository\x18\x01 \x01(\tB\r\x92\xb5\x18\t\n" +
	"\x051.0.00\x01R\n" +
	"repository\x12'\n" +
	"\brevision\x18\x02 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\brevision\x12\x1f\n" +
	"\x04path\x18\x03 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\x04path\x12(\n" +
	"\tmax_bytes\x18\x04 \x01(\rB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\bmaxBytes\"\xae\x01\n" +
	"\x0fGetFileResponse\x12(\n" +
	"\tobject_id\x18\x01 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\bobjectId\x12\x1f\n" +
	"\x04size\x18\x02 \x01(\x04B\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\x04size\x12%\n" +
	"\acontent\x18\x03 \x01(\fB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\acontent\x12)\n" +
	"\ttruncated\x18\x04 \x01(\bB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\ttruncated\"\x9a\x01\n" +
	"\x13ListBranchesRequest\x12-\n" +
	"\n" +
	"repository\x18\x01 \x01(\tB\r\x92\xb5\x18\t\n" +
	"\x051.0.00\x01R\n" +
	"repository\x12(\n" +
	"\tpage_size\x18\x02 \x01(\rB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\bpageSize\x12*\n" +
	"\n" +
	"page_token\x18\x03 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\tpageToken\"[\n" +
	"\x06Branch\x12\x1f\n" +
	"\x04name\x18\x01 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\x04name\x120\n" +
	"\rhead_revision\x18\x02 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\fheadRevision\"\x94\x01\n" +
	"\x14ListBranchesResponse\x12G\n" +
	"\bbranches\x18\x01 \x03(\v2\x1e.numinance.ports.scm.v1.BranchB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\bbranches\x123\n" +
	"\x0fnext_page_token\x18\x02 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\rnextPageToken\"\x97\x01\n" +
	"\x13CreateBranchRequest\x12-\n" +
	"\n" +
	"repository\x18\x01 \x01(\tB\r\x92\xb5\x18\t\n" +
	"\x051.0.00\x01R\n" +
	"repository\x12\x1f\n" +
	"\x04name\x18\x02 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\x04name\x120\n" +
	"\rfrom_revision\x18\x03 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\ffromRevision\"[\n" +
	"\x14CreateBranchResponse\x12C\n" +
	"\x06branch\x18\x01 \x01(\v2\x1e.numinance.ports.scm.v1.BranchB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\x06branch\"p\n" +
	"\x1aGetBranchProtectionRequest\x12-\n" +
	"\n" +
	"repository\x18\x01 \x01(\tB\r\x92\xb5\x18\t\n" +
	"\x051.0.00\x01R\n" +
	"repository\x12#\n" +
	"\x06branch\x18\x02 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\x06branch\"\xa1\x02\n" +
	"\x1bGetBranchProtectionResponse\x12)\n" +
	"\tprotected\x18\x01 \x01(\bB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\tprotected\x126\n" +
	"\x10required_reviews\x18\x02 \x01(\rB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\x0frequiredReviews\x124\n" +
	"\x0frequired_checks\x18\x03 \x03(\tB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\x0erequiredChecks\x122\n" +
	"\x0eenforce_admins\x18\x04 \x01(\bB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\renforceAdmins\x125\n" +
	"\x10allow_force_push\x18\x05 \x01(\bB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\x0eallowForcePush\"\xbc\x02\n" +
	"\x16OpenPullRequestRequest\x12-\n" +
	"\n" +
	"repository\x18\x01 \x01(\tB\r\x92\xb5\x18\t\n" +
	"\x051.0.00\x01R\n" +
	"repository\x12,\n" +
	"\vhead_branch\x18\x02 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\n" +
	"headBranch\x120\n" +
	"\rhead_revision\x18\x03 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\fheadRevision\x12,\n" +
	"\vbase_branch\x18\x04 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\n" +
	"baseBranch\x12!\n" +
	"\x05title\x18\x05 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\x05title\x12\x1f\n" +
	"\x04body\x18\x06 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\x04body\x12!\n" +
	"\x05draft\x18\a \x01(\bB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\x05draft\"\xcf\x02\n" +
	"\vPullRequest\x12#\n" +
	"\x06number\x18\x01 \x01(\x04B\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\x06number\x12K\n" +
	"\x05state\x18\x02 \x01(\x0e2(.numinance.ports.scm.v1.PullRequestStateB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\x05state\x12,\n" +
	"\vhead_branch\x18\x03 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\n" +
	"headBranch\x120\n" +
	"\rhead_revision\x18\x04 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\fheadRevision\x12,\n" +
	"\vbase_branch\x18\x05 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\n" +
	"baseBranch\x12\x1d\n" +
	"\x03url\x18\x06 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\x03url\x12!\n" +
	"\x05draft\x18\a \x01(\bB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\x05draft\"\x97\x01\n" +
	"\x17OpenPullRequestResponse\x12S\n" +
	"\fpull_request\x18\x01 \x01(\v2#.numinance.ports.scm.v1.PullRequestB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\vpullRequest\x12'\n" +
	"\bexisting\x18\x02 \x01(\bB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\bexisting\"\xff\x01\n" +
	"\x18UpdatePullRequestRequest\x12-\n" +
	"\n" +
	"repository\x18\x01 \x01(\tB\r\x92\xb5\x18\t\n" +
	"\x051.0.00\x01R\n" +
	"repository\x12#\n" +
	"\x06number\x18\x02 \x01(\x04B\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\x06number\x12!\n" +
	"\x05title\x18\x03 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\x05title\x12\x1f\n" +
	"\x04body\x18\x04 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\x04body\x12K\n" +
	"\x05state\x18\x05 \x01(\x0e2(.numinance.ports.scm.v1.PullRequestStateB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\x05state\"p\n" +
	"\x19UpdatePullRequestResponse\x12S\n" +
	"\fpull_request\x18\x01 \x01(\v2#.numinance.ports.scm.v1.PullRequestB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\vpullRequest\"\x92\x01\n" +
	"\x1bCommentOnPullRequestRequest\x12-\n" +
	"\n" +
	"repository\x18\x01 \x01(\tB\r\x92\xb5\x18\t\n" +
	"\x051.0.00\x01R\n" +
	"repository\x12#\n" +
	"\x06number\x18\x02 \x01(\x04B\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\x06number\x12\x1f\n" +
	"\x04body\x18\x03 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\x04body\"J\n" +
	"\x1cCommentOnPullRequestResponse\x12*\n" +
	"\n" +
	"comment_id\x18\x01 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\tcommentId\"q\n" +
	"\x1bGetPullRequestStatusRequest\x12-\n" +
	"\n" +
	"repository\x18\x01 \x01(\tB\r\x92\xb5\x18\t\n" +
	"\x051.0.00\x01R\n" +
	"repository\x12#\n" +
	"\x06number\x18\x02 \x01(\x04B\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\x06number\"\x99\x03\n" +
	"\bCheckRun\x12\x1f\n" +
	"\x04name\x18\x01 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\x04name\x12T\n" +
	"\n" +
	"conclusion\x18\x02 \x01(\x0e2'.numinance.ports.scm.v1.CheckConclusionB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\n" +
	"conclusion\x12-\n" +
	"\fcheck_run_id\x18\x03 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\n" +
	"checkRunId\x12F\n" +
	"\n" +
	"started_at\x18\x04 \x01(\v2\x1a.google.protobuf.TimestampB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\tstartedAt\x12J\n" +
	"\fcompleted_at\x18\x05 \x01(\v2\x1a.google.protobuf.TimestampB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\vcompletedAt\x12%\n" +
	"\asummary\x18\x06 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\asummary\x12,\n" +
	"\vdetails_url\x18\a \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\n" +
	"detailsUrl\"\xaa\x03\n" +
	"\x1cGetPullRequestStatusResponse\x12S\n" +
	"\fpull_request\x18\x01 \x01(\v2#.numinance.ports.scm.v1.PullRequestB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\vpullRequest\x12U\n" +
	"\fmergeability\x18\x02 \x01(\x0e2$.numinance.ports.scm.v1.MergeabilityB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\fmergeability\x12E\n" +
	"\x06checks\x18\x03 \x03(\v2 .numinance.ports.scm.v1.CheckRunB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\x06checks\x12)\n" +
	"\tapprovals\x18\x04 \x01(\rB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\tapprovals\x128\n" +
	"\x11changes_requested\x18\x05 \x01(\bB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\x10changesRequested\x122\n" +
	"\x0emerge_revision\x18\x06 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\rmergeRevision\"\xef\x01\n" +
	"\x17MergePullRequestRequest\x12-\n" +
	"\n" +
	"repository\x18\x01 \x01(\tB\r\x92\xb5\x18\t\n" +
	"\x051.0.00\x01R\n" +
	"repository\x12#\n" +
	"\x06number\x18\x02 \x01(\x04B\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\x06number\x12A\n" +
	"\x16expected_head_revision\x18\x03 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\x14expectedHeadRevision\x12=\n" +
	"\x14expected_base_branch\x18\x04 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\x12expectedBaseBranch\"\xfa\x01\n" +
	"\x18MergePullRequestResponse\x122\n" +
	"\x0emerge_revision\x18\x01 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\rmergeRevision\x122\n" +
	"\x0ealready_merged\x18\x02 \x01(\bB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\ralreadyMerged\x12D\n" +
	"\tmerged_at\x18\x03 \x01(\v2\x1a.google.protobuf.TimestampB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\bmergedAt\x120\n" +
	"\rhead_revision\x18\x04 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\fheadRevision\"\x93\x01\n" +
	"\x11SearchCodeRequest\x12-\n" +
	"\n" +
	"repository\x18\x01 \x01(\tB\r\x92\xb5\x18\t\n" +
	"\x051.0.00\x01R\n" +
	"repository\x12!\n" +
	"\x05query\x18\x02 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\x05query\x12,\n" +
	"\vmax_results\x18\x03 \x01(\rB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\n" +
	"maxResults\"7\n" +
	"\x12SearchCodeResponse\x12!\n" +
	"\x05paths\x18\x01 \x03(\tB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\x05paths\"\xb2\x01\n" +
	"\x19MarkReadyForReviewRequest\x12-\n" +
	"\n" +
	"repository\x18\x01 \x01(\tB\r\x92\xb5\x18\t\n" +
	"\x051.3.00\x01R\n" +
	"repository\x12#\n" +
	"\x06number\x18\x02 \x01(\x04B\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\x06number\x12A\n" +
	"\x16expected_head_revision\x18\x03 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\x14expectedHeadRevision\"\xa3\x01\n" +
	"\x1aMarkReadyForReviewResponse\x12S\n" +
	"\fpull_request\x18\x01 \x01(\v2#.numinance.ports.scm.v1.PullRequestB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\vpullRequest\x120\n" +
	"\ralready_ready\x18\x02 \x01(\bB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\falreadyReady\"\x84\x02\n" +
	"\x19ListReviewCommentsRequest\x12-\n" +
	"\n" +
	"repository\x18\x01 \x01(\tB\r\x92\xb5\x18\t\n" +
	"\x051.3.00\x01R\n" +
	"repository\x12#\n" +
	"\x06number\x18\x02 \x01(\x04B\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\x06number\x12=\n" +
	"\x05since\x18\x03 \x01(\v2\x1a.google.protobuf.TimestampB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\x05since\x12(\n" +
	"\tpage_size\x18\x04 \x01(\rB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\bpageSize\x12*\n" +
	"\n" +
	"page_token\x18\x05 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\tpageToken\"\x91\x04\n" +
	"\rReviewComment\x12*\n" +
	"\n" +
	"comment_id\x18\x01 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\tcommentId\x12(\n" +
	"\tauthor_id\x18\x02 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\bauthorId\x120\n" +
	"\fauthor_login\x18\x03 \x01(\tB\r\x92\xb5\x18\t\n" +
	"\x051.3.0 \x01R\vauthorLogin\x12/\n" +
	"\rauthor_is_bot\x18\x04 \x01(\bB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\vauthorIsBot\x12\x1f\n" +
	"\x04body\x18\x05 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\x04body\x12\x1f\n" +
	"\x04path\x18\x06 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\x04path\x12\x1f\n" +
	"\x04line\x18\a \x01(\rB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\x04line\x12'\n" +
	"\brevision\x18\b \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\brevision\x12+\n" +
	"\vin_reply_to\x18\t \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\tinReplyTo\x12F\n" +
	"\n" +
	"created_at\x18\n" +
	" \x01(\v2\x1a.google.protobuf.TimestampB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\tcreatedAt\x12F\n" +
	"\n" +
	"updated_at\x18\v \x01(\v2\x1a.google.protobuf.TimestampB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\tupdatedAt\"\xa1\x01\n" +
	"\x1aListReviewCommentsResponse\x12N\n" +
	"\bcomments\x18\x01 \x03(\v2%.numinance.ports.scm.v1.ReviewCommentB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\bcomments\x123\n" +
	"\x0fnext_page_token\x18\x02 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\rnextPageToken\"\xbe\x01\n" +
	"\x1bReplyToReviewCommentRequest\x12-\n" +
	"\n" +
	"repository\x18\x01 \x01(\tB\r\x92\xb5\x18\t\n" +
	"\x051.3.00\x01R\n" +
	"repository\x12#\n" +
	"\x06number\x18\x02 \x01(\x04B\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\x06number\x12*\n" +
	"\n" +
	"comment_id\x18\x03 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\tcommentId\x12\x1f\n" +
	"\x04body\x18\x04 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\x04body\"J\n" +
	"\x1cReplyToReviewCommentResponse\x12*\n" +
	"\n" +
	"comment_id\x18\x01 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\tcommentId\"\xc4\x01\n" +
	"\x14ListCheckRunsRequest\x12-\n" +
	"\n" +
	"repository\x18\x01 \x01(\tB\r\x92\xb5\x18\t\n" +
	"\x051.3.00\x01R\n" +
	"repository\x12'\n" +
	"\brevision\x18\x02 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\brevision\x12(\n" +
	"\tpage_size\x18\x03 \x01(\rB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\bpageSize\x12*\n" +
	"\n" +
	"page_token\x18\x04 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\tpageToken\"\x9a\x01\n" +
	"\x15ListCheckRunsResponse\x12L\n" +
	"\n" +
	"check_runs\x18\x01 \x03(\v2 .numinance.ports.scm.v1.CheckRunB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\tcheckRuns\x123\n" +
	"\x0fnext_page_token\x18\x02 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\rnextPageToken\"l\n" +
	"\x16GetMergeabilityRequest\x12-\n" +
	"\n" +
	"repository\x18\x01 \x01(\tB\r\x92\xb5\x18\t\n" +
	"\x051.3.00\x01R\n" +
	"repository\x12#\n" +
	"\x06number\x18\x02 \x01(\x04B\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\x06number\"\xff\x01\n" +
	"\x17GetMergeabilityResponse\x12U\n" +
	"\fmergeability\x18\x01 \x01(\x0e2$.numinance.ports.scm.v1.MergeabilityB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\fmergeability\x120\n" +
	"\rhead_revision\x18\x02 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\fheadRevision\x120\n" +
	"\rbase_revision\x18\x03 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\fbaseRevision\x12)\n" +
	"\n" +
	"up_to_date\x18\x04 \x01(\bB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\bupToDate\"\xfd\x01\n" +
	"\x13UpdateBranchRequest\x12-\n" +
	"\n" +
	"repository\x18\x01 \x01(\tB\r\x92\xb5\x18\t\n" +
	"\x051.3.00\x01R\n" +
	"repository\x12#\n" +
	"\x06number\x18\x02 \x01(\x04B\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\x06number\x12A\n" +
	"\x16expected_head_revision\x18\x03 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\x14expectedHeadRevision\x12O\n" +
	"\x06method\x18\x04 \x01(\x0e2*.numinance.ports.scm.v1.UpdateBranchMethodB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\x06method\"\x82\x01\n" +
	"\x14UpdateBranchResponse\x120\n" +
	"\rhead_revision\x18\x01 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\fheadRevision\x128\n" +
	"\x12already_up_to_date\x18\x02 \x01(\bB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\x0falreadyUpToDate\"\xbe\x01\n" +
	"\x12ListReviewsRequest\x12-\n" +
	"\n" +
	"repository\x18\x01 \x01(\tB\r\x92\xb5\x18\t\n" +
	"\x051.3.00\x01R\n" +
	"repository\x12#\n" +
	"\x06number\x18\x02 \x01(\x04B\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\x06number\x12(\n" +
	"\tpage_size\x18\x03 \x01(\rB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\bpageSize\x12*\n" +
	"\n" +
	"page_token\x18\x04 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\tpageToken\"\x93\x01\n" +
	"\bReviewer\x12\x1b\n" +
	"\x02id\x18\x01 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\x02id\x12#\n" +
	"\x05login\x18\x02 \x01(\tB\r\x92\xb5\x18\t\n" +
	"\x051.3.0 \x01R\x05login\x12E\n" +
	"\x04kind\x18\x03 \x01(\x0e2$.numinance.ports.scm.v1.ReviewerKindB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\x04kind\"\xba\x02\n" +
	"\x06Review\x12(\n" +
	"\treview_id\x18\x01 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\breviewId\x12I\n" +
	"\breviewer\x18\x02 \x01(\v2 .numinance.ports.scm.v1.ReviewerB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\breviewer\x12F\n" +
	"\x05state\x18\x03 \x01(\x0e2#.numinance.ports.scm.v1.ReviewStateB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\x05state\x12'\n" +
	"\brevision\x18\x04 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\brevision\x12J\n" +
	"\fsubmitted_at\x18\x05 \x01(\v2\x1a.google.protobuf.TimestampB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\vsubmittedAt\"\x91\x01\n" +
	"\x13ListReviewsResponse\x12E\n" +
	"\areviews\x18\x01 \x03(\v2\x1e.numinance.ports.scm.v1.ReviewB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\areviews\x123\n" +
	"\x0fnext_page_token\x18\x02 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\rnextPageToken\"\xc3\x01\n" +
	"\x17ListChangedFilesRequest\x12-\n" +
	"\n" +
	"repository\x18\x01 \x01(\tB\r\x92\xb5\x18\t\n" +
	"\x051.3.00\x01R\n" +
	"repository\x12#\n" +
	"\x06number\x18\x02 \x01(\x04B\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\x06number\x12(\n" +
	"\tpage_size\x18\x03 \x01(\rB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\bpageSize\x12*\n" +
	"\n" +
	"page_token\x18\x04 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\tpageToken\"\xb6\x01\n" +
	"\vChangedFile\x12\x1f\n" +
	"\x04path\x18\x01 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\x04path\x12T\n" +
	"\vchange_kind\x18\x02 \x01(\x0e2&.numinance.ports.scm.v1.FileChangeKindB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\n" +
	"changeKind\x120\n" +
	"\rprevious_path\x18\x03 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\fpreviousPath\"\xc9\x01\n" +
	"\x18ListChangedFilesResponse\x12F\n" +
	"\x05files\x18\x01 \x03(\v2#.numinance.ports.scm.v1.ChangedFileB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\x05files\x120\n" +
	"\rhead_revision\x18\x02 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\fheadRevision\x123\n" +
	"\x0fnext_page_token\x18\x03 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\rnextPageToken*\x91\x01\n" +
	"\x10PullRequestState\x12\"\n" +
	"\x1ePULL_REQUEST_STATE_UNSPECIFIED\x10\x00\x12\x1b\n" +
	"\x17PULL_REQUEST_STATE_OPEN\x10\x01\x12\x1d\n" +
	"\x19PULL_REQUEST_STATE_CLOSED\x10\x02\x12\x1d\n" +
	"\x19PULL_REQUEST_STATE_MERGED\x10\x03*\x80\x01\n" +
	"\fMergeability\x12\x1c\n" +
	"\x18MERGEABILITY_UNSPECIFIED\x10\x00\x12\x1a\n" +
	"\x16MERGEABILITY_MERGEABLE\x10\x01\x12\x1c\n" +
	"\x18MERGEABILITY_CONFLICTING\x10\x02\x12\x18\n" +
	"\x14MERGEABILITY_UNKNOWN\x10\x03*{\n" +
	"\x12UpdateBranchMethod\x12$\n" +
	" UPDATE_BRANCH_METHOD_UNSPECIFIED\x10\x00\x12\x1e\n" +
	"\x1aUPDATE_BRANCH_METHOD_MERGE\x10\x01\x12\x1f\n" +
	"\x1bUPDATE_BRANCH_METHOD_REBASE\x10\x02*\xa2\x01\n" +
	"\vReviewState\x12\x1c\n" +
	"\x18REVIEW_STATE_UNSPECIFIED\x10\x00\x12\x19\n" +
	"\x15REVIEW_STATE_APPROVED\x10\x01\x12\"\n" +
	"\x1eREVIEW_STATE_CHANGES_REQUESTED\x10\x02\x12\x1a\n" +
	"\x16REVIEW_STATE_COMMENTED\x10\x03\x12\x1a\n" +
	"\x16REVIEW_STATE_DISMISSED\x10\x04*]\n" +
	"\fReviewerKind\x12\x1d\n" +
	"\x19REVIEWER_KIND_UNSPECIFIED\x10\x00\x12\x17\n" +
	"\x13REVIEWER_KIND_HUMAN\x10\x01\x12\x15\n" +
	"\x11REVIEWER_KIND_BOT\x10\x02*\xc6\x01\n" +
	"\x0eFileChangeKind\x12 \n" +
	"\x1cFILE_CHANGE_KIND_UNSPECIFIED\x10\x00\x12\x1a\n" +
	"\x16FILE_CHANGE_KIND_ADDED\x10\x01\x12\x1d\n" +
	"\x19FILE_CHANGE_KIND_MODIFIED\x10\x02\x12\x1c\n" +
	"\x18FILE_CHANGE_KIND_REMOVED\x10\x03\x12\x1c\n" +
	"\x18FILE_CHANGE_KIND_RENAMED\x10\x04\x12\x1b\n" +
	"\x17FILE_CHANGE_KIND_COPIED\x10\x05*\xab\x01\n" +
	"\x0fCheckConclusion\x12 \n" +
	"\x1cCHECK_CONCLUSION_UNSPECIFIED\x10\x00\x12\x1c\n" +
	"\x18CHECK_CONCLUSION_PENDING\x10\x01\x12\x1c\n" +
	"\x18CHECK_CONCLUSION_SUCCESS\x10\x02\x12\x1c\n" +
	"\x18CHECK_CONCLUSION_FAILURE\x10\x03\x12\x1c\n" +
	"\x18CHECK_CONCLUSION_NEUTRAL\x10\x042\xf8\x1f\n" +
	"\n" +
	"ScmService\x12\xc8\x01\n" +
	"\rGetRepository\x12,.numinance.ports.scm.v1.GetRepositoryRequest\x1a-.numinance.ports.scm.v1.GetRepositoryResponse\"Z\x8a\xb5\x18V\b\x01\x10\x01\x18\x01B\x051.0.0JGReturns the default branch of a repository and the commit it points to.\x12\xac\x01\n" +
	"\aGetTree\x12&.numinance.ports.scm.v1.GetTreeRequest\x1a'.numinance.ports.scm.v1.GetTreeResponse\"P\x8a\xb5\x18L\b\x01\x10\x01\x18\x01B\x051.0.0J=Lists the entries of a directory of a repository at a commit.\x12\xab\x01\n" +
	"\aGetFile\x12&.numinance.ports.scm.v1.GetFileRequest\x1a'.numinance.ports.scm.v1.GetFileResponse\"O\x8a\xb5\x18K\b\x01\x10\x01\x18\x01B\x051.0.0J<Returns the content of one file of a repository at a commit.\x12\xa1\x01\n" +
	"\fListBranches\x12+.numinance.ports.scm.v1.ListBranchesRequest\x1a,.numinance.ports.scm.v1.ListBranchesResponse\"6\x8a\xb5\x182\b\x01\x10\x01\x18\x01B\x051.0.0J#Lists the branches of a repository.\x12\xb1\x01\n" +
	"\fCreateBranch\x12+.numinance.ports.scm.v1.CreateBranchRequest\x1a,.numinance.ports.scm.v1.CreateBranchResponse\"F\x8a\xb5\x18B\b\x02\x10\x01\x18\x01B\x051.0.0J3Creates a branch of a repository at a given commit.\x12\xcd\x01\n" +
	"\x13GetBranchProtection\x122.numinance.ports.scm.v1.GetBranchProtectionRequest\x1a3.numinance.ports.scm.v1.GetBranchProtectionResponse\"M\x8a\xb5\x18I\b\x01\x10\x01\x18\x01B\x051.0.0J:Reports the branch protection of a branch of a repository.\x12\xe4\x01\n" +
	"\x0fOpenPullRequest\x12..numinance.ports.scm.v1.OpenPullRequestRequest\x1a/.numinance.ports.scm.v1.OpenPullRequestResponse\"p\x8a\xb5\x18l\b\x03\x10\x01\x18\x01 \x01*\x1cScmService.UpdatePullRequest2\x06pr-refB\x051.0.0J5Opens a pull request for a verified candidate branch.\x12\xc5\x01\n" +
	"\x11UpdatePullRequest\x120.numinance.ports.scm.v1.UpdatePullRequestRequest\x1a1.numinance.ports.scm.v1.UpdatePullRequestResponse\"K\x8a\xb5\x18G\b\x02\x10\x01\x18\x01B\x051.0.0J8Edits the title or body of a pull request, or closes it.\x12\xb9\x01\n" +
	"\x14CommentOnPullRequest\x123.numinance.ports.scm.v1.CommentOnPullRequestRequest\x1a4.numinance.ports.scm.v1.CommentOnPullRequestResponse\"6\x8a\xb5\x182\b\x02\x10\x01\x18\x01B\x051.0.0J#Adds one comment to a pull request.\x12\xce\x01\n" +
	"\x14GetPullRequestStatus\x123.numinance.ports.scm.v1.GetPullRequestStatusRequest\x1a4.numinance.ports.scm.v1.GetPullRequestStatusResponse\"K\x8a\xb5\x18G\b\x01\x10\x01\x18\x01B\x051.0.0J8Returns the state, checks and reviews of a pull request.\x12\xe1\x01\n" +
	"\x10MergePullRequest\x12/.numinance.ports.scm.v1.MergePullRequestRequest\x1a0.numinance.ports.scm.v1.MergePullRequestResponse\"j\x8a\xb5\x18f\b\x05\x10\x01\x18\x01 \x01*\x1fScmService.CommentOnPullRequestB\x051.0.0J4Merges a verified pull request into its base branch.\x12\xb5\x01\n" +
	"\n" +
	"SearchCode\x12).numinance.ports.scm.v1.SearchCodeRequest\x1a*.numinance.ports.scm.v1.SearchCodeResponse\"P\x8a\xb5\x18L\b\x01\x10\x01\x18\x01B\x051.0.0J=Searches the code of a repository and returns matching paths.\x12\xd1\x01\n" +
	"\x12MarkReadyForReview\x121.numinance.ports.scm.v1.MarkReadyForReviewRequest\x1a2.numinance.ports.scm.v1.MarkReadyForReviewResponse\"T\x8a\xb5\x18P\b\x03\x10\x01\x18\x01 \x01B\x051.3.0J?Marks a draft pull request ready for review at a verified head.\x12\xd5\x01\n" +
	"\x12ListReviewComments\x121.numinance.ports.scm.v1.ListReviewCommentsRequest\x1a2.numinance.ports.scm.v1.ListReviewCommentsResponse\"X\x8a\xb5\x18T\b\x01\x10\x01\x18\x01B\x051.3.0JELists the review comments of a pull request, optionally since a time.\x12\xd4\x01\n" +
	"\x14ReplyToReviewComment\x123.numinance.ports.scm.v1.ReplyToReviewCommentRequest\x1a4.numinance.ports.scm.v1.ReplyToReviewCommentResponse\"Q\x8a\xb5\x18M\b\x02\x10\x01\x18\x01B\x051.3.0J>Replies in the thread of one review comment of a pull request.\x12\xb4\x01\n" +
	"\rListCheckRuns\x12,.numinance.ports.scm.v1.ListCheckRunsRequest\x1a-.numinance.ports.scm.v1.ListCheckRunsResponse\"F\x8a\xb5\x18B\b\x01\x10\x01\x18\x01B\x051.3.0J3Lists the check runs of one commit of a repository.\x12\xdf\x01\n" +
	"\x0fGetMergeability\x12..numinance.ports.scm.v1.GetMergeabilityRequest\x1a/.numinance.ports.scm.v1.GetMergeabilityResponse\"k\x8a\xb5\x18g\b\x01\x10\x01\x18\x01B\x051.3.0JXReports whether a pull request can be merged and whether it is up to date with its base.\x12\xdc\x01\n" +
	"\fUpdateBranch\x12+.numinance.ports.scm.v1.UpdateBranchRequest\x1a,.numinance.ports.scm.v1.UpdateBranchResponse\"q\x8a\xb5\x18m\b\x03\x10\x01\x18\x01B\x051.3.0J^Updates the head branch of a pull request with its base by merge or rebase at a verified head.\x12\xd4\x01\n" +
	"\vListReviews\x12*.numinance.ports.scm.v1.ListReviewsRequest\x1a+.numinance.ports.scm.v1.ListReviewsResponse\"l\x8a\xb5\x18h\b\x01\x10\x01\x18\x01B\x051.3.0JYLists the submitted reviews of a pull request: reviewer, state, reviewed commit and time.\x12\xef\x01\n" +
	"\x10ListChangedFiles\x12/.numinance.ports.scm.v1.ListChangedFilesRequest\x1a0.numinance.ports.scm.v1.ListChangedFilesResponse\"x\x8a\xb5\x18t\b\x01\x10\x01\x18\x01B\x051.3.0JeLists the paths a pull request changes, with the change kind and the head commit the list applies to.B\xee\x01\n" +
	"\x1acom.numinance.ports.scm.v1B\bScmProtoP\x01ZKgithub.com/numinance/numinance-spec/sdk/go/gen/numinance/ports/scm/v1;scmv1\xa2\x02\x03NPS\xaa\x02\x16Numinance.Ports.Scm.V1\xca\x02\x16Numinance\\Ports\\Scm\\V1\xe2\x02\"Numinance\\Ports\\Scm\\V1\\GPBMetadata\xea\x02\x19Numinance::Ports::Scm::V1b\x06proto3"

var (
	file_numinance_ports_scm_v1_scm_proto_rawDescOnce sync.Once
	file_numinance_ports_scm_v1_scm_proto_rawDescData []byte
)

func file_numinance_ports_scm_v1_scm_proto_rawDescGZIP() []byte {
	file_numinance_ports_scm_v1_scm_proto_rawDescOnce.Do(func() {
		file_numinance_ports_scm_v1_scm_proto_rawDescData = protoimpl.X.CompressGZIP(unsafe.Slice(unsafe.StringData(file_numinance_ports_scm_v1_scm_proto_rawDesc), len(file_numinance_ports_scm_v1_scm_proto_rawDesc)))
	})
	return file_numinance_ports_scm_v1_scm_proto_rawDescData
}

var file_numinance_ports_scm_v1_scm_proto_enumTypes = make([]protoimpl.EnumInfo, 7)
var file_numinance_ports_scm_v1_scm_proto_msgTypes = make([]protoimpl.MessageInfo, 48)
var file_numinance_ports_scm_v1_scm_proto_goTypes = []any{
	(PullRequestState)(0),                // 0: numinance.ports.scm.v1.PullRequestState
	(Mergeability)(0),                    // 1: numinance.ports.scm.v1.Mergeability
	(UpdateBranchMethod)(0),              // 2: numinance.ports.scm.v1.UpdateBranchMethod
	(ReviewState)(0),                     // 3: numinance.ports.scm.v1.ReviewState
	(ReviewerKind)(0),                    // 4: numinance.ports.scm.v1.ReviewerKind
	(FileChangeKind)(0),                  // 5: numinance.ports.scm.v1.FileChangeKind
	(CheckConclusion)(0),                 // 6: numinance.ports.scm.v1.CheckConclusion
	(*GetRepositoryRequest)(nil),         // 7: numinance.ports.scm.v1.GetRepositoryRequest
	(*GetRepositoryResponse)(nil),        // 8: numinance.ports.scm.v1.GetRepositoryResponse
	(*GetTreeRequest)(nil),               // 9: numinance.ports.scm.v1.GetTreeRequest
	(*TreeEntry)(nil),                    // 10: numinance.ports.scm.v1.TreeEntry
	(*GetTreeResponse)(nil),              // 11: numinance.ports.scm.v1.GetTreeResponse
	(*GetFileRequest)(nil),               // 12: numinance.ports.scm.v1.GetFileRequest
	(*GetFileResponse)(nil),              // 13: numinance.ports.scm.v1.GetFileResponse
	(*ListBranchesRequest)(nil),          // 14: numinance.ports.scm.v1.ListBranchesRequest
	(*Branch)(nil),                       // 15: numinance.ports.scm.v1.Branch
	(*ListBranchesResponse)(nil),         // 16: numinance.ports.scm.v1.ListBranchesResponse
	(*CreateBranchRequest)(nil),          // 17: numinance.ports.scm.v1.CreateBranchRequest
	(*CreateBranchResponse)(nil),         // 18: numinance.ports.scm.v1.CreateBranchResponse
	(*GetBranchProtectionRequest)(nil),   // 19: numinance.ports.scm.v1.GetBranchProtectionRequest
	(*GetBranchProtectionResponse)(nil),  // 20: numinance.ports.scm.v1.GetBranchProtectionResponse
	(*OpenPullRequestRequest)(nil),       // 21: numinance.ports.scm.v1.OpenPullRequestRequest
	(*PullRequest)(nil),                  // 22: numinance.ports.scm.v1.PullRequest
	(*OpenPullRequestResponse)(nil),      // 23: numinance.ports.scm.v1.OpenPullRequestResponse
	(*UpdatePullRequestRequest)(nil),     // 24: numinance.ports.scm.v1.UpdatePullRequestRequest
	(*UpdatePullRequestResponse)(nil),    // 25: numinance.ports.scm.v1.UpdatePullRequestResponse
	(*CommentOnPullRequestRequest)(nil),  // 26: numinance.ports.scm.v1.CommentOnPullRequestRequest
	(*CommentOnPullRequestResponse)(nil), // 27: numinance.ports.scm.v1.CommentOnPullRequestResponse
	(*GetPullRequestStatusRequest)(nil),  // 28: numinance.ports.scm.v1.GetPullRequestStatusRequest
	(*CheckRun)(nil),                     // 29: numinance.ports.scm.v1.CheckRun
	(*GetPullRequestStatusResponse)(nil), // 30: numinance.ports.scm.v1.GetPullRequestStatusResponse
	(*MergePullRequestRequest)(nil),      // 31: numinance.ports.scm.v1.MergePullRequestRequest
	(*MergePullRequestResponse)(nil),     // 32: numinance.ports.scm.v1.MergePullRequestResponse
	(*SearchCodeRequest)(nil),            // 33: numinance.ports.scm.v1.SearchCodeRequest
	(*SearchCodeResponse)(nil),           // 34: numinance.ports.scm.v1.SearchCodeResponse
	(*MarkReadyForReviewRequest)(nil),    // 35: numinance.ports.scm.v1.MarkReadyForReviewRequest
	(*MarkReadyForReviewResponse)(nil),   // 36: numinance.ports.scm.v1.MarkReadyForReviewResponse
	(*ListReviewCommentsRequest)(nil),    // 37: numinance.ports.scm.v1.ListReviewCommentsRequest
	(*ReviewComment)(nil),                // 38: numinance.ports.scm.v1.ReviewComment
	(*ListReviewCommentsResponse)(nil),   // 39: numinance.ports.scm.v1.ListReviewCommentsResponse
	(*ReplyToReviewCommentRequest)(nil),  // 40: numinance.ports.scm.v1.ReplyToReviewCommentRequest
	(*ReplyToReviewCommentResponse)(nil), // 41: numinance.ports.scm.v1.ReplyToReviewCommentResponse
	(*ListCheckRunsRequest)(nil),         // 42: numinance.ports.scm.v1.ListCheckRunsRequest
	(*ListCheckRunsResponse)(nil),        // 43: numinance.ports.scm.v1.ListCheckRunsResponse
	(*GetMergeabilityRequest)(nil),       // 44: numinance.ports.scm.v1.GetMergeabilityRequest
	(*GetMergeabilityResponse)(nil),      // 45: numinance.ports.scm.v1.GetMergeabilityResponse
	(*UpdateBranchRequest)(nil),          // 46: numinance.ports.scm.v1.UpdateBranchRequest
	(*UpdateBranchResponse)(nil),         // 47: numinance.ports.scm.v1.UpdateBranchResponse
	(*ListReviewsRequest)(nil),           // 48: numinance.ports.scm.v1.ListReviewsRequest
	(*Reviewer)(nil),                     // 49: numinance.ports.scm.v1.Reviewer
	(*Review)(nil),                       // 50: numinance.ports.scm.v1.Review
	(*ListReviewsResponse)(nil),          // 51: numinance.ports.scm.v1.ListReviewsResponse
	(*ListChangedFilesRequest)(nil),      // 52: numinance.ports.scm.v1.ListChangedFilesRequest
	(*ChangedFile)(nil),                  // 53: numinance.ports.scm.v1.ChangedFile
	(*ListChangedFilesResponse)(nil),     // 54: numinance.ports.scm.v1.ListChangedFilesResponse
	(*timestamppb.Timestamp)(nil),        // 55: google.protobuf.Timestamp
}
var file_numinance_ports_scm_v1_scm_proto_depIdxs = []int32{
	10, // 0: numinance.ports.scm.v1.GetTreeResponse.entries:type_name -> numinance.ports.scm.v1.TreeEntry
	15, // 1: numinance.ports.scm.v1.ListBranchesResponse.branches:type_name -> numinance.ports.scm.v1.Branch
	15, // 2: numinance.ports.scm.v1.CreateBranchResponse.branch:type_name -> numinance.ports.scm.v1.Branch
	0,  // 3: numinance.ports.scm.v1.PullRequest.state:type_name -> numinance.ports.scm.v1.PullRequestState
	22, // 4: numinance.ports.scm.v1.OpenPullRequestResponse.pull_request:type_name -> numinance.ports.scm.v1.PullRequest
	0,  // 5: numinance.ports.scm.v1.UpdatePullRequestRequest.state:type_name -> numinance.ports.scm.v1.PullRequestState
	22, // 6: numinance.ports.scm.v1.UpdatePullRequestResponse.pull_request:type_name -> numinance.ports.scm.v1.PullRequest
	6,  // 7: numinance.ports.scm.v1.CheckRun.conclusion:type_name -> numinance.ports.scm.v1.CheckConclusion
	55, // 8: numinance.ports.scm.v1.CheckRun.started_at:type_name -> google.protobuf.Timestamp
	55, // 9: numinance.ports.scm.v1.CheckRun.completed_at:type_name -> google.protobuf.Timestamp
	22, // 10: numinance.ports.scm.v1.GetPullRequestStatusResponse.pull_request:type_name -> numinance.ports.scm.v1.PullRequest
	1,  // 11: numinance.ports.scm.v1.GetPullRequestStatusResponse.mergeability:type_name -> numinance.ports.scm.v1.Mergeability
	29, // 12: numinance.ports.scm.v1.GetPullRequestStatusResponse.checks:type_name -> numinance.ports.scm.v1.CheckRun
	55, // 13: numinance.ports.scm.v1.MergePullRequestResponse.merged_at:type_name -> google.protobuf.Timestamp
	22, // 14: numinance.ports.scm.v1.MarkReadyForReviewResponse.pull_request:type_name -> numinance.ports.scm.v1.PullRequest
	55, // 15: numinance.ports.scm.v1.ListReviewCommentsRequest.since:type_name -> google.protobuf.Timestamp
	55, // 16: numinance.ports.scm.v1.ReviewComment.created_at:type_name -> google.protobuf.Timestamp
	55, // 17: numinance.ports.scm.v1.ReviewComment.updated_at:type_name -> google.protobuf.Timestamp
	38, // 18: numinance.ports.scm.v1.ListReviewCommentsResponse.comments:type_name -> numinance.ports.scm.v1.ReviewComment
	29, // 19: numinance.ports.scm.v1.ListCheckRunsResponse.check_runs:type_name -> numinance.ports.scm.v1.CheckRun
	1,  // 20: numinance.ports.scm.v1.GetMergeabilityResponse.mergeability:type_name -> numinance.ports.scm.v1.Mergeability
	2,  // 21: numinance.ports.scm.v1.UpdateBranchRequest.method:type_name -> numinance.ports.scm.v1.UpdateBranchMethod
	4,  // 22: numinance.ports.scm.v1.Reviewer.kind:type_name -> numinance.ports.scm.v1.ReviewerKind
	49, // 23: numinance.ports.scm.v1.Review.reviewer:type_name -> numinance.ports.scm.v1.Reviewer
	3,  // 24: numinance.ports.scm.v1.Review.state:type_name -> numinance.ports.scm.v1.ReviewState
	55, // 25: numinance.ports.scm.v1.Review.submitted_at:type_name -> google.protobuf.Timestamp
	50, // 26: numinance.ports.scm.v1.ListReviewsResponse.reviews:type_name -> numinance.ports.scm.v1.Review
	5,  // 27: numinance.ports.scm.v1.ChangedFile.change_kind:type_name -> numinance.ports.scm.v1.FileChangeKind
	53, // 28: numinance.ports.scm.v1.ListChangedFilesResponse.files:type_name -> numinance.ports.scm.v1.ChangedFile
	7,  // 29: numinance.ports.scm.v1.ScmService.GetRepository:input_type -> numinance.ports.scm.v1.GetRepositoryRequest
	9,  // 30: numinance.ports.scm.v1.ScmService.GetTree:input_type -> numinance.ports.scm.v1.GetTreeRequest
	12, // 31: numinance.ports.scm.v1.ScmService.GetFile:input_type -> numinance.ports.scm.v1.GetFileRequest
	14, // 32: numinance.ports.scm.v1.ScmService.ListBranches:input_type -> numinance.ports.scm.v1.ListBranchesRequest
	17, // 33: numinance.ports.scm.v1.ScmService.CreateBranch:input_type -> numinance.ports.scm.v1.CreateBranchRequest
	19, // 34: numinance.ports.scm.v1.ScmService.GetBranchProtection:input_type -> numinance.ports.scm.v1.GetBranchProtectionRequest
	21, // 35: numinance.ports.scm.v1.ScmService.OpenPullRequest:input_type -> numinance.ports.scm.v1.OpenPullRequestRequest
	24, // 36: numinance.ports.scm.v1.ScmService.UpdatePullRequest:input_type -> numinance.ports.scm.v1.UpdatePullRequestRequest
	26, // 37: numinance.ports.scm.v1.ScmService.CommentOnPullRequest:input_type -> numinance.ports.scm.v1.CommentOnPullRequestRequest
	28, // 38: numinance.ports.scm.v1.ScmService.GetPullRequestStatus:input_type -> numinance.ports.scm.v1.GetPullRequestStatusRequest
	31, // 39: numinance.ports.scm.v1.ScmService.MergePullRequest:input_type -> numinance.ports.scm.v1.MergePullRequestRequest
	33, // 40: numinance.ports.scm.v1.ScmService.SearchCode:input_type -> numinance.ports.scm.v1.SearchCodeRequest
	35, // 41: numinance.ports.scm.v1.ScmService.MarkReadyForReview:input_type -> numinance.ports.scm.v1.MarkReadyForReviewRequest
	37, // 42: numinance.ports.scm.v1.ScmService.ListReviewComments:input_type -> numinance.ports.scm.v1.ListReviewCommentsRequest
	40, // 43: numinance.ports.scm.v1.ScmService.ReplyToReviewComment:input_type -> numinance.ports.scm.v1.ReplyToReviewCommentRequest
	42, // 44: numinance.ports.scm.v1.ScmService.ListCheckRuns:input_type -> numinance.ports.scm.v1.ListCheckRunsRequest
	44, // 45: numinance.ports.scm.v1.ScmService.GetMergeability:input_type -> numinance.ports.scm.v1.GetMergeabilityRequest
	46, // 46: numinance.ports.scm.v1.ScmService.UpdateBranch:input_type -> numinance.ports.scm.v1.UpdateBranchRequest
	48, // 47: numinance.ports.scm.v1.ScmService.ListReviews:input_type -> numinance.ports.scm.v1.ListReviewsRequest
	52, // 48: numinance.ports.scm.v1.ScmService.ListChangedFiles:input_type -> numinance.ports.scm.v1.ListChangedFilesRequest
	8,  // 49: numinance.ports.scm.v1.ScmService.GetRepository:output_type -> numinance.ports.scm.v1.GetRepositoryResponse
	11, // 50: numinance.ports.scm.v1.ScmService.GetTree:output_type -> numinance.ports.scm.v1.GetTreeResponse
	13, // 51: numinance.ports.scm.v1.ScmService.GetFile:output_type -> numinance.ports.scm.v1.GetFileResponse
	16, // 52: numinance.ports.scm.v1.ScmService.ListBranches:output_type -> numinance.ports.scm.v1.ListBranchesResponse
	18, // 53: numinance.ports.scm.v1.ScmService.CreateBranch:output_type -> numinance.ports.scm.v1.CreateBranchResponse
	20, // 54: numinance.ports.scm.v1.ScmService.GetBranchProtection:output_type -> numinance.ports.scm.v1.GetBranchProtectionResponse
	23, // 55: numinance.ports.scm.v1.ScmService.OpenPullRequest:output_type -> numinance.ports.scm.v1.OpenPullRequestResponse
	25, // 56: numinance.ports.scm.v1.ScmService.UpdatePullRequest:output_type -> numinance.ports.scm.v1.UpdatePullRequestResponse
	27, // 57: numinance.ports.scm.v1.ScmService.CommentOnPullRequest:output_type -> numinance.ports.scm.v1.CommentOnPullRequestResponse
	30, // 58: numinance.ports.scm.v1.ScmService.GetPullRequestStatus:output_type -> numinance.ports.scm.v1.GetPullRequestStatusResponse
	32, // 59: numinance.ports.scm.v1.ScmService.MergePullRequest:output_type -> numinance.ports.scm.v1.MergePullRequestResponse
	34, // 60: numinance.ports.scm.v1.ScmService.SearchCode:output_type -> numinance.ports.scm.v1.SearchCodeResponse
	36, // 61: numinance.ports.scm.v1.ScmService.MarkReadyForReview:output_type -> numinance.ports.scm.v1.MarkReadyForReviewResponse
	39, // 62: numinance.ports.scm.v1.ScmService.ListReviewComments:output_type -> numinance.ports.scm.v1.ListReviewCommentsResponse
	41, // 63: numinance.ports.scm.v1.ScmService.ReplyToReviewComment:output_type -> numinance.ports.scm.v1.ReplyToReviewCommentResponse
	43, // 64: numinance.ports.scm.v1.ScmService.ListCheckRuns:output_type -> numinance.ports.scm.v1.ListCheckRunsResponse
	45, // 65: numinance.ports.scm.v1.ScmService.GetMergeability:output_type -> numinance.ports.scm.v1.GetMergeabilityResponse
	47, // 66: numinance.ports.scm.v1.ScmService.UpdateBranch:output_type -> numinance.ports.scm.v1.UpdateBranchResponse
	51, // 67: numinance.ports.scm.v1.ScmService.ListReviews:output_type -> numinance.ports.scm.v1.ListReviewsResponse
	54, // 68: numinance.ports.scm.v1.ScmService.ListChangedFiles:output_type -> numinance.ports.scm.v1.ListChangedFilesResponse
	49, // [49:69] is the sub-list for method output_type
	29, // [29:49] is the sub-list for method input_type
	29, // [29:29] is the sub-list for extension type_name
	29, // [29:29] is the sub-list for extension extendee
	0,  // [0:29] is the sub-list for field type_name
}

func init() { file_numinance_ports_scm_v1_scm_proto_init() }
func file_numinance_ports_scm_v1_scm_proto_init() {
	if File_numinance_ports_scm_v1_scm_proto != nil {
		return
	}
	type x struct{}
	out := protoimpl.TypeBuilder{
		File: protoimpl.DescBuilder{
			GoPackagePath: reflect.TypeOf(x{}).PkgPath(),
			RawDescriptor: unsafe.Slice(unsafe.StringData(file_numinance_ports_scm_v1_scm_proto_rawDesc), len(file_numinance_ports_scm_v1_scm_proto_rawDesc)),
			NumEnums:      7,
			NumMessages:   48,
			NumExtensions: 0,
			NumServices:   1,
		},
		GoTypes:           file_numinance_ports_scm_v1_scm_proto_goTypes,
		DependencyIndexes: file_numinance_ports_scm_v1_scm_proto_depIdxs,
		EnumInfos:         file_numinance_ports_scm_v1_scm_proto_enumTypes,
		MessageInfos:      file_numinance_ports_scm_v1_scm_proto_msgTypes,
	}.Build()
	File_numinance_ports_scm_v1_scm_proto = out.File
	file_numinance_ports_scm_v1_scm_proto_goTypes = nil
	file_numinance_ports_scm_v1_scm_proto_depIdxs = nil
}
