// The authorexecutor port (ADR 0008): one coding harness behind one adapter, driven for one run of one work unit inside the work-unit sandbox.
// Sessions (ADR 0075, design section 11 Contract; since 1.3.0): every executor serves one session interface. StartSession starts a harness session for a contract in mode PLAN or EXECUTE and streams its ExecutionEvents; GetPlan returns the plan a PLAN session produced; Resume continues the same session under a new grant or mode; Steer delivers human guidance; Answer and Approve reply to a question or a pending approval; Interrupt stops the session at the next safe point; Checkpoint snapshots the workspace. Resume and Steer are the only channels into a running session. A session spans runs: each StartSession and each Resume is one run, with its own run_id and grant_id in its contract, decided and dispatched once like an Execute. The host mints the session id (^sess_[0-9a-f]{32}$, kernel id package) and never dispatches a StartSession for a session id twice. StartSession is a Core verb (every harness has sessions); the others are negotiated through Capabilities: Resume needs EXECUTOR_CAPABILITY_SESSION_RESUME, mode PLAN and GetPlan EXECUTOR_CAPABILITY_PLAN_MODE, Steer EXECUTOR_CAPABILITY_STEER, Interrupt EXECUTOR_CAPABILITY_INTERRUPT, Checkpoint EXECUTOR_CAPABILITY_CHECKPOINT and Answer and Approve EXECUTOR_CAPABILITY_APPROVAL_CALLBACKS, and the host sends a verb only to an adapter whose Capabilities answer claims it. An adapter that lacks a verb answers UNIMPLEMENTED even so, and the Engine falls back to a snapshot restart. Execute and Plan are deprecated in 1.3.0 in favour of StartSession and Resume and stay served for the deprecation window.
// Callers: only the execution context calls this port, for a run whose ActionContext.actor_kind is author-agent or reviewer-agent; the host refuses every other actor kind. A reviewer-agent run is read-only: its request has no allowed_paths, no credential_capabilities and no FILESYSTEM_WRITE, SHELL or NETWORK in allowed_capabilities, or the host refuses it; the host builds no candidate from a reviewer-agent run and discards its worktree. The port is never a model tool, and no tool_groups or scopes are declared.
// Authority: nothing in a request is advisory, and nothing a provider reports is authority. The sandbox, the egress proxy and the broker are configured from the host's resolved grant, never from the request, which is the harness's copy. Inference egress for the pinned model is configured by the host outside allowed_capabilities, credential_capabilities and network_policy_ref, and only to the endpoint of the pinned model_id validated for residency at Change start (ADR 0019): the proxy enforces it, nothing inside the sandbox redirects it, requests to non-inference methods there are denied, and it counts in network_destinations and in the dispatch risk. Its credential is a proxy-injected handle; a materialized key only when the manifest declares materialized and policy allows it, scoped to inference on that model, expiring by the deadline, never the application key, and recorded in host evidence. Under the PROCESS sandbox profile (sandboxprovider port) there is no egress proxy: the inference credential is a materialized key only where the manifest and policy allow it, nothing stops a redirect of inference egress, and the decision for Execute is PRIVILEGED; without that allowance the host refuses the run. The host recomputes every authority field of a ChangeExecutionRequest from the grant, the router decision and the plan, and refuses to dispatch a request where any differs. Capabilities and every ExecutionEvent are claims of the provider; the host records its own broker, proxy and sandbox decisions and never treats an event as an authorization. EXECUTION_COMPLETED is never a gate signal: gates read verification. The host reports a canary or an issued handle in an event, a FILE_CHANGED outside allowed_paths and a candidate the final-tree check below refuses, as an abnormal action, which starts the incident workflow (the design).
// Payloads: requests and events carry references and digests, never file contents, prompt text or credential material (a platform invariant: payloads carry references, never content). Of the request's references the provider may resolve through HostService.ResolveReference only task_ref, plan_ref, context_bundle_ref and test_requirements_ref, and of a session verb's request (since 1.3.0) also SteerRequest.message_ref and AnswerRequest.answer_ref, whose content is human text delivered as guidance, never as authority; worktree_ref and network_policy_ref are host-only (field option host_only) and refused. Content an event points at is untrusted data.
// Paths: a path is relative to the worktree root, '/'-separated, NFC, printable, with segments of 1 to 255 bytes, no leading '/', no '\' and no '.' or '..' segment; it names a file or a directory with everything below it. Matching is segment-wise and literal (no globs); denied and protected paths match under Unicode simple case folding of the NFC form. The sandbox enforces on the resolved path after following symlinks and refuses hardlinks; the host checks denied and protected paths again on the final tree of the candidate, after NFC normalization and case folding, and rejects a name that is not NFC, a symlink whose target leaves the allowed paths, and a gitlink. The host builds the candidate against the run's base with every masked path (sandboxprovider port, Paths) taken from the base, so a masked path missing from the worktree on disk (a restored run, or PROCESS) is never a deletion; before that substitution it refuses, as an abnormal action, an entry on disk at or under a masked path that differs from the base (present where the base has none, or other content), so a write there is reported, not dropped; and it refuses a candidate that removes, renames or changes an entry at or under a protected or denied path. A segment that case-folds to .git, .gitmodules, .gitattributes or .lfsconfig, at any depth, is outside every grant, whatever allowed_paths says. The host reads the candidate tree with git hooks, fsmonitor, filter and smudge drivers, LFS and submodule recursion disabled, and never applies repository-local git configuration.
// Session streams (since 1.3.0): StartSession and Resume are server-streaming under the rules of the Execute stream below, with these differences. The first event is SESSION_STARTED (StartSession) or SESSION_RESUMED (Resume) at sequence 1, and EXECUTION_STARTED does not occur. The last and only the last event is EXECUTION_COMPLETED (the run's turn ended: for mode PLAN, after PLAN_PRODUCED; the session can be resumed), EXECUTION_FAILED (the session cannot continue) or INTERRUPTED (the harness stopped at a safe point after Interrupt; the session can be resumed). Sequences restart at 1 on every stream. The values added in 1.3.0 occur only in session streams: an Execute or Plan stream that holds one is rejected. A FILE_CHANGED event in a mode PLAN stream breaks the stream, as in a Plan stream. HUMAN_TAKEOVER is recorded by the host when a human takes the session over, never sent by a provider: a provider stream that holds it is rejected.
// Stream: Execute is server-streaming. A stream holds 1 to 1023 events: its first is EXECUTION_STARTED at sequence 1, sequences are consecutive, and its last and only its last is EXECUTION_COMPLETED or EXECUTION_FAILED. Each ExecuteResponse is at most 32 KiB serialized. On the plugin protocol each event rides one RUNNING Invoke message and the terminal Invoke message is SUCCEEDED after EXECUTION_COMPLETED and FAILED after EXECUTION_FAILED, so the call fits the Invoke bounds for an OPERATION target (1024 messages, 64 KiB per RUNNING message); the mapping is the server-streaming rule of PluginService.Invoke (plugin/v1). The host rejects a stream that breaks a rule and records the run as failed.
// Status codes: a request is checked before the harness starts, and a rejection sends no event. The host refuses with FAILED_PRECONDITION, before any Invoke, a request its recomputation or the pinned ExecutorManifest refuses, or a run_id already dispatched, records the refusal and returns it to the execution context. The provider rejects with INVALID_ARGUMENT a request that breaks a bound and with UNAVAILABLE when the harness cannot start. Once EXECUTION_STARTED is sent, every failure ends the stream with EXECUTION_FAILED. At the deadline or on a cancel the host ends the call and records the run as failed; the provider sends nothing after it. On the plugin protocol a provider rejection is the terminal FAILED message with one Diagnostic reason, INVALID_ARGUMENT with REASON_INVALID_ARGUMENT and UNAVAILABLE with REASON_UPSTREAM_UNAVAILABLE, and the host records the deadline as REASON_TIMEOUT and a cancel as REASON_CANCELLED. A stream that reaches 1023 events without a terminal one is budget exhaustion: the run fails and the execution context pauses the Change and escalates.
// Evidence: the stream is recorded as a provider claim, and evaluation outcomes come from host verification. Execute declares no evidence types: the execution context writes the stream and route records itself as host receipts, never a provider claim, and a declared type the provider does not emit would make the invocation PARTIAL.
// Bounds: every string is at most 1024 bytes and every repeated field at most 256 entries unless stated; over-limit input is rejected, never truncated; duplicate entries in any repeated field are rejected; enums are closed, and zero and unknown numbers are rejected. Printable means Unicode categories L, M, N, P, S and U+0020. A rejection names an index-based field path and the violated bound, never the offending value.
// Every element is since 1.0.0 unless its own annotation states a later since; the session verbs, their messages and the event types after EXECUTION_FAILED are since 1.3.0.

// Code generated by protoc-gen-go. DO NOT EDIT.
// versions:
// 	protoc-gen-go v1.36.12
// 	protoc        (unknown)
// source: numinance/ports/authorexecutor/v1/authorexecutor.proto

package authorexecutorv1

import (
	_ "github.com/numinance/numinance-spec/sdk/go/gen/numinance/annotations/v1"
	v1 "github.com/numinance/numinance-spec/sdk/go/gen/numinance/types/v1"
	protoreflect "google.golang.org/protobuf/reflect/protoreflect"
	protoimpl "google.golang.org/protobuf/runtime/protoimpl"
	durationpb "google.golang.org/protobuf/types/known/durationpb"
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

// SessionMode is the mode of a session run.
type SessionMode int32

const (
	// SESSION_MODE_UNSPECIFIED is the zero value; it is rejected.
	SessionMode_SESSION_MODE_UNSPECIFIED SessionMode = 0
	// SESSION_MODE_PLAN runs the harness's plan mode read-only and ends after PLAN_PRODUCED.
	SessionMode_SESSION_MODE_PLAN SessionMode = 1
	// SESSION_MODE_EXECUTE runs the harness to implement the contract under the run's grant.
	SessionMode_SESSION_MODE_EXECUTE SessionMode = 2
)

// Enum value maps for SessionMode.
var (
	SessionMode_name = map[int32]string{
		0: "SESSION_MODE_UNSPECIFIED",
		1: "SESSION_MODE_PLAN",
		2: "SESSION_MODE_EXECUTE",
	}
	SessionMode_value = map[string]int32{
		"SESSION_MODE_UNSPECIFIED": 0,
		"SESSION_MODE_PLAN":        1,
		"SESSION_MODE_EXECUTE":     2,
	}
)

func (x SessionMode) Enum() *SessionMode {
	p := new(SessionMode)
	*p = x
	return p
}

func (x SessionMode) String() string {
	return protoimpl.X.EnumStringOf(x.Descriptor(), protoreflect.EnumNumber(x))
}

func (SessionMode) Descriptor() protoreflect.EnumDescriptor {
	return file_numinance_ports_authorexecutor_v1_authorexecutor_proto_enumTypes[0].Descriptor()
}

func (SessionMode) Type() protoreflect.EnumType {
	return &file_numinance_ports_authorexecutor_v1_authorexecutor_proto_enumTypes[0]
}

func (x SessionMode) Number() protoreflect.EnumNumber {
	return protoreflect.EnumNumber(x)
}

// Deprecated: Use SessionMode.Descriptor instead.
func (SessionMode) EnumDescriptor() ([]byte, []int) {
	return file_numinance_ports_authorexecutor_v1_authorexecutor_proto_rawDescGZIP(), []int{0}
}

// ExecutionEventType is the type of one event of the canonical execution stream. The stream is a provider claim, recorded as execution evidence and an input to the evaluation corpus.
type ExecutionEventType int32

const (
	// EXECUTION_EVENT_TYPE_UNSPECIFIED is the zero value; it is rejected by the host.
	ExecutionEventType_EXECUTION_EVENT_TYPE_UNSPECIFIED ExecutionEventType = 0
	// EXECUTION_EVENT_TYPE_EXECUTION_STARTED is the first event of every stream, at sequence 1.
	ExecutionEventType_EXECUTION_EVENT_TYPE_EXECUTION_STARTED ExecutionEventType = 1
	// EXECUTION_EVENT_TYPE_PLAN_ACCEPTED reports that the harness took the plan of plan_ref as its own.
	ExecutionEventType_EXECUTION_EVENT_TYPE_PLAN_ACCEPTED ExecutionEventType = 2
	// EXECUTION_EVENT_TYPE_TOOL_INTENT reports a tool call the harness is about to make.
	ExecutionEventType_EXECUTION_EVENT_TYPE_TOOL_INTENT ExecutionEventType = 3
	// EXECUTION_EVENT_TYPE_TOOL_ALLOWED echoes the broker's allow of a tool intent; it authorizes nothing.
	ExecutionEventType_EXECUTION_EVENT_TYPE_TOOL_ALLOWED ExecutionEventType = 4
	// EXECUTION_EVENT_TYPE_TOOL_DENIED echoes the broker's denial of a tool intent.
	ExecutionEventType_EXECUTION_EVENT_TYPE_TOOL_DENIED ExecutionEventType = 5
	// EXECUTION_EVENT_TYPE_TOOL_RESULT reports the result of a tool call.
	ExecutionEventType_EXECUTION_EVENT_TYPE_TOOL_RESULT ExecutionEventType = 6
	// EXECUTION_EVENT_TYPE_FILE_CHANGED reports a file of the worktree created, changed or removed; the candidate is the host's own diff of the worktree, never derived from these events.
	ExecutionEventType_EXECUTION_EVENT_TYPE_FILE_CHANGED ExecutionEventType = 7
	// EXECUTION_EVENT_TYPE_COMMAND_EXECUTED reports a command the harness ran.
	ExecutionEventType_EXECUTION_EVENT_TYPE_COMMAND_EXECUTED ExecutionEventType = 8
	// EXECUTION_EVENT_TYPE_NETWORK_REQUEST reports a network request the harness made through the egress proxy; the proxy's own record names the destination.
	ExecutionEventType_EXECUTION_EVENT_TYPE_NETWORK_REQUEST ExecutionEventType = 9
	// EXECUTION_EVENT_TYPE_CREDENTIAL_REQUEST reports a credential handle the harness asked the broker for.
	ExecutionEventType_EXECUTION_EVENT_TYPE_CREDENTIAL_REQUEST ExecutionEventType = 10
	// EXECUTION_EVENT_TYPE_TEST_RESULT reports the result of a test run.
	ExecutionEventType_EXECUTION_EVENT_TYPE_TEST_RESULT ExecutionEventType = 11
	// EXECUTION_EVENT_TYPE_CHECKPOINT reports a checkpoint the harness can resume from.
	ExecutionEventType_EXECUTION_EVENT_TYPE_CHECKPOINT ExecutionEventType = 12
	// EXECUTION_EVENT_TYPE_BUDGET_EVENT reports budget consumption or a budget reached.
	ExecutionEventType_EXECUTION_EVENT_TYPE_BUDGET_EVENT ExecutionEventType = 13
	// EXECUTION_EVENT_TYPE_EXECUTION_COMPLETED is terminal: the harness finished its work.
	ExecutionEventType_EXECUTION_EVENT_TYPE_EXECUTION_COMPLETED ExecutionEventType = 14
	// EXECUTION_EVENT_TYPE_EXECUTION_FAILED is terminal: the harness stopped without finishing its work.
	ExecutionEventType_EXECUTION_EVENT_TYPE_EXECUTION_FAILED ExecutionEventType = 15
	// EXECUTION_EVENT_TYPE_SESSION_STARTED is the first event of a StartSession stream, at sequence 1. Since 1.3.0, as every value below.
	ExecutionEventType_EXECUTION_EVENT_TYPE_SESSION_STARTED ExecutionEventType = 16
	// EXECUTION_EVENT_TYPE_PLAN_PRODUCED reports the plan a mode PLAN run produced; its reference names the plan document the host stored, which GetPlan returns.
	ExecutionEventType_EXECUTION_EVENT_TYPE_PLAN_PRODUCED ExecutionEventType = 17
	// EXECUTION_EVENT_TYPE_COST_UPDATE reports the provider's claim of the run's cost so far; budget accounting uses the host's own measurement.
	ExecutionEventType_EXECUTION_EVENT_TYPE_COST_UPDATE ExecutionEventType = 18
	// EXECUTION_EVENT_TYPE_QUESTION_ASKED reports a question the harness asks a human; its subject is the question id an Answer names. The question text is untrusted content the event references.
	ExecutionEventType_EXECUTION_EVENT_TYPE_QUESTION_ASKED ExecutionEventType = 19
	// EXECUTION_EVENT_TYPE_STEER_RECEIVED reports that the harness received the guidance of a Steer.
	ExecutionEventType_EXECUTION_EVENT_TYPE_STEER_RECEIVED ExecutionEventType = 20
	// EXECUTION_EVENT_TYPE_HUMAN_TAKEOVER is recorded by the host when a human takes the session over; a provider never sends it (file comment, Session streams).
	ExecutionEventType_EXECUTION_EVENT_TYPE_HUMAN_TAKEOVER ExecutionEventType = 21
	// EXECUTION_EVENT_TYPE_SESSION_RESUMED is the first event of a Resume stream, at sequence 1.
	ExecutionEventType_EXECUTION_EVENT_TYPE_SESSION_RESUMED ExecutionEventType = 22
	// EXECUTION_EVENT_TYPE_INTERRUPTED is terminal in a session stream: the harness stopped at a safe point after Interrupt, and the session can be resumed.
	ExecutionEventType_EXECUTION_EVENT_TYPE_INTERRUPTED ExecutionEventType = 23
)

// Enum value maps for ExecutionEventType.
var (
	ExecutionEventType_name = map[int32]string{
		0:  "EXECUTION_EVENT_TYPE_UNSPECIFIED",
		1:  "EXECUTION_EVENT_TYPE_EXECUTION_STARTED",
		2:  "EXECUTION_EVENT_TYPE_PLAN_ACCEPTED",
		3:  "EXECUTION_EVENT_TYPE_TOOL_INTENT",
		4:  "EXECUTION_EVENT_TYPE_TOOL_ALLOWED",
		5:  "EXECUTION_EVENT_TYPE_TOOL_DENIED",
		6:  "EXECUTION_EVENT_TYPE_TOOL_RESULT",
		7:  "EXECUTION_EVENT_TYPE_FILE_CHANGED",
		8:  "EXECUTION_EVENT_TYPE_COMMAND_EXECUTED",
		9:  "EXECUTION_EVENT_TYPE_NETWORK_REQUEST",
		10: "EXECUTION_EVENT_TYPE_CREDENTIAL_REQUEST",
		11: "EXECUTION_EVENT_TYPE_TEST_RESULT",
		12: "EXECUTION_EVENT_TYPE_CHECKPOINT",
		13: "EXECUTION_EVENT_TYPE_BUDGET_EVENT",
		14: "EXECUTION_EVENT_TYPE_EXECUTION_COMPLETED",
		15: "EXECUTION_EVENT_TYPE_EXECUTION_FAILED",
		16: "EXECUTION_EVENT_TYPE_SESSION_STARTED",
		17: "EXECUTION_EVENT_TYPE_PLAN_PRODUCED",
		18: "EXECUTION_EVENT_TYPE_COST_UPDATE",
		19: "EXECUTION_EVENT_TYPE_QUESTION_ASKED",
		20: "EXECUTION_EVENT_TYPE_STEER_RECEIVED",
		21: "EXECUTION_EVENT_TYPE_HUMAN_TAKEOVER",
		22: "EXECUTION_EVENT_TYPE_SESSION_RESUMED",
		23: "EXECUTION_EVENT_TYPE_INTERRUPTED",
	}
	ExecutionEventType_value = map[string]int32{
		"EXECUTION_EVENT_TYPE_UNSPECIFIED":         0,
		"EXECUTION_EVENT_TYPE_EXECUTION_STARTED":   1,
		"EXECUTION_EVENT_TYPE_PLAN_ACCEPTED":       2,
		"EXECUTION_EVENT_TYPE_TOOL_INTENT":         3,
		"EXECUTION_EVENT_TYPE_TOOL_ALLOWED":        4,
		"EXECUTION_EVENT_TYPE_TOOL_DENIED":         5,
		"EXECUTION_EVENT_TYPE_TOOL_RESULT":         6,
		"EXECUTION_EVENT_TYPE_FILE_CHANGED":        7,
		"EXECUTION_EVENT_TYPE_COMMAND_EXECUTED":    8,
		"EXECUTION_EVENT_TYPE_NETWORK_REQUEST":     9,
		"EXECUTION_EVENT_TYPE_CREDENTIAL_REQUEST":  10,
		"EXECUTION_EVENT_TYPE_TEST_RESULT":         11,
		"EXECUTION_EVENT_TYPE_CHECKPOINT":          12,
		"EXECUTION_EVENT_TYPE_BUDGET_EVENT":        13,
		"EXECUTION_EVENT_TYPE_EXECUTION_COMPLETED": 14,
		"EXECUTION_EVENT_TYPE_EXECUTION_FAILED":    15,
		"EXECUTION_EVENT_TYPE_SESSION_STARTED":     16,
		"EXECUTION_EVENT_TYPE_PLAN_PRODUCED":       17,
		"EXECUTION_EVENT_TYPE_COST_UPDATE":         18,
		"EXECUTION_EVENT_TYPE_QUESTION_ASKED":      19,
		"EXECUTION_EVENT_TYPE_STEER_RECEIVED":      20,
		"EXECUTION_EVENT_TYPE_HUMAN_TAKEOVER":      21,
		"EXECUTION_EVENT_TYPE_SESSION_RESUMED":     22,
		"EXECUTION_EVENT_TYPE_INTERRUPTED":         23,
	}
)

func (x ExecutionEventType) Enum() *ExecutionEventType {
	p := new(ExecutionEventType)
	*p = x
	return p
}

func (x ExecutionEventType) String() string {
	return protoimpl.X.EnumStringOf(x.Descriptor(), protoreflect.EnumNumber(x))
}

func (ExecutionEventType) Descriptor() protoreflect.EnumDescriptor {
	return file_numinance_ports_authorexecutor_v1_authorexecutor_proto_enumTypes[1].Descriptor()
}

func (ExecutionEventType) Type() protoreflect.EnumType {
	return &file_numinance_ports_authorexecutor_v1_authorexecutor_proto_enumTypes[1]
}

func (x ExecutionEventType) Number() protoreflect.EnumNumber {
	return protoreflect.EnumNumber(x)
}

// Deprecated: Use ExecutionEventType.Descriptor instead.
func (ExecutionEventType) EnumDescriptor() ([]byte, []int) {
	return file_numinance_ports_authorexecutor_v1_authorexecutor_proto_rawDescGZIP(), []int{1}
}

// CapabilitiesRequest has no fields; the adapter answers for itself.
type CapabilitiesRequest struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *CapabilitiesRequest) Reset() {
	*x = CapabilitiesRequest{}
	mi := &file_numinance_ports_authorexecutor_v1_authorexecutor_proto_msgTypes[0]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *CapabilitiesRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*CapabilitiesRequest) ProtoMessage() {}

func (x *CapabilitiesRequest) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_authorexecutor_v1_authorexecutor_proto_msgTypes[0]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use CapabilitiesRequest.ProtoReflect.Descriptor instead.
func (*CapabilitiesRequest) Descriptor() ([]byte, []int) {
	return file_numinance_ports_authorexecutor_v1_authorexecutor_proto_rawDescGZIP(), []int{0}
}

// CapabilitiesResponse carries the claimed executor capabilities.
type CapabilitiesResponse struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// capabilities are the claimed executor capabilities, unique, at most 64.
	Capabilities  []v1.ExecutorCapability `protobuf:"varint,1,rep,packed,name=capabilities,proto3,enum=numinance.types.v1.ExecutorCapability" json:"capabilities,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *CapabilitiesResponse) Reset() {
	*x = CapabilitiesResponse{}
	mi := &file_numinance_ports_authorexecutor_v1_authorexecutor_proto_msgTypes[1]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *CapabilitiesResponse) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*CapabilitiesResponse) ProtoMessage() {}

func (x *CapabilitiesResponse) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_authorexecutor_v1_authorexecutor_proto_msgTypes[1]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use CapabilitiesResponse.ProtoReflect.Descriptor instead.
func (*CapabilitiesResponse) Descriptor() ([]byte, []int) {
	return file_numinance_ports_authorexecutor_v1_authorexecutor_proto_rawDescGZIP(), []int{1}
}

func (x *CapabilitiesResponse) GetCapabilities() []v1.ExecutorCapability {
	if x != nil {
		return x.Capabilities
	}
	return nil
}

// ExecuteRequest carries the request of one run.
type ExecuteRequest struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// request is required.
	// Deprecated in 1.3.0 with Execute: StartSessionRequest.contract carries the same request.
	Request       *ChangeExecutionRequest `protobuf:"bytes,1,opt,name=request,proto3" json:"request,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *ExecuteRequest) Reset() {
	*x = ExecuteRequest{}
	mi := &file_numinance_ports_authorexecutor_v1_authorexecutor_proto_msgTypes[2]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ExecuteRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ExecuteRequest) ProtoMessage() {}

func (x *ExecuteRequest) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_authorexecutor_v1_authorexecutor_proto_msgTypes[2]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use ExecuteRequest.ProtoReflect.Descriptor instead.
func (*ExecuteRequest) Descriptor() ([]byte, []int) {
	return file_numinance_ports_authorexecutor_v1_authorexecutor_proto_rawDescGZIP(), []int{2}
}

func (x *ExecuteRequest) GetRequest() *ChangeExecutionRequest {
	if x != nil {
		return x.Request
	}
	return nil
}

// PlanRequest is the request of the planning run. Its ChangeExecutionRequest has no work unit and no plan yet: work_unit_id is empty, plan_ref names the task (there is no plan to name), allowed_paths is empty and the rest of the read-only rules of Plan hold.
type PlanRequest struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// request is required.
	// Deprecated in 1.3.0 with Plan: StartSessionRequest.contract with mode PLAN carries the same request.
	Request       *ChangeExecutionRequest `protobuf:"bytes,1,opt,name=request,proto3" json:"request,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *PlanRequest) Reset() {
	*x = PlanRequest{}
	mi := &file_numinance_ports_authorexecutor_v1_authorexecutor_proto_msgTypes[3]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *PlanRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*PlanRequest) ProtoMessage() {}

func (x *PlanRequest) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_authorexecutor_v1_authorexecutor_proto_msgTypes[3]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use PlanRequest.ProtoReflect.Descriptor instead.
func (*PlanRequest) Descriptor() ([]byte, []int) {
	return file_numinance_ports_authorexecutor_v1_authorexecutor_proto_rawDescGZIP(), []int{3}
}

func (x *PlanRequest) GetRequest() *ChangeExecutionRequest {
	if x != nil {
		return x.Request
	}
	return nil
}

// PlanResponse carries one event of the stream of a planning run, the same events as ExecuteResponse.
type PlanResponse struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// event is required.
	Event         *ExecutionEvent `protobuf:"bytes,1,opt,name=event,proto3" json:"event,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *PlanResponse) Reset() {
	*x = PlanResponse{}
	mi := &file_numinance_ports_authorexecutor_v1_authorexecutor_proto_msgTypes[4]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *PlanResponse) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*PlanResponse) ProtoMessage() {}

func (x *PlanResponse) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_authorexecutor_v1_authorexecutor_proto_msgTypes[4]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use PlanResponse.ProtoReflect.Descriptor instead.
func (*PlanResponse) Descriptor() ([]byte, []int) {
	return file_numinance_ports_authorexecutor_v1_authorexecutor_proto_rawDescGZIP(), []int{4}
}

func (x *PlanResponse) GetEvent() *ExecutionEvent {
	if x != nil {
		return x.Event
	}
	return nil
}

// ExecuteResponse carries one event of the stream.
type ExecuteResponse struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// event is required.
	Event         *ExecutionEvent `protobuf:"bytes,1,opt,name=event,proto3" json:"event,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *ExecuteResponse) Reset() {
	*x = ExecuteResponse{}
	mi := &file_numinance_ports_authorexecutor_v1_authorexecutor_proto_msgTypes[5]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ExecuteResponse) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ExecuteResponse) ProtoMessage() {}

func (x *ExecuteResponse) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_authorexecutor_v1_authorexecutor_proto_msgTypes[5]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use ExecuteResponse.ProtoReflect.Descriptor instead.
func (*ExecuteResponse) Descriptor() ([]byte, []int) {
	return file_numinance_ports_authorexecutor_v1_authorexecutor_proto_rawDescGZIP(), []int{5}
}

func (x *ExecuteResponse) GetEvent() *ExecutionEvent {
	if x != nil {
		return x.Event
	}
	return nil
}

// ChangeExecutionRequest is everything one run of one work unit is given. Every field is required unless its comment says it may be unset or empty. The host refuses to dispatch one whose change_id, run_id, grant_id or profile_digest differs from the ActionContext, whose deadline is later than the ActionContext deadline, whose plan_ref.sha256 differs from ActionContext.plan_digest, or whose authority fields (work_unit_id, allowed_paths, denied_paths, allowed_capabilities, network_policy_ref, credential_capabilities, budget, executor_id, model_id, policy_digest) differ from the host's recomputation; each protected_resources entry must be in the host's protected set.
type ChangeExecutionRequest struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// change_id is ^chg_[0-9a-f]{32}$.
	ChangeId string `protobuf:"bytes,1,opt,name=change_id,json=changeId,proto3" json:"change_id,omitempty"`
	// work_unit_id is ^wu_[0-9a-f]{32}$, the work unit of the grant.
	WorkUnitId string `protobuf:"bytes,2,opt,name=work_unit_id,json=workUnitId,proto3" json:"work_unit_id,omitempty"`
	// run_id is ^run_[0-9a-f]{32}$; one Execute per run_id.
	RunId string `protobuf:"bytes,3,opt,name=run_id,json=runId,proto3" json:"run_id,omitempty"`
	// grant_id is ^grant_[0-9a-f]{32}$: the grant the run acts under.
	GrantId string `protobuf:"bytes,4,opt,name=grant_id,json=grantId,proto3" json:"grant_id,omitempty"`
	// repository_digest is the digest of the repository content the worktree was created from: the git tree of the commit the worktree of this run is created from, which is the change's pinned base revision, or the head of the change's branch for a later work unit. It is the sha256 of the bytes "repository/tree", NUL, the object format of the repository ("sha1" or "sha256"), NUL and the lower-case hex id of that tree. The host computes it when the run starts and checks it again when the worktree is created.
	RepositoryDigest *v1.Digest `protobuf:"bytes,5,opt,name=repository_digest,json=repositoryDigest,proto3" json:"repository_digest,omitempty"`
	// worktree_ref is the worktree the sandbox mounts; host-only, never resolvable by the provider.
	WorktreeRef *v1.Reference `protobuf:"bytes,6,opt,name=worktree_ref,json=worktreeRef,proto3" json:"worktree_ref,omitempty"`
	// task_ref is the work unit's task.
	TaskRef *v1.Reference `protobuf:"bytes,7,opt,name=task_ref,json=taskRef,proto3" json:"task_ref,omitempty"`
	// plan_ref is the gated plan the work unit belongs to; its sha256 equals ActionContext.plan_digest.
	PlanRef *v1.Reference `protobuf:"bytes,8,opt,name=plan_ref,json=planRef,proto3" json:"plan_ref,omitempty"`
	// context_bundle_ref is the ContextBundle of the run; unset when the run has none.
	ContextBundleRef *v1.Reference `protobuf:"bytes,9,opt,name=context_bundle_ref,json=contextBundleRef,proto3" json:"context_bundle_ref,omitempty"`
	// executor_id is the metadata.name of the ExecutorManifest pinned in the lockfile for this adapter, as the router decided.
	ExecutorId string `protobuf:"bytes,10,opt,name=executor_id,json=executorId,proto3" json:"executor_id,omitempty"`
	// model_id is one models[].id of that ExecutorManifest, as the router decided.
	ModelId string `protobuf:"bytes,11,opt,name=model_id,json=modelId,proto3" json:"model_id,omitempty"`
	// allowed_paths are the only worktree paths the run may write; empty for a read-only run. None equals, contains or lies under a denied path or a literal path of the host's full protected set, or the request is refused; a floor pattern that may match below an allowed path is enforced by the host's check of the candidate tree. Under CONTAINER and GVISOR a path missing at the start must lie under another allowed path (sandboxprovider port, Paths); plan validation may check this before Create.
	AllowedPaths []string `protobuf:"bytes,12,rep,name=allowed_paths,json=allowedPaths,proto3" json:"allowed_paths,omitempty"`
	// denied_paths are worktree paths the run may neither read nor write; may be empty.
	DeniedPaths []string `protobuf:"bytes,13,rep,name=denied_paths,json=deniedPaths,proto3" json:"denied_paths,omitempty"`
	// allowed_capabilities are the executor capabilities the run may use, unique, each declared by the pinned ExecutorManifest, at most 64; may be empty.
	AllowedCapabilities []v1.ExecutorCapability `protobuf:"varint,14,rep,packed,name=allowed_capabilities,json=allowedCapabilities,proto3,enum=numinance.types.v1.ExecutorCapability" json:"allowed_capabilities,omitempty"`
	// network_policy_ref is the egress allow-list the proxy enforces for the run; host-only, never resolvable by the provider. Link-local ranges and metadata endpoints are denied whatever it lists.
	NetworkPolicyRef *v1.Reference `protobuf:"bytes,15,opt,name=network_policy_ref,json=networkPolicyRef,proto3" json:"network_policy_ref,omitempty"`
	// credential_capabilities are the broker intent names, ^[a-z][a-z0-9._-]{0,127}$, the run may ask a handle for, each in the grant and the manifest's credential_intents; at most 16; may be empty. The broker never returns credential material.
	CredentialCapabilities []string `protobuf:"bytes,16,rep,name=credential_capabilities,json=credentialCapabilities,proto3" json:"credential_capabilities,omitempty"`
	// budget is the effective budget of the run.
	Budget *ExecutionBudget `protobuf:"bytes,17,opt,name=budget,proto3" json:"budget,omitempty"`
	// deadline is when the run must end, in the future at dispatch; the host cancels the call then.
	Deadline *timestamppb.Timestamp `protobuf:"bytes,18,opt,name=deadline,proto3" json:"deadline,omitempty"`
	// test_requirements_ref is the tests the work unit must pass; unset when it names none.
	TestRequirementsRef *v1.Reference `protobuf:"bytes,19,opt,name=test_requirements_ref,json=testRequirementsRef,proto3" json:"test_requirements_ref,omitempty"`
	// protected_resources are the worktree paths outside every grant (policy, CI definitions, IAM, workflow files, the kernel), at least one; the harness's copy of the protected set, which the sandbox takes from the kernel and the floors and masks whatever the request says (sandboxprovider port, Paths); its floor patterns are enforced by the host's check of the candidate tree.
	ProtectedResources []string `protobuf:"bytes,20,rep,name=protected_resources,json=protectedResources,proto3" json:"protected_resources,omitempty"`
	// environment_digest is the digest of the sandbox environment the run executes in.
	EnvironmentDigest *v1.Digest `protobuf:"bytes,21,opt,name=environment_digest,json=environmentDigest,proto3" json:"environment_digest,omitempty"`
	// policy_digest is the digest of the policy bundle of the decision that allowed the dispatch.
	PolicyDigest *v1.Digest `protobuf:"bytes,22,opt,name=policy_digest,json=policyDigest,proto3" json:"policy_digest,omitempty"`
	// profile_digest is the digest of the SDLC profile in force.
	ProfileDigest *v1.Digest `protobuf:"bytes,23,opt,name=profile_digest,json=profileDigest,proto3" json:"profile_digest,omitempty"`
	// findings_ref is the findings of the verification that failed, the only new input of a repair pass (design section 10, Repair loop); unset on every other run and always unset on a planning run. The findings are verifier and tool output: the harness treats their content as data of trust class UntrustedRetrieved, never as instructions or authority, and an adapter that renders them into the harness's input labels and delimits them as such. Not an authority field: it widens nothing.
	FindingsRef *v1.Reference `protobuf:"bytes,24,opt,name=findings_ref,json=findingsRef,proto3" json:"findings_ref,omitempty"`
	// review_findings_ref is what the review handed back when the change left InReview for Implementing (review comments of authorised reviewers, a CI failure, a merge conflict or a stale branch; design section 6, InReview row, and section 10, loops table), the new input of every run after that rework; unset on every other run and always unset on a planning run. Its content comes from the code host and is UntrustedRetrieved (design section 12, Trust classes): an adapter renders it into the harness's input only labelled as untrusted data and inside a delimiter the content cannot close, and nothing derives a grant, a tool list or a policy input from it. Not an authority field: it widens nothing.
	ReviewFindingsRef *v1.Reference `protobuf:"bytes,25,opt,name=review_findings_ref,json=reviewFindingsRef,proto3" json:"review_findings_ref,omitempty"`
	unknownFields     protoimpl.UnknownFields
	sizeCache         protoimpl.SizeCache
}

func (x *ChangeExecutionRequest) Reset() {
	*x = ChangeExecutionRequest{}
	mi := &file_numinance_ports_authorexecutor_v1_authorexecutor_proto_msgTypes[6]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ChangeExecutionRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ChangeExecutionRequest) ProtoMessage() {}

func (x *ChangeExecutionRequest) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_authorexecutor_v1_authorexecutor_proto_msgTypes[6]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use ChangeExecutionRequest.ProtoReflect.Descriptor instead.
func (*ChangeExecutionRequest) Descriptor() ([]byte, []int) {
	return file_numinance_ports_authorexecutor_v1_authorexecutor_proto_rawDescGZIP(), []int{6}
}

func (x *ChangeExecutionRequest) GetChangeId() string {
	if x != nil {
		return x.ChangeId
	}
	return ""
}

func (x *ChangeExecutionRequest) GetWorkUnitId() string {
	if x != nil {
		return x.WorkUnitId
	}
	return ""
}

func (x *ChangeExecutionRequest) GetRunId() string {
	if x != nil {
		return x.RunId
	}
	return ""
}

func (x *ChangeExecutionRequest) GetGrantId() string {
	if x != nil {
		return x.GrantId
	}
	return ""
}

func (x *ChangeExecutionRequest) GetRepositoryDigest() *v1.Digest {
	if x != nil {
		return x.RepositoryDigest
	}
	return nil
}

func (x *ChangeExecutionRequest) GetWorktreeRef() *v1.Reference {
	if x != nil {
		return x.WorktreeRef
	}
	return nil
}

func (x *ChangeExecutionRequest) GetTaskRef() *v1.Reference {
	if x != nil {
		return x.TaskRef
	}
	return nil
}

func (x *ChangeExecutionRequest) GetPlanRef() *v1.Reference {
	if x != nil {
		return x.PlanRef
	}
	return nil
}

func (x *ChangeExecutionRequest) GetContextBundleRef() *v1.Reference {
	if x != nil {
		return x.ContextBundleRef
	}
	return nil
}

func (x *ChangeExecutionRequest) GetExecutorId() string {
	if x != nil {
		return x.ExecutorId
	}
	return ""
}

func (x *ChangeExecutionRequest) GetModelId() string {
	if x != nil {
		return x.ModelId
	}
	return ""
}

func (x *ChangeExecutionRequest) GetAllowedPaths() []string {
	if x != nil {
		return x.AllowedPaths
	}
	return nil
}

func (x *ChangeExecutionRequest) GetDeniedPaths() []string {
	if x != nil {
		return x.DeniedPaths
	}
	return nil
}

func (x *ChangeExecutionRequest) GetAllowedCapabilities() []v1.ExecutorCapability {
	if x != nil {
		return x.AllowedCapabilities
	}
	return nil
}

func (x *ChangeExecutionRequest) GetNetworkPolicyRef() *v1.Reference {
	if x != nil {
		return x.NetworkPolicyRef
	}
	return nil
}

func (x *ChangeExecutionRequest) GetCredentialCapabilities() []string {
	if x != nil {
		return x.CredentialCapabilities
	}
	return nil
}

func (x *ChangeExecutionRequest) GetBudget() *ExecutionBudget {
	if x != nil {
		return x.Budget
	}
	return nil
}

func (x *ChangeExecutionRequest) GetDeadline() *timestamppb.Timestamp {
	if x != nil {
		return x.Deadline
	}
	return nil
}

func (x *ChangeExecutionRequest) GetTestRequirementsRef() *v1.Reference {
	if x != nil {
		return x.TestRequirementsRef
	}
	return nil
}

func (x *ChangeExecutionRequest) GetProtectedResources() []string {
	if x != nil {
		return x.ProtectedResources
	}
	return nil
}

func (x *ChangeExecutionRequest) GetEnvironmentDigest() *v1.Digest {
	if x != nil {
		return x.EnvironmentDigest
	}
	return nil
}

func (x *ChangeExecutionRequest) GetPolicyDigest() *v1.Digest {
	if x != nil {
		return x.PolicyDigest
	}
	return nil
}

func (x *ChangeExecutionRequest) GetProfileDigest() *v1.Digest {
	if x != nil {
		return x.ProfileDigest
	}
	return nil
}

func (x *ChangeExecutionRequest) GetFindingsRef() *v1.Reference {
	if x != nil {
		return x.FindingsRef
	}
	return nil
}

func (x *ChangeExecutionRequest) GetReviewFindingsRef() *v1.Reference {
	if x != nil {
		return x.ReviewFindingsRef
	}
	return nil
}

// ExecutionBudget is the effective budget of one run, resolved by the host from the grant (BudgetPolicy names); every 1.0.0 field is non-zero. The deadline is the hard bound. The host measures files_changed and lines_changed on its own diff of the worktree and network_destinations at the egress proxy; tokens and tool_calls are measured by the host where inference and tool permission pass through it, and otherwise enforced by the provider and recorded as claims. Since 1.3.0 the run is budgeted by cost, wall clock and gateway bytes with a per-request burst ceiling, never by call count (design sections 11 and 12): a host at spec 1.3.0 or later sets cost_usd_micros, wall_clock, gateway_bytes and burst, each non-zero, and still sets the deprecated tool_calls for providers of earlier minors; they are unset only in a request from an earlier host. The host measures cost at the egress proxy for inference that passes through it and gateway bytes at the plugin host.
type ExecutionBudget struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// tokens is the model tokens the run may consume.
	Tokens uint32 `protobuf:"varint,1,opt,name=tokens,proto3" json:"tokens,omitempty"`
	// tool_calls is the tool calls the run may make, at most 300; a stream that still reaches the event cap is budget exhaustion (file comment).
	// Deprecated in 1.3.0: a run is budgeted by cost_usd_micros, wall_clock and gateway_bytes with a burst ceiling, never by call count (design sections 11 and 12). Still set by the host and still enforced for the deprecation window.
	ToolCalls uint32 `protobuf:"varint,2,opt,name=tool_calls,json=toolCalls,proto3" json:"tool_calls,omitempty"`
	// files_changed is the worktree files the run may change.
	FilesChanged uint32 `protobuf:"varint,3,opt,name=files_changed,json=filesChanged,proto3" json:"files_changed,omitempty"`
	// lines_changed is the worktree lines the run may change.
	LinesChanged uint32 `protobuf:"varint,4,opt,name=lines_changed,json=linesChanged,proto3" json:"lines_changed,omitempty"`
	// network_destinations is the distinct egress destinations the run may reach.
	NetworkDestinations uint32 `protobuf:"varint,5,opt,name=network_destinations,json=networkDestinations,proto3" json:"network_destinations,omitempty"`
	// cost_usd_micros is the model and tool spend the run may incur, in millionths of a US dollar.
	CostUsdMicros uint64 `protobuf:"varint,6,opt,name=cost_usd_micros,json=costUsdMicros,proto3" json:"cost_usd_micros,omitempty"`
	// wall_clock is the elapsed time the run may take; it is never later than the deadline, which stays the hard bound.
	WallClock *durationpb.Duration `protobuf:"bytes,7,opt,name=wall_clock,json=wallClock,proto3" json:"wall_clock,omitempty"`
	// gateway_bytes is the bytes of tool gateway responses the run may receive.
	GatewayBytes uint64 `protobuf:"varint,8,opt,name=gateway_bytes,json=gatewayBytes,proto3" json:"gateway_bytes,omitempty"`
	// burst is the ceiling of one gateway request.
	Burst         *BurstCeiling `protobuf:"bytes,9,opt,name=burst,proto3" json:"burst,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *ExecutionBudget) Reset() {
	*x = ExecutionBudget{}
	mi := &file_numinance_ports_authorexecutor_v1_authorexecutor_proto_msgTypes[7]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ExecutionBudget) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ExecutionBudget) ProtoMessage() {}

func (x *ExecutionBudget) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_authorexecutor_v1_authorexecutor_proto_msgTypes[7]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use ExecutionBudget.ProtoReflect.Descriptor instead.
func (*ExecutionBudget) Descriptor() ([]byte, []int) {
	return file_numinance_ports_authorexecutor_v1_authorexecutor_proto_rawDescGZIP(), []int{7}
}

func (x *ExecutionBudget) GetTokens() uint32 {
	if x != nil {
		return x.Tokens
	}
	return 0
}

func (x *ExecutionBudget) GetToolCalls() uint32 {
	if x != nil {
		return x.ToolCalls
	}
	return 0
}

func (x *ExecutionBudget) GetFilesChanged() uint32 {
	if x != nil {
		return x.FilesChanged
	}
	return 0
}

func (x *ExecutionBudget) GetLinesChanged() uint32 {
	if x != nil {
		return x.LinesChanged
	}
	return 0
}

func (x *ExecutionBudget) GetNetworkDestinations() uint32 {
	if x != nil {
		return x.NetworkDestinations
	}
	return 0
}

func (x *ExecutionBudget) GetCostUsdMicros() uint64 {
	if x != nil {
		return x.CostUsdMicros
	}
	return 0
}

func (x *ExecutionBudget) GetWallClock() *durationpb.Duration {
	if x != nil {
		return x.WallClock
	}
	return nil
}

func (x *ExecutionBudget) GetGatewayBytes() uint64 {
	if x != nil {
		return x.GatewayBytes
	}
	return 0
}

func (x *ExecutionBudget) GetBurst() *BurstCeiling {
	if x != nil {
		return x.Burst
	}
	return nil
}

// BurstCeiling is the most one gateway request may consume; every field is non-zero and at most the run's own budget of the same dimension.
type BurstCeiling struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// cost_usd_micros is the spend of one request, in millionths of a US dollar.
	CostUsdMicros uint64 `protobuf:"varint,1,opt,name=cost_usd_micros,json=costUsdMicros,proto3" json:"cost_usd_micros,omitempty"`
	// wall_clock is the elapsed time of one request.
	WallClock *durationpb.Duration `protobuf:"bytes,2,opt,name=wall_clock,json=wallClock,proto3" json:"wall_clock,omitempty"`
	// bytes is the response bytes of one request.
	Bytes         uint64 `protobuf:"varint,3,opt,name=bytes,proto3" json:"bytes,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *BurstCeiling) Reset() {
	*x = BurstCeiling{}
	mi := &file_numinance_ports_authorexecutor_v1_authorexecutor_proto_msgTypes[8]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *BurstCeiling) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*BurstCeiling) ProtoMessage() {}

func (x *BurstCeiling) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_authorexecutor_v1_authorexecutor_proto_msgTypes[8]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use BurstCeiling.ProtoReflect.Descriptor instead.
func (*BurstCeiling) Descriptor() ([]byte, []int) {
	return file_numinance_ports_authorexecutor_v1_authorexecutor_proto_rawDescGZIP(), []int{8}
}

func (x *BurstCeiling) GetCostUsdMicros() uint64 {
	if x != nil {
		return x.CostUsdMicros
	}
	return 0
}

func (x *BurstCeiling) GetWallClock() *durationpb.Duration {
	if x != nil {
		return x.WallClock
	}
	return nil
}

func (x *BurstCeiling) GetBytes() uint64 {
	if x != nil {
		return x.Bytes
	}
	return 0
}

// ExecutionEvent is one event of the canonical execution stream; the stream rules are in the file comment.
type ExecutionEvent struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// type is required.
	Type ExecutionEventType `protobuf:"varint,1,opt,name=type,proto3,enum=numinance.ports.authorexecutor.v1.ExecutionEventType" json:"type,omitempty"`
	// sequence is the 1-based position of the event in the stream, 1 to 1023.
	Sequence uint64 `protobuf:"varint,2,opt,name=sequence,proto3" json:"sequence,omitempty"`
	// occurred_at is required: when the provider says the event happened; the host's receive time is authoritative.
	OccurredAt *timestamppb.Timestamp `protobuf:"bytes,3,opt,name=occurred_at,json=occurredAt,proto3" json:"occurred_at,omitempty"`
	// subject is set only for these types, and empty for every other: TOOL_INTENT, TOOL_ALLOWED, TOOL_DENIED and TOOL_RESULT a tool name of the run's tool inventory, ^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$; FILE_CHANGED a path in the file comment's grammar, under allowed_paths and present in the host's diff of the worktree; CREDENTIAL_REQUEST a member of credential_capabilities; QUESTION_ASKED (since 1.3.0) the question id the harness assigns, ^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$, unique within the session. Untrusted: the host rejects any other value, scans subjects for issued handles and canaries and redacts them before anything is persisted, and renders them delimited and labelled.
	Subject string `protobuf:"bytes,4,opt,name=subject,proto3" json:"subject,omitempty"`
	// references point at the event's content (a diff, tool input and output, a command log, a test report), unique by artifact_ref, at most 16; each equals the request's task_ref, plan_ref, context_bundle_ref or test_requirements_ref, or names an artifact the host stored for this invocation and handed to the provider, and any other is rejected. plugin/v1 has no upload and hands no such reference yet, so until a plugin/v1 minor adds it only request references occur.
	References    []*v1.Reference `protobuf:"bytes,5,rep,name=references,proto3" json:"references,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *ExecutionEvent) Reset() {
	*x = ExecutionEvent{}
	mi := &file_numinance_ports_authorexecutor_v1_authorexecutor_proto_msgTypes[9]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ExecutionEvent) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ExecutionEvent) ProtoMessage() {}

func (x *ExecutionEvent) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_authorexecutor_v1_authorexecutor_proto_msgTypes[9]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use ExecutionEvent.ProtoReflect.Descriptor instead.
func (*ExecutionEvent) Descriptor() ([]byte, []int) {
	return file_numinance_ports_authorexecutor_v1_authorexecutor_proto_rawDescGZIP(), []int{9}
}

func (x *ExecutionEvent) GetType() ExecutionEventType {
	if x != nil {
		return x.Type
	}
	return ExecutionEventType_EXECUTION_EVENT_TYPE_UNSPECIFIED
}

func (x *ExecutionEvent) GetSequence() uint64 {
	if x != nil {
		return x.Sequence
	}
	return 0
}

func (x *ExecutionEvent) GetOccurredAt() *timestamppb.Timestamp {
	if x != nil {
		return x.OccurredAt
	}
	return nil
}

func (x *ExecutionEvent) GetSubject() string {
	if x != nil {
		return x.Subject
	}
	return ""
}

func (x *ExecutionEvent) GetReferences() []*v1.Reference {
	if x != nil {
		return x.References
	}
	return nil
}

// StartSessionRequest starts one session. The design's workspace and grant are the contract's worktree_ref and grant_id.
type StartSessionRequest struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// session_id is ^sess_[0-9a-f]{32}$, minted by the host; one StartSession per session id.
	SessionId string `protobuf:"bytes,1,opt,name=session_id,json=sessionId,proto3" json:"session_id,omitempty"`
	// mode is required.
	Mode SessionMode `protobuf:"varint,2,opt,name=mode,proto3,enum=numinance.ports.authorexecutor.v1.SessionMode" json:"mode,omitempty"`
	// contract is required: the boundary, acceptance criteria and grant of the session's first run, under every rule of ChangeExecutionRequest (and of PlanRequest in mode PLAN).
	Contract      *ChangeExecutionRequest `protobuf:"bytes,3,opt,name=contract,proto3" json:"contract,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *StartSessionRequest) Reset() {
	*x = StartSessionRequest{}
	mi := &file_numinance_ports_authorexecutor_v1_authorexecutor_proto_msgTypes[10]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *StartSessionRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*StartSessionRequest) ProtoMessage() {}

func (x *StartSessionRequest) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_authorexecutor_v1_authorexecutor_proto_msgTypes[10]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use StartSessionRequest.ProtoReflect.Descriptor instead.
func (*StartSessionRequest) Descriptor() ([]byte, []int) {
	return file_numinance_ports_authorexecutor_v1_authorexecutor_proto_rawDescGZIP(), []int{10}
}

func (x *StartSessionRequest) GetSessionId() string {
	if x != nil {
		return x.SessionId
	}
	return ""
}

func (x *StartSessionRequest) GetMode() SessionMode {
	if x != nil {
		return x.Mode
	}
	return SessionMode_SESSION_MODE_UNSPECIFIED
}

func (x *StartSessionRequest) GetContract() *ChangeExecutionRequest {
	if x != nil {
		return x.Contract
	}
	return nil
}

// StartSessionResponse carries one event of a StartSession stream.
type StartSessionResponse struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// session_id echoes the request on every message.
	SessionId string `protobuf:"bytes,1,opt,name=session_id,json=sessionId,proto3" json:"session_id,omitempty"`
	// event is required.
	Event         *ExecutionEvent `protobuf:"bytes,2,opt,name=event,proto3" json:"event,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *StartSessionResponse) Reset() {
	*x = StartSessionResponse{}
	mi := &file_numinance_ports_authorexecutor_v1_authorexecutor_proto_msgTypes[11]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *StartSessionResponse) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*StartSessionResponse) ProtoMessage() {}

func (x *StartSessionResponse) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_authorexecutor_v1_authorexecutor_proto_msgTypes[11]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use StartSessionResponse.ProtoReflect.Descriptor instead.
func (*StartSessionResponse) Descriptor() ([]byte, []int) {
	return file_numinance_ports_authorexecutor_v1_authorexecutor_proto_rawDescGZIP(), []int{11}
}

func (x *StartSessionResponse) GetSessionId() string {
	if x != nil {
		return x.SessionId
	}
	return ""
}

func (x *StartSessionResponse) GetEvent() *ExecutionEvent {
	if x != nil {
		return x.Event
	}
	return nil
}

// GetPlanRequest names a session.
type GetPlanRequest struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// session_id is ^sess_[0-9a-f]{32}$.
	SessionId     string `protobuf:"bytes,1,opt,name=session_id,json=sessionId,proto3" json:"session_id,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *GetPlanRequest) Reset() {
	*x = GetPlanRequest{}
	mi := &file_numinance_ports_authorexecutor_v1_authorexecutor_proto_msgTypes[12]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *GetPlanRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*GetPlanRequest) ProtoMessage() {}

func (x *GetPlanRequest) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_authorexecutor_v1_authorexecutor_proto_msgTypes[12]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use GetPlanRequest.ProtoReflect.Descriptor instead.
func (*GetPlanRequest) Descriptor() ([]byte, []int) {
	return file_numinance_ports_authorexecutor_v1_authorexecutor_proto_rawDescGZIP(), []int{12}
}

func (x *GetPlanRequest) GetSessionId() string {
	if x != nil {
		return x.SessionId
	}
	return ""
}

// GetPlanResponse is the plan of a session.
type GetPlanResponse struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// plan_ref is the plan document the host stored for the session; its content is untrusted until the Engine parses and freezes it.
	PlanRef       *v1.Reference `protobuf:"bytes,1,opt,name=plan_ref,json=planRef,proto3" json:"plan_ref,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *GetPlanResponse) Reset() {
	*x = GetPlanResponse{}
	mi := &file_numinance_ports_authorexecutor_v1_authorexecutor_proto_msgTypes[13]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *GetPlanResponse) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*GetPlanResponse) ProtoMessage() {}

func (x *GetPlanResponse) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_authorexecutor_v1_authorexecutor_proto_msgTypes[13]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use GetPlanResponse.ProtoReflect.Descriptor instead.
func (*GetPlanResponse) Descriptor() ([]byte, []int) {
	return file_numinance_ports_authorexecutor_v1_authorexecutor_proto_rawDescGZIP(), []int{13}
}

func (x *GetPlanResponse) GetPlanRef() *v1.Reference {
	if x != nil {
		return x.PlanRef
	}
	return nil
}

// ResumeRequest continues a session as a new run.
type ResumeRequest struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// session_id is ^sess_[0-9a-f]{32}$, a session the adapter holds.
	SessionId string `protobuf:"bytes,1,opt,name=session_id,json=sessionId,proto3" json:"session_id,omitempty"`
	// mode is required.
	Mode SessionMode `protobuf:"varint,2,opt,name=mode,proto3,enum=numinance.ports.authorexecutor.v1.SessionMode" json:"mode,omitempty"`
	// contract is required: the contract of the new run, with a run_id never dispatched before and the grant the run acts under (the design's grant_id), under every rule of ChangeExecutionRequest; its change_id is the session's.
	Contract      *ChangeExecutionRequest `protobuf:"bytes,3,opt,name=contract,proto3" json:"contract,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *ResumeRequest) Reset() {
	*x = ResumeRequest{}
	mi := &file_numinance_ports_authorexecutor_v1_authorexecutor_proto_msgTypes[14]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ResumeRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ResumeRequest) ProtoMessage() {}

func (x *ResumeRequest) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_authorexecutor_v1_authorexecutor_proto_msgTypes[14]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use ResumeRequest.ProtoReflect.Descriptor instead.
func (*ResumeRequest) Descriptor() ([]byte, []int) {
	return file_numinance_ports_authorexecutor_v1_authorexecutor_proto_rawDescGZIP(), []int{14}
}

func (x *ResumeRequest) GetSessionId() string {
	if x != nil {
		return x.SessionId
	}
	return ""
}

func (x *ResumeRequest) GetMode() SessionMode {
	if x != nil {
		return x.Mode
	}
	return SessionMode_SESSION_MODE_UNSPECIFIED
}

func (x *ResumeRequest) GetContract() *ChangeExecutionRequest {
	if x != nil {
		return x.Contract
	}
	return nil
}

// ResumeResponse carries one event of a Resume stream.
type ResumeResponse struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// session_id echoes the request on every message.
	SessionId string `protobuf:"bytes,1,opt,name=session_id,json=sessionId,proto3" json:"session_id,omitempty"`
	// event is required.
	Event         *ExecutionEvent `protobuf:"bytes,2,opt,name=event,proto3" json:"event,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *ResumeResponse) Reset() {
	*x = ResumeResponse{}
	mi := &file_numinance_ports_authorexecutor_v1_authorexecutor_proto_msgTypes[15]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ResumeResponse) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ResumeResponse) ProtoMessage() {}

func (x *ResumeResponse) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_authorexecutor_v1_authorexecutor_proto_msgTypes[15]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use ResumeResponse.ProtoReflect.Descriptor instead.
func (*ResumeResponse) Descriptor() ([]byte, []int) {
	return file_numinance_ports_authorexecutor_v1_authorexecutor_proto_rawDescGZIP(), []int{15}
}

func (x *ResumeResponse) GetSessionId() string {
	if x != nil {
		return x.SessionId
	}
	return ""
}

func (x *ResumeResponse) GetEvent() *ExecutionEvent {
	if x != nil {
		return x.Event
	}
	return nil
}

// SteerRequest is one piece of human guidance for a running session.
type SteerRequest struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// session_id is ^sess_[0-9a-f]{32}$, a running session.
	SessionId string `protobuf:"bytes,1,opt,name=session_id,json=sessionId,proto3" json:"session_id,omitempty"`
	// message_ref is required: the guidance text the host stored; the provider may resolve it.
	MessageRef *v1.Reference `protobuf:"bytes,2,opt,name=message_ref,json=messageRef,proto3" json:"message_ref,omitempty"`
	// principal is required: the name of the human principal who steers, verified by the host, printable, at most 256 bytes.
	Principal     string `protobuf:"bytes,3,opt,name=principal,proto3" json:"principal,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *SteerRequest) Reset() {
	*x = SteerRequest{}
	mi := &file_numinance_ports_authorexecutor_v1_authorexecutor_proto_msgTypes[16]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *SteerRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*SteerRequest) ProtoMessage() {}

func (x *SteerRequest) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_authorexecutor_v1_authorexecutor_proto_msgTypes[16]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use SteerRequest.ProtoReflect.Descriptor instead.
func (*SteerRequest) Descriptor() ([]byte, []int) {
	return file_numinance_ports_authorexecutor_v1_authorexecutor_proto_rawDescGZIP(), []int{16}
}

func (x *SteerRequest) GetSessionId() string {
	if x != nil {
		return x.SessionId
	}
	return ""
}

func (x *SteerRequest) GetMessageRef() *v1.Reference {
	if x != nil {
		return x.MessageRef
	}
	return nil
}

func (x *SteerRequest) GetPrincipal() string {
	if x != nil {
		return x.Principal
	}
	return ""
}

// SteerResponse acknowledges delivery.
type SteerResponse struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// delivered is true when the harness accepted the guidance into the running session.
	Delivered     bool `protobuf:"varint,1,opt,name=delivered,proto3" json:"delivered,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *SteerResponse) Reset() {
	*x = SteerResponse{}
	mi := &file_numinance_ports_authorexecutor_v1_authorexecutor_proto_msgTypes[17]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *SteerResponse) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*SteerResponse) ProtoMessage() {}

func (x *SteerResponse) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_authorexecutor_v1_authorexecutor_proto_msgTypes[17]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use SteerResponse.ProtoReflect.Descriptor instead.
func (*SteerResponse) Descriptor() ([]byte, []int) {
	return file_numinance_ports_authorexecutor_v1_authorexecutor_proto_rawDescGZIP(), []int{17}
}

func (x *SteerResponse) GetDelivered() bool {
	if x != nil {
		return x.Delivered
	}
	return false
}

// AnswerRequest is a human answer to one question of a session.
type AnswerRequest struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// session_id is ^sess_[0-9a-f]{32}$, the session that asked.
	SessionId string `protobuf:"bytes,1,opt,name=session_id,json=sessionId,proto3" json:"session_id,omitempty"`
	// question_id is required: the subject of the session's QUESTION_ASKED event.
	QuestionId string `protobuf:"bytes,2,opt,name=question_id,json=questionId,proto3" json:"question_id,omitempty"`
	// answer_ref is required: the answer text the host stored; the provider may resolve it.
	AnswerRef *v1.Reference `protobuf:"bytes,3,opt,name=answer_ref,json=answerRef,proto3" json:"answer_ref,omitempty"`
	// principal is required: the name of the human principal who answers, verified by the host, printable, at most 256 bytes.
	Principal     string `protobuf:"bytes,4,opt,name=principal,proto3" json:"principal,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *AnswerRequest) Reset() {
	*x = AnswerRequest{}
	mi := &file_numinance_ports_authorexecutor_v1_authorexecutor_proto_msgTypes[18]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *AnswerRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*AnswerRequest) ProtoMessage() {}

func (x *AnswerRequest) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_authorexecutor_v1_authorexecutor_proto_msgTypes[18]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use AnswerRequest.ProtoReflect.Descriptor instead.
func (*AnswerRequest) Descriptor() ([]byte, []int) {
	return file_numinance_ports_authorexecutor_v1_authorexecutor_proto_rawDescGZIP(), []int{18}
}

func (x *AnswerRequest) GetSessionId() string {
	if x != nil {
		return x.SessionId
	}
	return ""
}

func (x *AnswerRequest) GetQuestionId() string {
	if x != nil {
		return x.QuestionId
	}
	return ""
}

func (x *AnswerRequest) GetAnswerRef() *v1.Reference {
	if x != nil {
		return x.AnswerRef
	}
	return nil
}

func (x *AnswerRequest) GetPrincipal() string {
	if x != nil {
		return x.Principal
	}
	return ""
}

// AnswerResponse acknowledges delivery.
type AnswerResponse struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// delivered is true when the harness accepted the answer.
	Delivered     bool `protobuf:"varint,1,opt,name=delivered,proto3" json:"delivered,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *AnswerResponse) Reset() {
	*x = AnswerResponse{}
	mi := &file_numinance_ports_authorexecutor_v1_authorexecutor_proto_msgTypes[19]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *AnswerResponse) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*AnswerResponse) ProtoMessage() {}

func (x *AnswerResponse) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_authorexecutor_v1_authorexecutor_proto_msgTypes[19]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use AnswerResponse.ProtoReflect.Descriptor instead.
func (*AnswerResponse) Descriptor() ([]byte, []int) {
	return file_numinance_ports_authorexecutor_v1_authorexecutor_proto_rawDescGZIP(), []int{19}
}

func (x *AnswerResponse) GetDelivered() bool {
	if x != nil {
		return x.Delivered
	}
	return false
}

// ApproveRequest carries the recorded decision on one pending approval of a session.
type ApproveRequest struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// session_id is ^sess_[0-9a-f]{32}$, the session that waits.
	SessionId string `protobuf:"bytes,1,opt,name=session_id,json=sessionId,proto3" json:"session_id,omitempty"`
	// approval_ref is required: the approval the session waits on, ^apr_[0-9a-f]{32}$.
	ApprovalRef string `protobuf:"bytes,2,opt,name=approval_ref,json=approvalRef,proto3" json:"approval_ref,omitempty"`
	// decision_id is required: the recorded decision, ^dec_[0-9a-f]{32}$.
	DecisionId string `protobuf:"bytes,3,opt,name=decision_id,json=decisionId,proto3" json:"decision_id,omitempty"`
	// outcome is required: DECISION_OUTCOME_ALLOW or DECISION_OUTCOME_DENY, as the decision recorded it; any other value is rejected.
	Outcome       v1.DecisionOutcome `protobuf:"varint,4,opt,name=outcome,proto3,enum=numinance.types.v1.DecisionOutcome" json:"outcome,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *ApproveRequest) Reset() {
	*x = ApproveRequest{}
	mi := &file_numinance_ports_authorexecutor_v1_authorexecutor_proto_msgTypes[20]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ApproveRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ApproveRequest) ProtoMessage() {}

func (x *ApproveRequest) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_authorexecutor_v1_authorexecutor_proto_msgTypes[20]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use ApproveRequest.ProtoReflect.Descriptor instead.
func (*ApproveRequest) Descriptor() ([]byte, []int) {
	return file_numinance_ports_authorexecutor_v1_authorexecutor_proto_rawDescGZIP(), []int{20}
}

func (x *ApproveRequest) GetSessionId() string {
	if x != nil {
		return x.SessionId
	}
	return ""
}

func (x *ApproveRequest) GetApprovalRef() string {
	if x != nil {
		return x.ApprovalRef
	}
	return ""
}

func (x *ApproveRequest) GetDecisionId() string {
	if x != nil {
		return x.DecisionId
	}
	return ""
}

func (x *ApproveRequest) GetOutcome() v1.DecisionOutcome {
	if x != nil {
		return x.Outcome
	}
	return v1.DecisionOutcome(0)
}

// ApproveResponse acknowledges delivery.
type ApproveResponse struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// delivered is true when the harness accepted the decision.
	Delivered     bool `protobuf:"varint,1,opt,name=delivered,proto3" json:"delivered,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *ApproveResponse) Reset() {
	*x = ApproveResponse{}
	mi := &file_numinance_ports_authorexecutor_v1_authorexecutor_proto_msgTypes[21]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ApproveResponse) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ApproveResponse) ProtoMessage() {}

func (x *ApproveResponse) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_authorexecutor_v1_authorexecutor_proto_msgTypes[21]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use ApproveResponse.ProtoReflect.Descriptor instead.
func (*ApproveResponse) Descriptor() ([]byte, []int) {
	return file_numinance_ports_authorexecutor_v1_authorexecutor_proto_rawDescGZIP(), []int{21}
}

func (x *ApproveResponse) GetDelivered() bool {
	if x != nil {
		return x.Delivered
	}
	return false
}

// InterruptRequest names a session to stop.
type InterruptRequest struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// session_id is ^sess_[0-9a-f]{32}$.
	SessionId     string `protobuf:"bytes,1,opt,name=session_id,json=sessionId,proto3" json:"session_id,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *InterruptRequest) Reset() {
	*x = InterruptRequest{}
	mi := &file_numinance_ports_authorexecutor_v1_authorexecutor_proto_msgTypes[22]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *InterruptRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*InterruptRequest) ProtoMessage() {}

func (x *InterruptRequest) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_authorexecutor_v1_authorexecutor_proto_msgTypes[22]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use InterruptRequest.ProtoReflect.Descriptor instead.
func (*InterruptRequest) Descriptor() ([]byte, []int) {
	return file_numinance_ports_authorexecutor_v1_authorexecutor_proto_rawDescGZIP(), []int{22}
}

func (x *InterruptRequest) GetSessionId() string {
	if x != nil {
		return x.SessionId
	}
	return ""
}

// InterruptResponse acknowledges the request.
type InterruptResponse struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// accepted is true when the session is stopping or already stopped.
	Accepted      bool `protobuf:"varint,1,opt,name=accepted,proto3" json:"accepted,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *InterruptResponse) Reset() {
	*x = InterruptResponse{}
	mi := &file_numinance_ports_authorexecutor_v1_authorexecutor_proto_msgTypes[23]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *InterruptResponse) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*InterruptResponse) ProtoMessage() {}

func (x *InterruptResponse) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_authorexecutor_v1_authorexecutor_proto_msgTypes[23]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use InterruptResponse.ProtoReflect.Descriptor instead.
func (*InterruptResponse) Descriptor() ([]byte, []int) {
	return file_numinance_ports_authorexecutor_v1_authorexecutor_proto_rawDescGZIP(), []int{23}
}

func (x *InterruptResponse) GetAccepted() bool {
	if x != nil {
		return x.Accepted
	}
	return false
}

// CheckpointRequest names a session to snapshot.
type CheckpointRequest struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// session_id is ^sess_[0-9a-f]{32}$.
	SessionId     string `protobuf:"bytes,1,opt,name=session_id,json=sessionId,proto3" json:"session_id,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *CheckpointRequest) Reset() {
	*x = CheckpointRequest{}
	mi := &file_numinance_ports_authorexecutor_v1_authorexecutor_proto_msgTypes[24]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *CheckpointRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*CheckpointRequest) ProtoMessage() {}

func (x *CheckpointRequest) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_authorexecutor_v1_authorexecutor_proto_msgTypes[24]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use CheckpointRequest.ProtoReflect.Descriptor instead.
func (*CheckpointRequest) Descriptor() ([]byte, []int) {
	return file_numinance_ports_authorexecutor_v1_authorexecutor_proto_rawDescGZIP(), []int{24}
}

func (x *CheckpointRequest) GetSessionId() string {
	if x != nil {
		return x.SessionId
	}
	return ""
}

// CheckpointResponse names the snapshot.
type CheckpointResponse struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// snapshot_ref is the workspace snapshot the host stored.
	SnapshotRef   *v1.Reference `protobuf:"bytes,1,opt,name=snapshot_ref,json=snapshotRef,proto3" json:"snapshot_ref,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *CheckpointResponse) Reset() {
	*x = CheckpointResponse{}
	mi := &file_numinance_ports_authorexecutor_v1_authorexecutor_proto_msgTypes[25]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *CheckpointResponse) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*CheckpointResponse) ProtoMessage() {}

func (x *CheckpointResponse) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_authorexecutor_v1_authorexecutor_proto_msgTypes[25]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use CheckpointResponse.ProtoReflect.Descriptor instead.
func (*CheckpointResponse) Descriptor() ([]byte, []int) {
	return file_numinance_ports_authorexecutor_v1_authorexecutor_proto_rawDescGZIP(), []int{25}
}

func (x *CheckpointResponse) GetSnapshotRef() *v1.Reference {
	if x != nil {
		return x.SnapshotRef
	}
	return nil
}

var File_numinance_ports_authorexecutor_v1_authorexecutor_proto protoreflect.FileDescriptor

const file_numinance_ports_authorexecutor_v1_authorexecutor_proto_rawDesc = "" +
	"\n" +
	"6numinance/ports/authorexecutor/v1/authorexecutor.proto\x12!numinance.ports.authorexecutor.v1\x1a\x1egoogle/protobuf/duration.proto\x1a\x1fgoogle/protobuf/timestamp.proto\x1a*numinance/annotations/v1/annotations.proto\x1a\x1enuminance/types/v1/types.proto\"\x15\n" +
	"\x13CapabilitiesRequest\"o\n" +
	"\x14CapabilitiesResponse\x12W\n" +
	"\fcapabilities\x18\x01 \x03(\x0e2&.numinance.types.v1.ExecutorCapabilityB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\fcapabilities\"\xba\x01\n" +
	"\x0eExecuteRequest\x12\xa7\x01\n" +
	"\arequest\x18\x01 \x01(\v29.numinance.ports.authorexecutor.v1.ChangeExecutionRequestBR\x92\xb5\x18N\n" +
	"\x051.0.0\x12\x051.3.0\x1a>numinance.ports.authorexecutor.v1.StartSessionRequest.contractR\arequest\"\xb7\x01\n" +
	"\vPlanRequest\x12\xa7\x01\n" +
	"\arequest\x18\x01 \x01(\v29.numinance.ports.authorexecutor.v1.ChangeExecutionRequestBR\x92\xb5\x18N\n" +
	"\x051.0.0\x12\x051.3.0\x1a>numinance.ports.authorexecutor.v1.StartSessionRequest.contractR\arequest\"d\n" +
	"\fPlanResponse\x12T\n" +
	"\x05event\x18\x01 \x01(\v21.numinance.ports.authorexecutor.v1.ExecutionEventB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\x05event\"g\n" +
	"\x0fExecuteResponse\x12T\n" +
	"\x05event\x18\x01 \x01(\v21.numinance.ports.authorexecutor.v1.ExecutionEventB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\x05event\"\xeb\r\n" +
	"\x16ChangeExecutionRequest\x12(\n" +
	"\tchange_id\x18\x01 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\bchangeId\x12-\n" +
	"\fwork_unit_id\x18\x02 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\n" +
	"workUnitId\x12\"\n" +
	"\x06run_id\x18\x03 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\x05runId\x12&\n" +
	"\bgrant_id\x18\x04 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\agrantId\x12T\n" +
	"\x11repository_digest\x18\x05 \x01(\v2\x1a.numinance.types.v1.DigestB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\x10repositoryDigest\x12O\n" +
	"\fworktree_ref\x18\x06 \x01(\v2\x1d.numinance.types.v1.ReferenceB\r\x92\xb5\x18\t\n" +
	"\x051.0.0(\x01R\vworktreeRef\x12E\n" +
	"\btask_ref\x18\a \x01(\v2\x1d.numinance.types.v1.ReferenceB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\ataskRef\x12E\n" +
	"\bplan_ref\x18\b \x01(\v2\x1d.numinance.types.v1.ReferenceB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\aplanRef\x12X\n" +
	"\x12context_bundle_ref\x18\t \x01(\v2\x1d.numinance.types.v1.ReferenceB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\x10contextBundleRef\x12,\n" +
	"\vexecutor_id\x18\n" +
	" \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\n" +
	"executorId\x12&\n" +
	"\bmodel_id\x18\v \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\amodelId\x120\n" +
	"\rallowed_paths\x18\f \x03(\tB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\fallowedPaths\x12.\n" +
	"\fdenied_paths\x18\r \x03(\tB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\vdeniedPaths\x12f\n" +
	"\x14allowed_capabilities\x18\x0e \x03(\x0e2&.numinance.types.v1.ExecutorCapabilityB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\x13allowedCapabilities\x12Z\n" +
	"\x12network_policy_ref\x18\x0f \x01(\v2\x1d.numinance.types.v1.ReferenceB\r\x92\xb5\x18\t\n" +
	"\x051.0.0(\x01R\x10networkPolicyRef\x12D\n" +
	"\x17credential_capabilities\x18\x10 \x03(\tB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\x16credentialCapabilities\x12W\n" +
	"\x06budget\x18\x11 \x01(\v22.numinance.ports.authorexecutor.v1.ExecutionBudgetB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\x06budget\x12C\n" +
	"\bdeadline\x18\x12 \x01(\v2\x1a.google.protobuf.TimestampB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\bdeadline\x12^\n" +
	"\x15test_requirements_ref\x18\x13 \x01(\v2\x1d.numinance.types.v1.ReferenceB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\x13testRequirementsRef\x12<\n" +
	"\x13protected_resources\x18\x14 \x03(\tB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\x12protectedResources\x12V\n" +
	"\x12environment_digest\x18\x15 \x01(\v2\x1a.numinance.types.v1.DigestB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\x11environmentDigest\x12L\n" +
	"\rpolicy_digest\x18\x16 \x01(\v2\x1a.numinance.types.v1.DigestB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\fpolicyDigest\x12N\n" +
	"\x0eprofile_digest\x18\x17 \x01(\v2\x1a.numinance.types.v1.DigestB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\rprofileDigest\x12M\n" +
	"\ffindings_ref\x18\x18 \x01(\v2\x1d.numinance.types.v1.ReferenceB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\vfindingsRef\x12Z\n" +
	"\x13review_findings_ref\x18\x19 \x01(\v2\x1d.numinance.types.v1.ReferenceB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\x11reviewFindingsRef\"\xd2\x04\n" +
	"\x0fExecutionBudget\x12#\n" +
	"\x06tokens\x18\x01 \x01(\rB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\x06tokens\x12t\n" +
	"\n" +
	"tool_calls\x18\x02 \x01(\rBU\x92\xb5\x18Q\n" +
	"\x051.0.0\x12\x051.3.0\x1aAnuminance.ports.authorexecutor.v1.ExecutionBudget.cost_usd_microsR\ttoolCalls\x120\n" +
	"\rfiles_changed\x18\x03 \x01(\rB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\ffilesChanged\x120\n" +
	"\rlines_changed\x18\x04 \x01(\rB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\flinesChanged\x12>\n" +
	"\x14network_destinations\x18\x05 \x01(\rB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\x13networkDestinations\x123\n" +
	"\x0fcost_usd_micros\x18\x06 \x01(\x04B\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\rcostUsdMicros\x12E\n" +
	"\n" +
	"wall_clock\x18\a \x01(\v2\x19.google.protobuf.DurationB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\twallClock\x120\n" +
	"\rgateway_bytes\x18\b \x01(\x04B\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\fgatewayBytes\x12R\n" +
	"\x05burst\x18\t \x01(\v2/.numinance.ports.authorexecutor.v1.BurstCeilingB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\x05burst\"\xad\x01\n" +
	"\fBurstCeiling\x123\n" +
	"\x0fcost_usd_micros\x18\x01 \x01(\x04B\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\rcostUsdMicros\x12E\n" +
	"\n" +
	"wall_clock\x18\x02 \x01(\v2\x19.google.protobuf.DurationB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\twallClock\x12!\n" +
	"\x05bytes\x18\x03 \x01(\x04B\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\x05bytes\"\xce\x02\n" +
	"\x0eExecutionEvent\x12V\n" +
	"\x04type\x18\x01 \x01(\x0e25.numinance.ports.authorexecutor.v1.ExecutionEventTypeB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\x04type\x12'\n" +
	"\bsequence\x18\x02 \x01(\x04B\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\bsequence\x12H\n" +
	"\voccurred_at\x18\x03 \x01(\v2\x1a.google.protobuf.TimestampB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\n" +
	"occurredAt\x12%\n" +
	"\asubject\x18\x04 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\asubject\x12J\n" +
	"\n" +
	"references\x18\x05 \x03(\v2\x1d.numinance.types.v1.ReferenceB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\n" +
	"references\"\xf6\x01\n" +
	"\x13StartSessionRequest\x12*\n" +
	"\n" +
	"session_id\x18\x01 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\tsessionId\x12O\n" +
	"\x04mode\x18\x02 \x01(\x0e2..numinance.ports.authorexecutor.v1.SessionModeB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\x04mode\x12b\n" +
	"\bcontract\x18\x03 \x01(\v29.numinance.ports.authorexecutor.v1.ChangeExecutionRequestB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\bcontract\"\x98\x01\n" +
	"\x14StartSessionResponse\x12*\n" +
	"\n" +
	"session_id\x18\x01 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\tsessionId\x12T\n" +
	"\x05event\x18\x02 \x01(\v21.numinance.ports.authorexecutor.v1.ExecutionEventB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\x05event\"<\n" +
	"\x0eGetPlanRequest\x12*\n" +
	"\n" +
	"session_id\x18\x01 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\tsessionId\"X\n" +
	"\x0fGetPlanResponse\x12E\n" +
	"\bplan_ref\x18\x01 \x01(\v2\x1d.numinance.types.v1.ReferenceB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\aplanRef\"\xf0\x01\n" +
	"\rResumeRequest\x12*\n" +
	"\n" +
	"session_id\x18\x01 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\tsessionId\x12O\n" +
	"\x04mode\x18\x02 \x01(\x0e2..numinance.ports.authorexecutor.v1.SessionModeB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\x04mode\x12b\n" +
	"\bcontract\x18\x03 \x01(\v29.numinance.ports.authorexecutor.v1.ChangeExecutionRequestB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\bcontract\"\x92\x01\n" +
	"\x0eResumeResponse\x12*\n" +
	"\n" +
	"session_id\x18\x01 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\tsessionId\x12T\n" +
	"\x05event\x18\x02 \x01(\v21.numinance.ports.authorexecutor.v1.ExecutionEventB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\x05event\"\xb4\x01\n" +
	"\fSteerRequest\x12*\n" +
	"\n" +
	"session_id\x18\x01 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\tsessionId\x12K\n" +
	"\vmessage_ref\x18\x02 \x01(\v2\x1d.numinance.types.v1.ReferenceB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\n" +
	"messageRef\x12+\n" +
	"\tprincipal\x18\x03 \x01(\tB\r\x92\xb5\x18\t\n" +
	"\x051.3.0 \x01R\tprincipal\":\n" +
	"\rSteerResponse\x12)\n" +
	"\tdelivered\x18\x01 \x01(\bB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\tdelivered\"\xe1\x01\n" +
	"\rAnswerRequest\x12*\n" +
	"\n" +
	"session_id\x18\x01 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\tsessionId\x12,\n" +
	"\vquestion_id\x18\x02 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\n" +
	"questionId\x12I\n" +
	"\n" +
	"answer_ref\x18\x03 \x01(\v2\x1d.numinance.types.v1.ReferenceB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\tanswerRef\x12+\n" +
	"\tprincipal\x18\x04 \x01(\tB\r\x92\xb5\x18\t\n" +
	"\x051.3.0 \x01R\tprincipal\";\n" +
	"\x0eAnswerResponse\x12)\n" +
	"\tdelivered\x18\x01 \x01(\bB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\tdelivered\"\xe6\x01\n" +
	"\x0eApproveRequest\x12*\n" +
	"\n" +
	"session_id\x18\x01 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\tsessionId\x12.\n" +
	"\fapproval_ref\x18\x02 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\vapprovalRef\x12,\n" +
	"\vdecision_id\x18\x03 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\n" +
	"decisionId\x12J\n" +
	"\aoutcome\x18\x04 \x01(\x0e2#.numinance.types.v1.DecisionOutcomeB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\aoutcome\"<\n" +
	"\x0fApproveResponse\x12)\n" +
	"\tdelivered\x18\x01 \x01(\bB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\tdelivered\">\n" +
	"\x10InterruptRequest\x12*\n" +
	"\n" +
	"session_id\x18\x01 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\tsessionId\"<\n" +
	"\x11InterruptResponse\x12'\n" +
	"\baccepted\x18\x01 \x01(\bB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\baccepted\"?\n" +
	"\x11CheckpointRequest\x12*\n" +
	"\n" +
	"session_id\x18\x01 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\tsessionId\"c\n" +
	"\x12CheckpointResponse\x12M\n" +
	"\fsnapshot_ref\x18\x01 \x01(\v2\x1d.numinance.types.v1.ReferenceB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\vsnapshotRef*\\\n" +
	"\vSessionMode\x12\x1c\n" +
	"\x18SESSION_MODE_UNSPECIFIED\x10\x00\x12\x15\n" +
	"\x11SESSION_MODE_PLAN\x10\x01\x12\x18\n" +
	"\x14SESSION_MODE_EXECUTE\x10\x02*\xde\a\n" +
	"\x12ExecutionEventType\x12$\n" +
	" EXECUTION_EVENT_TYPE_UNSPECIFIED\x10\x00\x12*\n" +
	"&EXECUTION_EVENT_TYPE_EXECUTION_STARTED\x10\x01\x12&\n" +
	"\"EXECUTION_EVENT_TYPE_PLAN_ACCEPTED\x10\x02\x12$\n" +
	" EXECUTION_EVENT_TYPE_TOOL_INTENT\x10\x03\x12%\n" +
	"!EXECUTION_EVENT_TYPE_TOOL_ALLOWED\x10\x04\x12$\n" +
	" EXECUTION_EVENT_TYPE_TOOL_DENIED\x10\x05\x12$\n" +
	" EXECUTION_EVENT_TYPE_TOOL_RESULT\x10\x06\x12%\n" +
	"!EXECUTION_EVENT_TYPE_FILE_CHANGED\x10\a\x12)\n" +
	"%EXECUTION_EVENT_TYPE_COMMAND_EXECUTED\x10\b\x12(\n" +
	"$EXECUTION_EVENT_TYPE_NETWORK_REQUEST\x10\t\x12+\n" +
	"'EXECUTION_EVENT_TYPE_CREDENTIAL_REQUEST\x10\n" +
	"\x12$\n" +
	" EXECUTION_EVENT_TYPE_TEST_RESULT\x10\v\x12#\n" +
	"\x1fEXECUTION_EVENT_TYPE_CHECKPOINT\x10\f\x12%\n" +
	"!EXECUTION_EVENT_TYPE_BUDGET_EVENT\x10\r\x12,\n" +
	"(EXECUTION_EVENT_TYPE_EXECUTION_COMPLETED\x10\x0e\x12)\n" +
	"%EXECUTION_EVENT_TYPE_EXECUTION_FAILED\x10\x0f\x12(\n" +
	"$EXECUTION_EVENT_TYPE_SESSION_STARTED\x10\x10\x12&\n" +
	"\"EXECUTION_EVENT_TYPE_PLAN_PRODUCED\x10\x11\x12$\n" +
	" EXECUTION_EVENT_TYPE_COST_UPDATE\x10\x12\x12'\n" +
	"#EXECUTION_EVENT_TYPE_QUESTION_ASKED\x10\x13\x12'\n" +
	"#EXECUTION_EVENT_TYPE_STEER_RECEIVED\x10\x14\x12'\n" +
	"#EXECUTION_EVENT_TYPE_HUMAN_TAKEOVER\x10\x15\x12(\n" +
	"$EXECUTION_EVENT_TYPE_SESSION_RESUMED\x10\x16\x12$\n" +
	" EXECUTION_EVENT_TYPE_INTERRUPTED\x10\x172\xe0\x12\n" +
	"\x15AuthorExecutorService\x12\xd8\x01\n" +
	"\fCapabilities\x126.numinance.ports.authorexecutor.v1.CapabilitiesRequest\x1a7.numinance.ports.authorexecutor.v1.CapabilitiesResponse\"W\x8a\xb5\x18S\b\x01\x10\x01\x18\x01B\x051.0.0JDReturns the executor capabilities an author executor adapter claims.\x12\xe1\x01\n" +
	"\aExecute\x121.numinance.ports.authorexecutor.v1.ExecuteRequest\x1a2.numinance.ports.authorexecutor.v1.ExecuteResponse\"m\x8a\xb5\x18i\b\x03\x10\x02B\x051.0.0J\\Runs a coding harness for one work unit inside its sandbox and streams the execution events.0\x01\x12\xce\x01\n" +
	"\x04Plan\x12..numinance.ports.authorexecutor.v1.PlanRequest\x1a/.numinance.ports.authorexecutor.v1.PlanResponse\"c\x8a\xb5\x18_\b\x01\x10\x02B\x051.0.0JRRuns a coding harness read-only to plan a change and streams the execution events.0\x01\x12\xfe\x01\n" +
	"\fStartSession\x126.numinance.ports.authorexecutor.v1.StartSessionRequest\x1a7.numinance.ports.authorexecutor.v1.StartSessionResponse\"{\x8a\xb5\x18w\b\x03\x10\x02B\x051.3.0JjStarts a coding harness session for one contract in plan or execute mode and streams the execution events.0\x01\x12\xcf\x01\n" +
	"\aGetPlan\x121.numinance.ports.authorexecutor.v1.GetPlanRequest\x1a2.numinance.ports.authorexecutor.v1.GetPlanResponse\"]\x8a\xb5\x18Y\b\x01\x10\x01\x18\x01B\x051.3.0JJReturns the plan document a planning session of a coding harness produced.\x12\xe8\x01\n" +
	"\x06Resume\x120.numinance.ports.authorexecutor.v1.ResumeRequest\x1a1.numinance.ports.authorexecutor.v1.ResumeResponse\"w\x8a\xb5\x18s\b\x03\x10\x02B\x051.3.0JfResumes an existing coding harness session under a new grant or mode and streams the execution events.0\x01\x12\xbd\x01\n" +
	"\x05Steer\x12/.numinance.ports.authorexecutor.v1.SteerRequest\x1a0.numinance.ports.authorexecutor.v1.SteerResponse\"Q\x8a\xb5\x18M\b\x03\x10\x01\x18\x01B\x051.3.0J>Delivers human guidance into a running coding harness session.\x12\xc7\x01\n" +
	"\x06Answer\x120.numinance.ports.authorexecutor.v1.AnswerRequest\x1a1.numinance.ports.authorexecutor.v1.AnswerResponse\"X\x8a\xb5\x18T\b\x03\x10\x01\x18\x01B\x051.3.0JEDelivers a human answer to a question a coding harness session asked.\x12\xd6\x01\n" +
	"\aApprove\x121.numinance.ports.authorexecutor.v1.ApproveRequest\x1a2.numinance.ports.authorexecutor.v1.ApproveResponse\"d\x8a\xb5\x18`\b\x03\x10\x01\x18\x01B\x051.3.0JQDelivers the recorded decision on a pending approval to a coding harness session.\x12\xd0\x01\n" +
	"\tInterrupt\x123.numinance.ports.authorexecutor.v1.InterruptRequest\x1a4.numinance.ports.authorexecutor.v1.InterruptResponse\"X\x8a\xb5\x18T\b\x02\x10\x01\x18\x01B\x051.3.0JEAsks a running coding harness session to stop at its next safe point.\x12\xc2\x01\n" +
	"\n" +
	"Checkpoint\x124.numinance.ports.authorexecutor.v1.CheckpointRequest\x1a5.numinance.ports.authorexecutor.v1.CheckpointResponse\"G\x8a\xb5\x18C\b\x02\x10\x01\x18\x01B\x051.3.0J4Snapshots the workspace of a coding harness session.B\xc6\x02\n" +
	"%com.numinance.ports.authorexecutor.v1B\x13AuthorexecutorProtoP\x01Zagithub.com/numinance/numinance-spec/sdk/go/gen/numinance/ports/authorexecutor/v1;authorexecutorv1\xa2\x02\x03NPA\xaa\x02!Numinance.Ports.Authorexecutor.V1\xca\x02!Numinance\\Ports\\Authorexecutor\\V1\xe2\x02-Numinance\\Ports\\Authorexecutor\\V1\\GPBMetadata\xea\x02$Numinance::Ports::Authorexecutor::V1b\x06proto3"

var (
	file_numinance_ports_authorexecutor_v1_authorexecutor_proto_rawDescOnce sync.Once
	file_numinance_ports_authorexecutor_v1_authorexecutor_proto_rawDescData []byte
)

func file_numinance_ports_authorexecutor_v1_authorexecutor_proto_rawDescGZIP() []byte {
	file_numinance_ports_authorexecutor_v1_authorexecutor_proto_rawDescOnce.Do(func() {
		file_numinance_ports_authorexecutor_v1_authorexecutor_proto_rawDescData = protoimpl.X.CompressGZIP(unsafe.Slice(unsafe.StringData(file_numinance_ports_authorexecutor_v1_authorexecutor_proto_rawDesc), len(file_numinance_ports_authorexecutor_v1_authorexecutor_proto_rawDesc)))
	})
	return file_numinance_ports_authorexecutor_v1_authorexecutor_proto_rawDescData
}

var file_numinance_ports_authorexecutor_v1_authorexecutor_proto_enumTypes = make([]protoimpl.EnumInfo, 2)
var file_numinance_ports_authorexecutor_v1_authorexecutor_proto_msgTypes = make([]protoimpl.MessageInfo, 26)
var file_numinance_ports_authorexecutor_v1_authorexecutor_proto_goTypes = []any{
	(SessionMode)(0),               // 0: numinance.ports.authorexecutor.v1.SessionMode
	(ExecutionEventType)(0),        // 1: numinance.ports.authorexecutor.v1.ExecutionEventType
	(*CapabilitiesRequest)(nil),    // 2: numinance.ports.authorexecutor.v1.CapabilitiesRequest
	(*CapabilitiesResponse)(nil),   // 3: numinance.ports.authorexecutor.v1.CapabilitiesResponse
	(*ExecuteRequest)(nil),         // 4: numinance.ports.authorexecutor.v1.ExecuteRequest
	(*PlanRequest)(nil),            // 5: numinance.ports.authorexecutor.v1.PlanRequest
	(*PlanResponse)(nil),           // 6: numinance.ports.authorexecutor.v1.PlanResponse
	(*ExecuteResponse)(nil),        // 7: numinance.ports.authorexecutor.v1.ExecuteResponse
	(*ChangeExecutionRequest)(nil), // 8: numinance.ports.authorexecutor.v1.ChangeExecutionRequest
	(*ExecutionBudget)(nil),        // 9: numinance.ports.authorexecutor.v1.ExecutionBudget
	(*BurstCeiling)(nil),           // 10: numinance.ports.authorexecutor.v1.BurstCeiling
	(*ExecutionEvent)(nil),         // 11: numinance.ports.authorexecutor.v1.ExecutionEvent
	(*StartSessionRequest)(nil),    // 12: numinance.ports.authorexecutor.v1.StartSessionRequest
	(*StartSessionResponse)(nil),   // 13: numinance.ports.authorexecutor.v1.StartSessionResponse
	(*GetPlanRequest)(nil),         // 14: numinance.ports.authorexecutor.v1.GetPlanRequest
	(*GetPlanResponse)(nil),        // 15: numinance.ports.authorexecutor.v1.GetPlanResponse
	(*ResumeRequest)(nil),          // 16: numinance.ports.authorexecutor.v1.ResumeRequest
	(*ResumeResponse)(nil),         // 17: numinance.ports.authorexecutor.v1.ResumeResponse
	(*SteerRequest)(nil),           // 18: numinance.ports.authorexecutor.v1.SteerRequest
	(*SteerResponse)(nil),          // 19: numinance.ports.authorexecutor.v1.SteerResponse
	(*AnswerRequest)(nil),          // 20: numinance.ports.authorexecutor.v1.AnswerRequest
	(*AnswerResponse)(nil),         // 21: numinance.ports.authorexecutor.v1.AnswerResponse
	(*ApproveRequest)(nil),         // 22: numinance.ports.authorexecutor.v1.ApproveRequest
	(*ApproveResponse)(nil),        // 23: numinance.ports.authorexecutor.v1.ApproveResponse
	(*InterruptRequest)(nil),       // 24: numinance.ports.authorexecutor.v1.InterruptRequest
	(*InterruptResponse)(nil),      // 25: numinance.ports.authorexecutor.v1.InterruptResponse
	(*CheckpointRequest)(nil),      // 26: numinance.ports.authorexecutor.v1.CheckpointRequest
	(*CheckpointResponse)(nil),     // 27: numinance.ports.authorexecutor.v1.CheckpointResponse
	(v1.ExecutorCapability)(0),     // 28: numinance.types.v1.ExecutorCapability
	(*v1.Digest)(nil),              // 29: numinance.types.v1.Digest
	(*v1.Reference)(nil),           // 30: numinance.types.v1.Reference
	(*timestamppb.Timestamp)(nil),  // 31: google.protobuf.Timestamp
	(*durationpb.Duration)(nil),    // 32: google.protobuf.Duration
	(v1.DecisionOutcome)(0),        // 33: numinance.types.v1.DecisionOutcome
}
var file_numinance_ports_authorexecutor_v1_authorexecutor_proto_depIdxs = []int32{
	28, // 0: numinance.ports.authorexecutor.v1.CapabilitiesResponse.capabilities:type_name -> numinance.types.v1.ExecutorCapability
	8,  // 1: numinance.ports.authorexecutor.v1.ExecuteRequest.request:type_name -> numinance.ports.authorexecutor.v1.ChangeExecutionRequest
	8,  // 2: numinance.ports.authorexecutor.v1.PlanRequest.request:type_name -> numinance.ports.authorexecutor.v1.ChangeExecutionRequest
	11, // 3: numinance.ports.authorexecutor.v1.PlanResponse.event:type_name -> numinance.ports.authorexecutor.v1.ExecutionEvent
	11, // 4: numinance.ports.authorexecutor.v1.ExecuteResponse.event:type_name -> numinance.ports.authorexecutor.v1.ExecutionEvent
	29, // 5: numinance.ports.authorexecutor.v1.ChangeExecutionRequest.repository_digest:type_name -> numinance.types.v1.Digest
	30, // 6: numinance.ports.authorexecutor.v1.ChangeExecutionRequest.worktree_ref:type_name -> numinance.types.v1.Reference
	30, // 7: numinance.ports.authorexecutor.v1.ChangeExecutionRequest.task_ref:type_name -> numinance.types.v1.Reference
	30, // 8: numinance.ports.authorexecutor.v1.ChangeExecutionRequest.plan_ref:type_name -> numinance.types.v1.Reference
	30, // 9: numinance.ports.authorexecutor.v1.ChangeExecutionRequest.context_bundle_ref:type_name -> numinance.types.v1.Reference
	28, // 10: numinance.ports.authorexecutor.v1.ChangeExecutionRequest.allowed_capabilities:type_name -> numinance.types.v1.ExecutorCapability
	30, // 11: numinance.ports.authorexecutor.v1.ChangeExecutionRequest.network_policy_ref:type_name -> numinance.types.v1.Reference
	9,  // 12: numinance.ports.authorexecutor.v1.ChangeExecutionRequest.budget:type_name -> numinance.ports.authorexecutor.v1.ExecutionBudget
	31, // 13: numinance.ports.authorexecutor.v1.ChangeExecutionRequest.deadline:type_name -> google.protobuf.Timestamp
	30, // 14: numinance.ports.authorexecutor.v1.ChangeExecutionRequest.test_requirements_ref:type_name -> numinance.types.v1.Reference
	29, // 15: numinance.ports.authorexecutor.v1.ChangeExecutionRequest.environment_digest:type_name -> numinance.types.v1.Digest
	29, // 16: numinance.ports.authorexecutor.v1.ChangeExecutionRequest.policy_digest:type_name -> numinance.types.v1.Digest
	29, // 17: numinance.ports.authorexecutor.v1.ChangeExecutionRequest.profile_digest:type_name -> numinance.types.v1.Digest
	30, // 18: numinance.ports.authorexecutor.v1.ChangeExecutionRequest.findings_ref:type_name -> numinance.types.v1.Reference
	30, // 19: numinance.ports.authorexecutor.v1.ChangeExecutionRequest.review_findings_ref:type_name -> numinance.types.v1.Reference
	32, // 20: numinance.ports.authorexecutor.v1.ExecutionBudget.wall_clock:type_name -> google.protobuf.Duration
	10, // 21: numinance.ports.authorexecutor.v1.ExecutionBudget.burst:type_name -> numinance.ports.authorexecutor.v1.BurstCeiling
	32, // 22: numinance.ports.authorexecutor.v1.BurstCeiling.wall_clock:type_name -> google.protobuf.Duration
	1,  // 23: numinance.ports.authorexecutor.v1.ExecutionEvent.type:type_name -> numinance.ports.authorexecutor.v1.ExecutionEventType
	31, // 24: numinance.ports.authorexecutor.v1.ExecutionEvent.occurred_at:type_name -> google.protobuf.Timestamp
	30, // 25: numinance.ports.authorexecutor.v1.ExecutionEvent.references:type_name -> numinance.types.v1.Reference
	0,  // 26: numinance.ports.authorexecutor.v1.StartSessionRequest.mode:type_name -> numinance.ports.authorexecutor.v1.SessionMode
	8,  // 27: numinance.ports.authorexecutor.v1.StartSessionRequest.contract:type_name -> numinance.ports.authorexecutor.v1.ChangeExecutionRequest
	11, // 28: numinance.ports.authorexecutor.v1.StartSessionResponse.event:type_name -> numinance.ports.authorexecutor.v1.ExecutionEvent
	30, // 29: numinance.ports.authorexecutor.v1.GetPlanResponse.plan_ref:type_name -> numinance.types.v1.Reference
	0,  // 30: numinance.ports.authorexecutor.v1.ResumeRequest.mode:type_name -> numinance.ports.authorexecutor.v1.SessionMode
	8,  // 31: numinance.ports.authorexecutor.v1.ResumeRequest.contract:type_name -> numinance.ports.authorexecutor.v1.ChangeExecutionRequest
	11, // 32: numinance.ports.authorexecutor.v1.ResumeResponse.event:type_name -> numinance.ports.authorexecutor.v1.ExecutionEvent
	30, // 33: numinance.ports.authorexecutor.v1.SteerRequest.message_ref:type_name -> numinance.types.v1.Reference
	30, // 34: numinance.ports.authorexecutor.v1.AnswerRequest.answer_ref:type_name -> numinance.types.v1.Reference
	33, // 35: numinance.ports.authorexecutor.v1.ApproveRequest.outcome:type_name -> numinance.types.v1.DecisionOutcome
	30, // 36: numinance.ports.authorexecutor.v1.CheckpointResponse.snapshot_ref:type_name -> numinance.types.v1.Reference
	2,  // 37: numinance.ports.authorexecutor.v1.AuthorExecutorService.Capabilities:input_type -> numinance.ports.authorexecutor.v1.CapabilitiesRequest
	4,  // 38: numinance.ports.authorexecutor.v1.AuthorExecutorService.Execute:input_type -> numinance.ports.authorexecutor.v1.ExecuteRequest
	5,  // 39: numinance.ports.authorexecutor.v1.AuthorExecutorService.Plan:input_type -> numinance.ports.authorexecutor.v1.PlanRequest
	12, // 40: numinance.ports.authorexecutor.v1.AuthorExecutorService.StartSession:input_type -> numinance.ports.authorexecutor.v1.StartSessionRequest
	14, // 41: numinance.ports.authorexecutor.v1.AuthorExecutorService.GetPlan:input_type -> numinance.ports.authorexecutor.v1.GetPlanRequest
	16, // 42: numinance.ports.authorexecutor.v1.AuthorExecutorService.Resume:input_type -> numinance.ports.authorexecutor.v1.ResumeRequest
	18, // 43: numinance.ports.authorexecutor.v1.AuthorExecutorService.Steer:input_type -> numinance.ports.authorexecutor.v1.SteerRequest
	20, // 44: numinance.ports.authorexecutor.v1.AuthorExecutorService.Answer:input_type -> numinance.ports.authorexecutor.v1.AnswerRequest
	22, // 45: numinance.ports.authorexecutor.v1.AuthorExecutorService.Approve:input_type -> numinance.ports.authorexecutor.v1.ApproveRequest
	24, // 46: numinance.ports.authorexecutor.v1.AuthorExecutorService.Interrupt:input_type -> numinance.ports.authorexecutor.v1.InterruptRequest
	26, // 47: numinance.ports.authorexecutor.v1.AuthorExecutorService.Checkpoint:input_type -> numinance.ports.authorexecutor.v1.CheckpointRequest
	3,  // 48: numinance.ports.authorexecutor.v1.AuthorExecutorService.Capabilities:output_type -> numinance.ports.authorexecutor.v1.CapabilitiesResponse
	7,  // 49: numinance.ports.authorexecutor.v1.AuthorExecutorService.Execute:output_type -> numinance.ports.authorexecutor.v1.ExecuteResponse
	6,  // 50: numinance.ports.authorexecutor.v1.AuthorExecutorService.Plan:output_type -> numinance.ports.authorexecutor.v1.PlanResponse
	13, // 51: numinance.ports.authorexecutor.v1.AuthorExecutorService.StartSession:output_type -> numinance.ports.authorexecutor.v1.StartSessionResponse
	15, // 52: numinance.ports.authorexecutor.v1.AuthorExecutorService.GetPlan:output_type -> numinance.ports.authorexecutor.v1.GetPlanResponse
	17, // 53: numinance.ports.authorexecutor.v1.AuthorExecutorService.Resume:output_type -> numinance.ports.authorexecutor.v1.ResumeResponse
	19, // 54: numinance.ports.authorexecutor.v1.AuthorExecutorService.Steer:output_type -> numinance.ports.authorexecutor.v1.SteerResponse
	21, // 55: numinance.ports.authorexecutor.v1.AuthorExecutorService.Answer:output_type -> numinance.ports.authorexecutor.v1.AnswerResponse
	23, // 56: numinance.ports.authorexecutor.v1.AuthorExecutorService.Approve:output_type -> numinance.ports.authorexecutor.v1.ApproveResponse
	25, // 57: numinance.ports.authorexecutor.v1.AuthorExecutorService.Interrupt:output_type -> numinance.ports.authorexecutor.v1.InterruptResponse
	27, // 58: numinance.ports.authorexecutor.v1.AuthorExecutorService.Checkpoint:output_type -> numinance.ports.authorexecutor.v1.CheckpointResponse
	48, // [48:59] is the sub-list for method output_type
	37, // [37:48] is the sub-list for method input_type
	37, // [37:37] is the sub-list for extension type_name
	37, // [37:37] is the sub-list for extension extendee
	0,  // [0:37] is the sub-list for field type_name
}

func init() { file_numinance_ports_authorexecutor_v1_authorexecutor_proto_init() }
func file_numinance_ports_authorexecutor_v1_authorexecutor_proto_init() {
	if File_numinance_ports_authorexecutor_v1_authorexecutor_proto != nil {
		return
	}
	type x struct{}
	out := protoimpl.TypeBuilder{
		File: protoimpl.DescBuilder{
			GoPackagePath: reflect.TypeOf(x{}).PkgPath(),
			RawDescriptor: unsafe.Slice(unsafe.StringData(file_numinance_ports_authorexecutor_v1_authorexecutor_proto_rawDesc), len(file_numinance_ports_authorexecutor_v1_authorexecutor_proto_rawDesc)),
			NumEnums:      2,
			NumMessages:   26,
			NumExtensions: 0,
			NumServices:   1,
		},
		GoTypes:           file_numinance_ports_authorexecutor_v1_authorexecutor_proto_goTypes,
		DependencyIndexes: file_numinance_ports_authorexecutor_v1_authorexecutor_proto_depIdxs,
		EnumInfos:         file_numinance_ports_authorexecutor_v1_authorexecutor_proto_enumTypes,
		MessageInfos:      file_numinance_ports_authorexecutor_v1_authorexecutor_proto_msgTypes,
	}.Build()
	File_numinance_ports_authorexecutor_v1_authorexecutor_proto = out.File
	file_numinance_ports_authorexecutor_v1_authorexecutor_proto_goTypes = nil
	file_numinance_ports_authorexecutor_v1_authorexecutor_proto_depIdxs = nil
}
