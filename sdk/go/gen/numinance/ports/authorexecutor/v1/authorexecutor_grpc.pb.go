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

// Code generated by protoc-gen-go-grpc. DO NOT EDIT.
// versions:
// - protoc-gen-go-grpc v1.6.2
// - protoc             (unknown)
// source: numinance/ports/authorexecutor/v1/authorexecutor.proto

package authorexecutorv1

import (
	context "context"
	grpc "google.golang.org/grpc"
	codes "google.golang.org/grpc/codes"
	status "google.golang.org/grpc/status"
)

// This is a compile-time assertion to ensure that this generated file
// is compatible with the grpc package it is being compiled against.
// Requires gRPC-Go v1.64.0 or later.
const _ = grpc.SupportPackageIsVersion9

const (
	AuthorExecutorService_Capabilities_FullMethodName = "/numinance.ports.authorexecutor.v1.AuthorExecutorService/Capabilities"
	AuthorExecutorService_Execute_FullMethodName      = "/numinance.ports.authorexecutor.v1.AuthorExecutorService/Execute"
	AuthorExecutorService_Plan_FullMethodName         = "/numinance.ports.authorexecutor.v1.AuthorExecutorService/Plan"
	AuthorExecutorService_StartSession_FullMethodName = "/numinance.ports.authorexecutor.v1.AuthorExecutorService/StartSession"
	AuthorExecutorService_GetPlan_FullMethodName      = "/numinance.ports.authorexecutor.v1.AuthorExecutorService/GetPlan"
	AuthorExecutorService_Resume_FullMethodName       = "/numinance.ports.authorexecutor.v1.AuthorExecutorService/Resume"
	AuthorExecutorService_Steer_FullMethodName        = "/numinance.ports.authorexecutor.v1.AuthorExecutorService/Steer"
	AuthorExecutorService_Answer_FullMethodName       = "/numinance.ports.authorexecutor.v1.AuthorExecutorService/Answer"
	AuthorExecutorService_Approve_FullMethodName      = "/numinance.ports.authorexecutor.v1.AuthorExecutorService/Approve"
	AuthorExecutorService_Interrupt_FullMethodName    = "/numinance.ports.authorexecutor.v1.AuthorExecutorService/Interrupt"
	AuthorExecutorService_Checkpoint_FullMethodName   = "/numinance.ports.authorexecutor.v1.AuthorExecutorService/Checkpoint"
)

// AuthorExecutorServiceClient is the client API for AuthorExecutorService service.
//
// For semantics around ctx use and closing/ending streaming RPCs, please refer to https://pkg.go.dev/google.golang.org/grpc/?tab=doc#ClientConn.NewStream.
//
// AuthorExecutorService is the authorexecutor port an executor adapter serves.
type AuthorExecutorServiceClient interface {
	// Capabilities returns the executor capabilities the adapter claims (ExecutorCapabilities). The host calls it just before Execute, as its own READ invocation with its own decision under the run's grant, and keeps the answer for that run only; the router reads the ExecutorManifest pinned in the lockfile, never this answer. An answer that names a capability the pinned manifest does not declare is a provider fault and the host dispatches no Execute for the run; a request whose allowed_capabilities name one the answer omits is refused.
	Capabilities(ctx context.Context, in *CapabilitiesRequest, opts ...grpc.CallOption) (*CapabilitiesResponse, error)
	// Deprecated in 1.3.0: replaced by StartSession with mode EXECUTE, or Resume of the planning session with mode EXECUTE (ADR 0075); still served for the deprecation window, and the host reports a call with a DEPRECATED diagnostic (not yet done: no host code emits it).
	// Execute runs the harness for one run of one work unit and streams its ExecutionEvents. MEDIUM: the harness writes only inside the disposable work-unit sandbox, and its effects outside it pass the egress proxy and the broker under the run's grant; the decision for a dispatch takes the higher of MEDIUM and the risk of every granted credential intent (from the broker catalog) and egress destination (from the signed network policy), and an unclassified one counts as PRIVILEGED. Not idempotent: a harness is not deterministic, so the host writes the dispatch of a run_id durably before dispatch, never dispatches a run_id twice, and a retry is a new run. No dry run: the plan was gated before Execute (PlanGate), the sandbox is discarded unless the candidate is assembled, and running the harness is the only way to learn what it would change.
	Execute(ctx context.Context, in *ExecuteRequest, opts ...grpc.CallOption) (grpc.ServerStreamingClient[ExecuteResponse], error)
	// Deprecated in 1.3.0: replaced by StartSession with mode PLAN and GetPlan (ADR 0075); still served for the deprecation window, and the host reports a call with a DEPRECATED diagnostic (not yet done: no host code emits it). Until the decision point decides a StartSession by its mode (ADR 0075, proposed; see StartSession), Plan stays the planning dispatch that the plan floor allows in Classified.
	// Plan runs the harness as the planning run of a Change: read only, in state Classified, before any plan exists, and streams the same ExecutionEvents as Execute, in PlanResponse. READ: the run writes nothing the Change keeps. The host runs it with a read-only worktree, allowed_paths empty, no credential_capabilities and no capability that writes, and refuses any request that breaks one of these before it dispatches; it never assembles a candidate from a Plan run; a FILE_CHANGED event of a Plan run breaks the stream. The plan it produces is a document the host stores as an artifact of the run, which the Engine parses as untrusted input and freezes as the plan digest before any write grant (and so any Execute) can be issued. The decision for a dispatch takes the higher of READ and the risk of every granted credential intent (from the broker catalog) and egress destination (from the signed network policy), and an unclassified one counts as PRIVILEGED, exactly as for Execute, so a planner that reaches a model through the egress proxy is decided at that risk. It is a verb of its own, and not an Execute without a work unit, because the policy decision point derives side effect from the verb alone and Execute is MEDIUM and bound to a gated plan (the plan floor), which a planning run precedes. Not idempotent and no dry run, for the reasons of Execute: a harness is not deterministic, the host writes the dispatch of a run_id durably before dispatch, never dispatches a run_id twice, and a retry is a new run. Plan declares no evidence types, as Execute declares none: the host records the stream of the run and the document it stores as its own evidence, and a provider claim is never a receipt. Plan is a capability, not a Core verb: an adapter that serves it claims EXECUTOR_CAPABILITY_STRUCTURED_PLAN in its Capabilities answer (negotiated through that verb, as the host does just before a run), and the host dispatches Plan only to an adapter whose answer contains it (a request whose allowed_capabilities name it is refused when the answer omits it, as for any capability). An adapter that does not serve it answers UNIMPLEMENTED even so, which the host treats as an executor that cannot plan: the run fails closed and no write grant is issued. Not yet done: no host code dispatches this RPC. Today a planning run is dispatched through Execute, on the fake executor only (the policy decision is still taken under the READ verb and the grant capability authorexecutor.plan); the Plan dispatch, the host refusal of an adapter that omits STRUCTURED_PLAN and the UNIMPLEMENTED fail-closed defence are owed with the read-only worktree prerequisite (ADR 0046, C4).
	Plan(ctx context.Context, in *PlanRequest, opts ...grpc.CallOption) (grpc.ServerStreamingClient[PlanResponse], error)
	// StartSession starts a harness session for one contract in mode PLAN or EXECUTE and streams its ExecutionEvents (session streams, file comment). The contract is the boundary, the acceptance criteria and the grant of the run, under every rule of ChangeExecutionRequest; in mode PLAN it also follows the read-only rules of Plan (no work unit, plan_ref naming the task, allowed_paths empty, no credential_capabilities, no capability that writes), the host never assembles a candidate from a PLAN run, and a FILE_CHANGED event breaks the stream. MEDIUM, the worst case over both modes: in mode EXECUTE the harness writes inside the disposable work-unit sandbox as under Execute. The decision for a dispatch takes the higher of MEDIUM and the risk of every granted credential intent and egress destination, as for Execute. The verb is decided at MEDIUM in mode PLAN too, so the plan floor refuses a planning StartSession in Classified until the decision point decides a session verb by its mode; that question is open (ADR 0075, proposed) and Plan remains the planning dispatch until it is settled. Not idempotent: a harness is not deterministic, so the host writes the dispatch of the session id and run_id durably before dispatch and never dispatches either twice; a retry is a new session. No dry run: the plan was gated before an EXECUTE session (PlanGate), a PLAN session writes nothing the Change keeps, and running the harness is the only way to learn what it would do. No evidence types: the host records the stream as its own receipts, as for Execute.
	StartSession(ctx context.Context, in *StartSessionRequest, opts ...grpc.CallOption) (grpc.ServerStreamingClient[StartSessionResponse], error)
	// GetPlan returns the plan a mode PLAN session produced, as a reference to the plan document the host stored for the session (the reference of its PLAN_PRODUCED event). The Engine parses the document as untrusted input and freezes it as the plan digest before any write grant is issued. FAILED_PRECONDITION for a session that has produced no plan yet; NOT_FOUND for a session the adapter does not hold. Served by an adapter that claims EXECUTOR_CAPABILITY_PLAN_MODE. A provider names only an artifact the host stored and handed to it for this session (the rule of ExecutionEvent.references); plugin/v1 has no upload yet, so until a plugin/v1 minor adds one a provider on the plugin protocol cannot name a new artifact and answers UNIMPLEMENTED.
	GetPlan(ctx context.Context, in *GetPlanRequest, opts ...grpc.CallOption) (*GetPlanResponse, error)
	// Resume continues an existing session as a new run under a new contract (a new run_id and grant_id, and the boundary of the new grant) in mode PLAN or EXECUTE, and streams its ExecutionEvents (session streams, file comment). It is how a session planned under a read-only grant continues after PlanGate under the newly issued write grant, and how the review-comment and self-heal loops reach the same session; the grant never changes during a run, and a new grant applies only at a Resume. The host resumes only a session whose last stream ended with EXECUTION_COMPLETED or INTERRUPTED, and refuses with FAILED_PRECONDITION a session that is running, failed or unknown. MEDIUM, NOT idempotent and no dry run for the reasons of StartSession: the host writes the dispatch of the run_id durably before dispatch and never dispatches it twice. Served by an adapter that claims EXECUTOR_CAPABILITY_SESSION_RESUME; otherwise the Engine falls back to a snapshot restart.
	Resume(ctx context.Context, in *ResumeRequest, opts ...grpc.CallOption) (grpc.ServerStreamingClient[ResumeResponse], error)
	// Steer delivers human guidance into the running session; the running stream then holds a STEER_RECEIVED event. The guidance is the content of message_ref, human text delivered labelled as guidance and never as authority: it can neither widen the grant nor change the boundary of the run. The human named in principal is recorded by the host as a co-author of the Change, who cannot approve it (design section 12). MEDIUM: guidance can redirect the whole run inside its grant. Idempotent by the host's key: a replay delivers the guidance once. No dry run: delivery is the whole effect. Served by an adapter that claims EXECUTOR_CAPABILITY_STEER; FAILED_PRECONDITION for a session that is not running.
	Steer(ctx context.Context, in *SteerRequest, opts ...grpc.CallOption) (*SteerResponse, error)
	// Answer replies to a question the harness asked (a QUESTION_ASKED event whose subject is question_id) with the content of answer_ref, human text delivered as an answer and never as authority. The human named in principal is recorded by the host as a co-author of the Change. MEDIUM: an answer can redirect the whole run inside its grant. Idempotent by the host's key and by question_id: a second answer to the same question is FAILED_PRECONDITION. No dry run: delivery is the whole effect. Served by an adapter that claims EXECUTOR_CAPABILITY_APPROVAL_CALLBACKS.
	Answer(ctx context.Context, in *AnswerRequest, opts ...grpc.CallOption) (*AnswerResponse, error)
	// Approve replies to an approval the session is waiting on with the decision the host recorded for it: the approval named approval_ref was decided by the policy decision point and its approvers outside the session, as decision_id, and the harness learns only the outcome. The decision is the host's, never the harness's or the model's: the host refuses a request whose decision_id is not a recorded decision for that approval of this session, and an allowed write still passes the broker, the egress proxy and the plugin host under the run's grant. MEDIUM: it releases a held action of the run. Idempotent by the host's key and by approval_ref: a second reply to the same approval is FAILED_PRECONDITION. No dry run: delivery is the whole effect. Served by an adapter that claims EXECUTOR_CAPABILITY_APPROVAL_CALLBACKS.
	Approve(ctx context.Context, in *ApproveRequest, opts ...grpc.CallOption) (*ApproveResponse, error)
	// Interrupt asks the running session to stop at its next safe point; the running stream then ends with INTERRUPTED and the session can be resumed. The host still ends the call at the deadline whatever the harness does. LOW: stopping is narrowly scoped and undone by Resume. Idempotent: an interrupt of a session that is stopping or stopped answers accepted and changes nothing. No dry run: the request is the whole effect. Served by an adapter that claims EXECUTOR_CAPABILITY_INTERRUPT; otherwise the host cancels the call.
	Interrupt(ctx context.Context, in *InterruptRequest, opts ...grpc.CallOption) (*InterruptResponse, error)
	// Checkpoint snapshots the workspace of the session and returns a reference to the snapshot the host stored, which a later snapshot restart starts from; the running stream holds a CHECKPOINT event that names the same reference. LOW: it writes a snapshot artifact and changes nothing in the worktree. Idempotent by the host's key: a replay answers the first snapshot. No dry run: the snapshot is the whole effect. Served by an adapter that claims EXECUTOR_CAPABILITY_CHECKPOINT. A provider names only an artifact the host stored and handed to it for this session (the rule of ExecutionEvent.references); plugin/v1 has no upload yet, so until a plugin/v1 minor adds one a provider on the plugin protocol cannot name a new artifact and answers UNIMPLEMENTED.
	Checkpoint(ctx context.Context, in *CheckpointRequest, opts ...grpc.CallOption) (*CheckpointResponse, error)
}

type authorExecutorServiceClient struct {
	cc grpc.ClientConnInterface
}

func NewAuthorExecutorServiceClient(cc grpc.ClientConnInterface) AuthorExecutorServiceClient {
	return &authorExecutorServiceClient{cc}
}

func (c *authorExecutorServiceClient) Capabilities(ctx context.Context, in *CapabilitiesRequest, opts ...grpc.CallOption) (*CapabilitiesResponse, error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	out := new(CapabilitiesResponse)
	err := c.cc.Invoke(ctx, AuthorExecutorService_Capabilities_FullMethodName, in, out, cOpts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (c *authorExecutorServiceClient) Execute(ctx context.Context, in *ExecuteRequest, opts ...grpc.CallOption) (grpc.ServerStreamingClient[ExecuteResponse], error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	stream, err := c.cc.NewStream(ctx, &AuthorExecutorService_ServiceDesc.Streams[0], AuthorExecutorService_Execute_FullMethodName, cOpts...)
	if err != nil {
		return nil, err
	}
	x := &grpc.GenericClientStream[ExecuteRequest, ExecuteResponse]{ClientStream: stream}
	if err := x.ClientStream.SendMsg(in); err != nil {
		return nil, err
	}
	if err := x.ClientStream.CloseSend(); err != nil {
		return nil, err
	}
	return x, nil
}

// This type alias is provided for backwards compatibility with existing code that references the prior non-generic stream type by name.
type AuthorExecutorService_ExecuteClient = grpc.ServerStreamingClient[ExecuteResponse]

func (c *authorExecutorServiceClient) Plan(ctx context.Context, in *PlanRequest, opts ...grpc.CallOption) (grpc.ServerStreamingClient[PlanResponse], error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	stream, err := c.cc.NewStream(ctx, &AuthorExecutorService_ServiceDesc.Streams[1], AuthorExecutorService_Plan_FullMethodName, cOpts...)
	if err != nil {
		return nil, err
	}
	x := &grpc.GenericClientStream[PlanRequest, PlanResponse]{ClientStream: stream}
	if err := x.ClientStream.SendMsg(in); err != nil {
		return nil, err
	}
	if err := x.ClientStream.CloseSend(); err != nil {
		return nil, err
	}
	return x, nil
}

// This type alias is provided for backwards compatibility with existing code that references the prior non-generic stream type by name.
type AuthorExecutorService_PlanClient = grpc.ServerStreamingClient[PlanResponse]

func (c *authorExecutorServiceClient) StartSession(ctx context.Context, in *StartSessionRequest, opts ...grpc.CallOption) (grpc.ServerStreamingClient[StartSessionResponse], error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	stream, err := c.cc.NewStream(ctx, &AuthorExecutorService_ServiceDesc.Streams[2], AuthorExecutorService_StartSession_FullMethodName, cOpts...)
	if err != nil {
		return nil, err
	}
	x := &grpc.GenericClientStream[StartSessionRequest, StartSessionResponse]{ClientStream: stream}
	if err := x.ClientStream.SendMsg(in); err != nil {
		return nil, err
	}
	if err := x.ClientStream.CloseSend(); err != nil {
		return nil, err
	}
	return x, nil
}

// This type alias is provided for backwards compatibility with existing code that references the prior non-generic stream type by name.
type AuthorExecutorService_StartSessionClient = grpc.ServerStreamingClient[StartSessionResponse]

func (c *authorExecutorServiceClient) GetPlan(ctx context.Context, in *GetPlanRequest, opts ...grpc.CallOption) (*GetPlanResponse, error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	out := new(GetPlanResponse)
	err := c.cc.Invoke(ctx, AuthorExecutorService_GetPlan_FullMethodName, in, out, cOpts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (c *authorExecutorServiceClient) Resume(ctx context.Context, in *ResumeRequest, opts ...grpc.CallOption) (grpc.ServerStreamingClient[ResumeResponse], error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	stream, err := c.cc.NewStream(ctx, &AuthorExecutorService_ServiceDesc.Streams[3], AuthorExecutorService_Resume_FullMethodName, cOpts...)
	if err != nil {
		return nil, err
	}
	x := &grpc.GenericClientStream[ResumeRequest, ResumeResponse]{ClientStream: stream}
	if err := x.ClientStream.SendMsg(in); err != nil {
		return nil, err
	}
	if err := x.ClientStream.CloseSend(); err != nil {
		return nil, err
	}
	return x, nil
}

// This type alias is provided for backwards compatibility with existing code that references the prior non-generic stream type by name.
type AuthorExecutorService_ResumeClient = grpc.ServerStreamingClient[ResumeResponse]

func (c *authorExecutorServiceClient) Steer(ctx context.Context, in *SteerRequest, opts ...grpc.CallOption) (*SteerResponse, error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	out := new(SteerResponse)
	err := c.cc.Invoke(ctx, AuthorExecutorService_Steer_FullMethodName, in, out, cOpts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (c *authorExecutorServiceClient) Answer(ctx context.Context, in *AnswerRequest, opts ...grpc.CallOption) (*AnswerResponse, error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	out := new(AnswerResponse)
	err := c.cc.Invoke(ctx, AuthorExecutorService_Answer_FullMethodName, in, out, cOpts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (c *authorExecutorServiceClient) Approve(ctx context.Context, in *ApproveRequest, opts ...grpc.CallOption) (*ApproveResponse, error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	out := new(ApproveResponse)
	err := c.cc.Invoke(ctx, AuthorExecutorService_Approve_FullMethodName, in, out, cOpts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (c *authorExecutorServiceClient) Interrupt(ctx context.Context, in *InterruptRequest, opts ...grpc.CallOption) (*InterruptResponse, error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	out := new(InterruptResponse)
	err := c.cc.Invoke(ctx, AuthorExecutorService_Interrupt_FullMethodName, in, out, cOpts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (c *authorExecutorServiceClient) Checkpoint(ctx context.Context, in *CheckpointRequest, opts ...grpc.CallOption) (*CheckpointResponse, error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	out := new(CheckpointResponse)
	err := c.cc.Invoke(ctx, AuthorExecutorService_Checkpoint_FullMethodName, in, out, cOpts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

// AuthorExecutorServiceServer is the server API for AuthorExecutorService service.
// All implementations must embed UnimplementedAuthorExecutorServiceServer
// for forward compatibility.
//
// AuthorExecutorService is the authorexecutor port an executor adapter serves.
type AuthorExecutorServiceServer interface {
	// Capabilities returns the executor capabilities the adapter claims (ExecutorCapabilities). The host calls it just before Execute, as its own READ invocation with its own decision under the run's grant, and keeps the answer for that run only; the router reads the ExecutorManifest pinned in the lockfile, never this answer. An answer that names a capability the pinned manifest does not declare is a provider fault and the host dispatches no Execute for the run; a request whose allowed_capabilities name one the answer omits is refused.
	Capabilities(context.Context, *CapabilitiesRequest) (*CapabilitiesResponse, error)
	// Deprecated in 1.3.0: replaced by StartSession with mode EXECUTE, or Resume of the planning session with mode EXECUTE (ADR 0075); still served for the deprecation window, and the host reports a call with a DEPRECATED diagnostic (not yet done: no host code emits it).
	// Execute runs the harness for one run of one work unit and streams its ExecutionEvents. MEDIUM: the harness writes only inside the disposable work-unit sandbox, and its effects outside it pass the egress proxy and the broker under the run's grant; the decision for a dispatch takes the higher of MEDIUM and the risk of every granted credential intent (from the broker catalog) and egress destination (from the signed network policy), and an unclassified one counts as PRIVILEGED. Not idempotent: a harness is not deterministic, so the host writes the dispatch of a run_id durably before dispatch, never dispatches a run_id twice, and a retry is a new run. No dry run: the plan was gated before Execute (PlanGate), the sandbox is discarded unless the candidate is assembled, and running the harness is the only way to learn what it would change.
	Execute(*ExecuteRequest, grpc.ServerStreamingServer[ExecuteResponse]) error
	// Deprecated in 1.3.0: replaced by StartSession with mode PLAN and GetPlan (ADR 0075); still served for the deprecation window, and the host reports a call with a DEPRECATED diagnostic (not yet done: no host code emits it). Until the decision point decides a StartSession by its mode (ADR 0075, proposed; see StartSession), Plan stays the planning dispatch that the plan floor allows in Classified.
	// Plan runs the harness as the planning run of a Change: read only, in state Classified, before any plan exists, and streams the same ExecutionEvents as Execute, in PlanResponse. READ: the run writes nothing the Change keeps. The host runs it with a read-only worktree, allowed_paths empty, no credential_capabilities and no capability that writes, and refuses any request that breaks one of these before it dispatches; it never assembles a candidate from a Plan run; a FILE_CHANGED event of a Plan run breaks the stream. The plan it produces is a document the host stores as an artifact of the run, which the Engine parses as untrusted input and freezes as the plan digest before any write grant (and so any Execute) can be issued. The decision for a dispatch takes the higher of READ and the risk of every granted credential intent (from the broker catalog) and egress destination (from the signed network policy), and an unclassified one counts as PRIVILEGED, exactly as for Execute, so a planner that reaches a model through the egress proxy is decided at that risk. It is a verb of its own, and not an Execute without a work unit, because the policy decision point derives side effect from the verb alone and Execute is MEDIUM and bound to a gated plan (the plan floor), which a planning run precedes. Not idempotent and no dry run, for the reasons of Execute: a harness is not deterministic, the host writes the dispatch of a run_id durably before dispatch, never dispatches a run_id twice, and a retry is a new run. Plan declares no evidence types, as Execute declares none: the host records the stream of the run and the document it stores as its own evidence, and a provider claim is never a receipt. Plan is a capability, not a Core verb: an adapter that serves it claims EXECUTOR_CAPABILITY_STRUCTURED_PLAN in its Capabilities answer (negotiated through that verb, as the host does just before a run), and the host dispatches Plan only to an adapter whose answer contains it (a request whose allowed_capabilities name it is refused when the answer omits it, as for any capability). An adapter that does not serve it answers UNIMPLEMENTED even so, which the host treats as an executor that cannot plan: the run fails closed and no write grant is issued. Not yet done: no host code dispatches this RPC. Today a planning run is dispatched through Execute, on the fake executor only (the policy decision is still taken under the READ verb and the grant capability authorexecutor.plan); the Plan dispatch, the host refusal of an adapter that omits STRUCTURED_PLAN and the UNIMPLEMENTED fail-closed defence are owed with the read-only worktree prerequisite (ADR 0046, C4).
	Plan(*PlanRequest, grpc.ServerStreamingServer[PlanResponse]) error
	// StartSession starts a harness session for one contract in mode PLAN or EXECUTE and streams its ExecutionEvents (session streams, file comment). The contract is the boundary, the acceptance criteria and the grant of the run, under every rule of ChangeExecutionRequest; in mode PLAN it also follows the read-only rules of Plan (no work unit, plan_ref naming the task, allowed_paths empty, no credential_capabilities, no capability that writes), the host never assembles a candidate from a PLAN run, and a FILE_CHANGED event breaks the stream. MEDIUM, the worst case over both modes: in mode EXECUTE the harness writes inside the disposable work-unit sandbox as under Execute. The decision for a dispatch takes the higher of MEDIUM and the risk of every granted credential intent and egress destination, as for Execute. The verb is decided at MEDIUM in mode PLAN too, so the plan floor refuses a planning StartSession in Classified until the decision point decides a session verb by its mode; that question is open (ADR 0075, proposed) and Plan remains the planning dispatch until it is settled. Not idempotent: a harness is not deterministic, so the host writes the dispatch of the session id and run_id durably before dispatch and never dispatches either twice; a retry is a new session. No dry run: the plan was gated before an EXECUTE session (PlanGate), a PLAN session writes nothing the Change keeps, and running the harness is the only way to learn what it would do. No evidence types: the host records the stream as its own receipts, as for Execute.
	StartSession(*StartSessionRequest, grpc.ServerStreamingServer[StartSessionResponse]) error
	// GetPlan returns the plan a mode PLAN session produced, as a reference to the plan document the host stored for the session (the reference of its PLAN_PRODUCED event). The Engine parses the document as untrusted input and freezes it as the plan digest before any write grant is issued. FAILED_PRECONDITION for a session that has produced no plan yet; NOT_FOUND for a session the adapter does not hold. Served by an adapter that claims EXECUTOR_CAPABILITY_PLAN_MODE. A provider names only an artifact the host stored and handed to it for this session (the rule of ExecutionEvent.references); plugin/v1 has no upload yet, so until a plugin/v1 minor adds one a provider on the plugin protocol cannot name a new artifact and answers UNIMPLEMENTED.
	GetPlan(context.Context, *GetPlanRequest) (*GetPlanResponse, error)
	// Resume continues an existing session as a new run under a new contract (a new run_id and grant_id, and the boundary of the new grant) in mode PLAN or EXECUTE, and streams its ExecutionEvents (session streams, file comment). It is how a session planned under a read-only grant continues after PlanGate under the newly issued write grant, and how the review-comment and self-heal loops reach the same session; the grant never changes during a run, and a new grant applies only at a Resume. The host resumes only a session whose last stream ended with EXECUTION_COMPLETED or INTERRUPTED, and refuses with FAILED_PRECONDITION a session that is running, failed or unknown. MEDIUM, NOT idempotent and no dry run for the reasons of StartSession: the host writes the dispatch of the run_id durably before dispatch and never dispatches it twice. Served by an adapter that claims EXECUTOR_CAPABILITY_SESSION_RESUME; otherwise the Engine falls back to a snapshot restart.
	Resume(*ResumeRequest, grpc.ServerStreamingServer[ResumeResponse]) error
	// Steer delivers human guidance into the running session; the running stream then holds a STEER_RECEIVED event. The guidance is the content of message_ref, human text delivered labelled as guidance and never as authority: it can neither widen the grant nor change the boundary of the run. The human named in principal is recorded by the host as a co-author of the Change, who cannot approve it (design section 12). MEDIUM: guidance can redirect the whole run inside its grant. Idempotent by the host's key: a replay delivers the guidance once. No dry run: delivery is the whole effect. Served by an adapter that claims EXECUTOR_CAPABILITY_STEER; FAILED_PRECONDITION for a session that is not running.
	Steer(context.Context, *SteerRequest) (*SteerResponse, error)
	// Answer replies to a question the harness asked (a QUESTION_ASKED event whose subject is question_id) with the content of answer_ref, human text delivered as an answer and never as authority. The human named in principal is recorded by the host as a co-author of the Change. MEDIUM: an answer can redirect the whole run inside its grant. Idempotent by the host's key and by question_id: a second answer to the same question is FAILED_PRECONDITION. No dry run: delivery is the whole effect. Served by an adapter that claims EXECUTOR_CAPABILITY_APPROVAL_CALLBACKS.
	Answer(context.Context, *AnswerRequest) (*AnswerResponse, error)
	// Approve replies to an approval the session is waiting on with the decision the host recorded for it: the approval named approval_ref was decided by the policy decision point and its approvers outside the session, as decision_id, and the harness learns only the outcome. The decision is the host's, never the harness's or the model's: the host refuses a request whose decision_id is not a recorded decision for that approval of this session, and an allowed write still passes the broker, the egress proxy and the plugin host under the run's grant. MEDIUM: it releases a held action of the run. Idempotent by the host's key and by approval_ref: a second reply to the same approval is FAILED_PRECONDITION. No dry run: delivery is the whole effect. Served by an adapter that claims EXECUTOR_CAPABILITY_APPROVAL_CALLBACKS.
	Approve(context.Context, *ApproveRequest) (*ApproveResponse, error)
	// Interrupt asks the running session to stop at its next safe point; the running stream then ends with INTERRUPTED and the session can be resumed. The host still ends the call at the deadline whatever the harness does. LOW: stopping is narrowly scoped and undone by Resume. Idempotent: an interrupt of a session that is stopping or stopped answers accepted and changes nothing. No dry run: the request is the whole effect. Served by an adapter that claims EXECUTOR_CAPABILITY_INTERRUPT; otherwise the host cancels the call.
	Interrupt(context.Context, *InterruptRequest) (*InterruptResponse, error)
	// Checkpoint snapshots the workspace of the session and returns a reference to the snapshot the host stored, which a later snapshot restart starts from; the running stream holds a CHECKPOINT event that names the same reference. LOW: it writes a snapshot artifact and changes nothing in the worktree. Idempotent by the host's key: a replay answers the first snapshot. No dry run: the snapshot is the whole effect. Served by an adapter that claims EXECUTOR_CAPABILITY_CHECKPOINT. A provider names only an artifact the host stored and handed to it for this session (the rule of ExecutionEvent.references); plugin/v1 has no upload yet, so until a plugin/v1 minor adds one a provider on the plugin protocol cannot name a new artifact and answers UNIMPLEMENTED.
	Checkpoint(context.Context, *CheckpointRequest) (*CheckpointResponse, error)
	mustEmbedUnimplementedAuthorExecutorServiceServer()
}

// UnimplementedAuthorExecutorServiceServer must be embedded to have
// forward compatible implementations.
//
// NOTE: this should be embedded by value instead of pointer to avoid a nil
// pointer dereference when methods are called.
type UnimplementedAuthorExecutorServiceServer struct{}

func (UnimplementedAuthorExecutorServiceServer) Capabilities(context.Context, *CapabilitiesRequest) (*CapabilitiesResponse, error) {
	return nil, status.Error(codes.Unimplemented, "method Capabilities not implemented")
}
func (UnimplementedAuthorExecutorServiceServer) Execute(*ExecuteRequest, grpc.ServerStreamingServer[ExecuteResponse]) error {
	return status.Error(codes.Unimplemented, "method Execute not implemented")
}
func (UnimplementedAuthorExecutorServiceServer) Plan(*PlanRequest, grpc.ServerStreamingServer[PlanResponse]) error {
	return status.Error(codes.Unimplemented, "method Plan not implemented")
}
func (UnimplementedAuthorExecutorServiceServer) StartSession(*StartSessionRequest, grpc.ServerStreamingServer[StartSessionResponse]) error {
	return status.Error(codes.Unimplemented, "method StartSession not implemented")
}
func (UnimplementedAuthorExecutorServiceServer) GetPlan(context.Context, *GetPlanRequest) (*GetPlanResponse, error) {
	return nil, status.Error(codes.Unimplemented, "method GetPlan not implemented")
}
func (UnimplementedAuthorExecutorServiceServer) Resume(*ResumeRequest, grpc.ServerStreamingServer[ResumeResponse]) error {
	return status.Error(codes.Unimplemented, "method Resume not implemented")
}
func (UnimplementedAuthorExecutorServiceServer) Steer(context.Context, *SteerRequest) (*SteerResponse, error) {
	return nil, status.Error(codes.Unimplemented, "method Steer not implemented")
}
func (UnimplementedAuthorExecutorServiceServer) Answer(context.Context, *AnswerRequest) (*AnswerResponse, error) {
	return nil, status.Error(codes.Unimplemented, "method Answer not implemented")
}
func (UnimplementedAuthorExecutorServiceServer) Approve(context.Context, *ApproveRequest) (*ApproveResponse, error) {
	return nil, status.Error(codes.Unimplemented, "method Approve not implemented")
}
func (UnimplementedAuthorExecutorServiceServer) Interrupt(context.Context, *InterruptRequest) (*InterruptResponse, error) {
	return nil, status.Error(codes.Unimplemented, "method Interrupt not implemented")
}
func (UnimplementedAuthorExecutorServiceServer) Checkpoint(context.Context, *CheckpointRequest) (*CheckpointResponse, error) {
	return nil, status.Error(codes.Unimplemented, "method Checkpoint not implemented")
}
func (UnimplementedAuthorExecutorServiceServer) mustEmbedUnimplementedAuthorExecutorServiceServer() {}
func (UnimplementedAuthorExecutorServiceServer) testEmbeddedByValue()                               {}

// UnsafeAuthorExecutorServiceServer may be embedded to opt out of forward compatibility for this service.
// Use of this interface is not recommended, as added methods to AuthorExecutorServiceServer will
// result in compilation errors.
type UnsafeAuthorExecutorServiceServer interface {
	mustEmbedUnimplementedAuthorExecutorServiceServer()
}

func RegisterAuthorExecutorServiceServer(s grpc.ServiceRegistrar, srv AuthorExecutorServiceServer) {
	// If the following call panics, it indicates UnimplementedAuthorExecutorServiceServer was
	// embedded by pointer and is nil.  This will cause panics if an
	// unimplemented method is ever invoked, so we test this at initialization
	// time to prevent it from happening at runtime later due to I/O.
	if t, ok := srv.(interface{ testEmbeddedByValue() }); ok {
		t.testEmbeddedByValue()
	}
	s.RegisterService(&AuthorExecutorService_ServiceDesc, srv)
}

func _AuthorExecutorService_Capabilities_Handler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	in := new(CapabilitiesRequest)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(AuthorExecutorServiceServer).Capabilities(ctx, in)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: AuthorExecutorService_Capabilities_FullMethodName,
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(AuthorExecutorServiceServer).Capabilities(ctx, req.(*CapabilitiesRequest))
	}
	return interceptor(ctx, in, info, handler)
}

func _AuthorExecutorService_Execute_Handler(srv interface{}, stream grpc.ServerStream) error {
	m := new(ExecuteRequest)
	if err := stream.RecvMsg(m); err != nil {
		return err
	}
	return srv.(AuthorExecutorServiceServer).Execute(m, &grpc.GenericServerStream[ExecuteRequest, ExecuteResponse]{ServerStream: stream})
}

// This type alias is provided for backwards compatibility with existing code that references the prior non-generic stream type by name.
type AuthorExecutorService_ExecuteServer = grpc.ServerStreamingServer[ExecuteResponse]

func _AuthorExecutorService_Plan_Handler(srv interface{}, stream grpc.ServerStream) error {
	m := new(PlanRequest)
	if err := stream.RecvMsg(m); err != nil {
		return err
	}
	return srv.(AuthorExecutorServiceServer).Plan(m, &grpc.GenericServerStream[PlanRequest, PlanResponse]{ServerStream: stream})
}

// This type alias is provided for backwards compatibility with existing code that references the prior non-generic stream type by name.
type AuthorExecutorService_PlanServer = grpc.ServerStreamingServer[PlanResponse]

func _AuthorExecutorService_StartSession_Handler(srv interface{}, stream grpc.ServerStream) error {
	m := new(StartSessionRequest)
	if err := stream.RecvMsg(m); err != nil {
		return err
	}
	return srv.(AuthorExecutorServiceServer).StartSession(m, &grpc.GenericServerStream[StartSessionRequest, StartSessionResponse]{ServerStream: stream})
}

// This type alias is provided for backwards compatibility with existing code that references the prior non-generic stream type by name.
type AuthorExecutorService_StartSessionServer = grpc.ServerStreamingServer[StartSessionResponse]

func _AuthorExecutorService_GetPlan_Handler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	in := new(GetPlanRequest)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(AuthorExecutorServiceServer).GetPlan(ctx, in)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: AuthorExecutorService_GetPlan_FullMethodName,
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(AuthorExecutorServiceServer).GetPlan(ctx, req.(*GetPlanRequest))
	}
	return interceptor(ctx, in, info, handler)
}

func _AuthorExecutorService_Resume_Handler(srv interface{}, stream grpc.ServerStream) error {
	m := new(ResumeRequest)
	if err := stream.RecvMsg(m); err != nil {
		return err
	}
	return srv.(AuthorExecutorServiceServer).Resume(m, &grpc.GenericServerStream[ResumeRequest, ResumeResponse]{ServerStream: stream})
}

// This type alias is provided for backwards compatibility with existing code that references the prior non-generic stream type by name.
type AuthorExecutorService_ResumeServer = grpc.ServerStreamingServer[ResumeResponse]

func _AuthorExecutorService_Steer_Handler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	in := new(SteerRequest)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(AuthorExecutorServiceServer).Steer(ctx, in)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: AuthorExecutorService_Steer_FullMethodName,
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(AuthorExecutorServiceServer).Steer(ctx, req.(*SteerRequest))
	}
	return interceptor(ctx, in, info, handler)
}

func _AuthorExecutorService_Answer_Handler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	in := new(AnswerRequest)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(AuthorExecutorServiceServer).Answer(ctx, in)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: AuthorExecutorService_Answer_FullMethodName,
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(AuthorExecutorServiceServer).Answer(ctx, req.(*AnswerRequest))
	}
	return interceptor(ctx, in, info, handler)
}

func _AuthorExecutorService_Approve_Handler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	in := new(ApproveRequest)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(AuthorExecutorServiceServer).Approve(ctx, in)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: AuthorExecutorService_Approve_FullMethodName,
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(AuthorExecutorServiceServer).Approve(ctx, req.(*ApproveRequest))
	}
	return interceptor(ctx, in, info, handler)
}

func _AuthorExecutorService_Interrupt_Handler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	in := new(InterruptRequest)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(AuthorExecutorServiceServer).Interrupt(ctx, in)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: AuthorExecutorService_Interrupt_FullMethodName,
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(AuthorExecutorServiceServer).Interrupt(ctx, req.(*InterruptRequest))
	}
	return interceptor(ctx, in, info, handler)
}

func _AuthorExecutorService_Checkpoint_Handler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	in := new(CheckpointRequest)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(AuthorExecutorServiceServer).Checkpoint(ctx, in)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: AuthorExecutorService_Checkpoint_FullMethodName,
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(AuthorExecutorServiceServer).Checkpoint(ctx, req.(*CheckpointRequest))
	}
	return interceptor(ctx, in, info, handler)
}

// AuthorExecutorService_ServiceDesc is the grpc.ServiceDesc for AuthorExecutorService service.
// It's only intended for direct use with grpc.RegisterService,
// and not to be introspected or modified (even as a copy)
var AuthorExecutorService_ServiceDesc = grpc.ServiceDesc{
	ServiceName: "numinance.ports.authorexecutor.v1.AuthorExecutorService",
	HandlerType: (*AuthorExecutorServiceServer)(nil),
	Methods: []grpc.MethodDesc{
		{
			MethodName: "Capabilities",
			Handler:    _AuthorExecutorService_Capabilities_Handler,
		},
		{
			MethodName: "GetPlan",
			Handler:    _AuthorExecutorService_GetPlan_Handler,
		},
		{
			MethodName: "Steer",
			Handler:    _AuthorExecutorService_Steer_Handler,
		},
		{
			MethodName: "Answer",
			Handler:    _AuthorExecutorService_Answer_Handler,
		},
		{
			MethodName: "Approve",
			Handler:    _AuthorExecutorService_Approve_Handler,
		},
		{
			MethodName: "Interrupt",
			Handler:    _AuthorExecutorService_Interrupt_Handler,
		},
		{
			MethodName: "Checkpoint",
			Handler:    _AuthorExecutorService_Checkpoint_Handler,
		},
	},
	Streams: []grpc.StreamDesc{
		{
			StreamName:    "Execute",
			Handler:       _AuthorExecutorService_Execute_Handler,
			ServerStreams: true,
		},
		{
			StreamName:    "Plan",
			Handler:       _AuthorExecutorService_Plan_Handler,
			ServerStreams: true,
		},
		{
			StreamName:    "StartSession",
			Handler:       _AuthorExecutorService_StartSession_Handler,
			ServerStreams: true,
		},
		{
			StreamName:    "Resume",
			Handler:       _AuthorExecutorService_Resume_Handler,
			ServerStreams: true,
		},
	},
	Metadata: "numinance/ports/authorexecutor/v1/authorexecutor.proto",
}
