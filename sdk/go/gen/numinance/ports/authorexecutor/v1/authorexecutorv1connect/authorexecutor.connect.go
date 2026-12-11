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

// Code generated by protoc-gen-connect-go. DO NOT EDIT.
//
// Source: numinance/ports/authorexecutor/v1/authorexecutor.proto

package authorexecutorv1connect

import (
	connect "connectrpc.com/connect"
	context "context"
	errors "errors"
	v1 "github.com/numinance/numinance-spec/sdk/go/gen/numinance/ports/authorexecutor/v1"
	http "net/http"
	strings "strings"
)

// This is a compile-time assertion to ensure that this generated file and the connect package are
// compatible. If you get a compiler error that this constant is not defined, this code was
// generated with a version of connect newer than the one compiled into your binary. You can fix the
// problem by either regenerating this code with an older version of connect or updating the connect
// version compiled into your binary.
const _ = connect.IsAtLeastVersion1_13_0

const (
	// AuthorExecutorServiceName is the fully-qualified name of the AuthorExecutorService service.
	AuthorExecutorServiceName = "numinance.ports.authorexecutor.v1.AuthorExecutorService"
)

// These constants are the fully-qualified names of the RPCs defined in this package. They're
// exposed at runtime as Spec.Procedure and as the final two segments of the HTTP route.
//
// Note that these are different from the fully-qualified method names used by
// google.golang.org/protobuf/reflect/protoreflect. To convert from these constants to
// reflection-formatted method names, remove the leading slash and convert the remaining slash to a
// period.
const (
	// AuthorExecutorServiceCapabilitiesProcedure is the fully-qualified name of the
	// AuthorExecutorService's Capabilities RPC.
	AuthorExecutorServiceCapabilitiesProcedure = "/numinance.ports.authorexecutor.v1.AuthorExecutorService/Capabilities"
	// AuthorExecutorServiceExecuteProcedure is the fully-qualified name of the AuthorExecutorService's
	// Execute RPC.
	AuthorExecutorServiceExecuteProcedure = "/numinance.ports.authorexecutor.v1.AuthorExecutorService/Execute"
	// AuthorExecutorServicePlanProcedure is the fully-qualified name of the AuthorExecutorService's
	// Plan RPC.
	AuthorExecutorServicePlanProcedure = "/numinance.ports.authorexecutor.v1.AuthorExecutorService/Plan"
	// AuthorExecutorServiceStartSessionProcedure is the fully-qualified name of the
	// AuthorExecutorService's StartSession RPC.
	AuthorExecutorServiceStartSessionProcedure = "/numinance.ports.authorexecutor.v1.AuthorExecutorService/StartSession"
	// AuthorExecutorServiceGetPlanProcedure is the fully-qualified name of the AuthorExecutorService's
	// GetPlan RPC.
	AuthorExecutorServiceGetPlanProcedure = "/numinance.ports.authorexecutor.v1.AuthorExecutorService/GetPlan"
	// AuthorExecutorServiceResumeProcedure is the fully-qualified name of the AuthorExecutorService's
	// Resume RPC.
	AuthorExecutorServiceResumeProcedure = "/numinance.ports.authorexecutor.v1.AuthorExecutorService/Resume"
	// AuthorExecutorServiceSteerProcedure is the fully-qualified name of the AuthorExecutorService's
	// Steer RPC.
	AuthorExecutorServiceSteerProcedure = "/numinance.ports.authorexecutor.v1.AuthorExecutorService/Steer"
	// AuthorExecutorServiceAnswerProcedure is the fully-qualified name of the AuthorExecutorService's
	// Answer RPC.
	AuthorExecutorServiceAnswerProcedure = "/numinance.ports.authorexecutor.v1.AuthorExecutorService/Answer"
	// AuthorExecutorServiceApproveProcedure is the fully-qualified name of the AuthorExecutorService's
	// Approve RPC.
	AuthorExecutorServiceApproveProcedure = "/numinance.ports.authorexecutor.v1.AuthorExecutorService/Approve"
	// AuthorExecutorServiceInterruptProcedure is the fully-qualified name of the
	// AuthorExecutorService's Interrupt RPC.
	AuthorExecutorServiceInterruptProcedure = "/numinance.ports.authorexecutor.v1.AuthorExecutorService/Interrupt"
	// AuthorExecutorServiceCheckpointProcedure is the fully-qualified name of the
	// AuthorExecutorService's Checkpoint RPC.
	AuthorExecutorServiceCheckpointProcedure = "/numinance.ports.authorexecutor.v1.AuthorExecutorService/Checkpoint"
)

// AuthorExecutorServiceClient is a client for the
// numinance.ports.authorexecutor.v1.AuthorExecutorService service.
type AuthorExecutorServiceClient interface {
	// Capabilities returns the executor capabilities the adapter claims (ExecutorCapabilities). The host calls it just before Execute, as its own READ invocation with its own decision under the run's grant, and keeps the answer for that run only; the router reads the ExecutorManifest pinned in the lockfile, never this answer. An answer that names a capability the pinned manifest does not declare is a provider fault and the host dispatches no Execute for the run; a request whose allowed_capabilities name one the answer omits is refused.
	Capabilities(context.Context, *connect.Request[v1.CapabilitiesRequest]) (*connect.Response[v1.CapabilitiesResponse], error)
	// Deprecated in 1.3.0: replaced by StartSession with mode EXECUTE, or Resume of the planning session with mode EXECUTE (ADR 0075); still served for the deprecation window, and the host reports a call with a DEPRECATED diagnostic (not yet done: no host code emits it).
	// Execute runs the harness for one run of one work unit and streams its ExecutionEvents. MEDIUM: the harness writes only inside the disposable work-unit sandbox, and its effects outside it pass the egress proxy and the broker under the run's grant; the decision for a dispatch takes the higher of MEDIUM and the risk of every granted credential intent (from the broker catalog) and egress destination (from the signed network policy), and an unclassified one counts as PRIVILEGED. Not idempotent: a harness is not deterministic, so the host writes the dispatch of a run_id durably before dispatch, never dispatches a run_id twice, and a retry is a new run. No dry run: the plan was gated before Execute (PlanGate), the sandbox is discarded unless the candidate is assembled, and running the harness is the only way to learn what it would change.
	Execute(context.Context, *connect.Request[v1.ExecuteRequest]) (*connect.ServerStreamForClient[v1.ExecuteResponse], error)
	// Deprecated in 1.3.0: replaced by StartSession with mode PLAN and GetPlan (ADR 0075); still served for the deprecation window, and the host reports a call with a DEPRECATED diagnostic (not yet done: no host code emits it). Until the decision point decides a StartSession by its mode (ADR 0075, proposed; see StartSession), Plan stays the planning dispatch that the plan floor allows in Classified.
	// Plan runs the harness as the planning run of a Change: read only, in state Classified, before any plan exists, and streams the same ExecutionEvents as Execute, in PlanResponse. READ: the run writes nothing the Change keeps. The host runs it with a read-only worktree, allowed_paths empty, no credential_capabilities and no capability that writes, and refuses any request that breaks one of these before it dispatches; it never assembles a candidate from a Plan run; a FILE_CHANGED event of a Plan run breaks the stream. The plan it produces is a document the host stores as an artifact of the run, which the Engine parses as untrusted input and freezes as the plan digest before any write grant (and so any Execute) can be issued. The decision for a dispatch takes the higher of READ and the risk of every granted credential intent (from the broker catalog) and egress destination (from the signed network policy), and an unclassified one counts as PRIVILEGED, exactly as for Execute, so a planner that reaches a model through the egress proxy is decided at that risk. It is a verb of its own, and not an Execute without a work unit, because the policy decision point derives side effect from the verb alone and Execute is MEDIUM and bound to a gated plan (the plan floor), which a planning run precedes. Not idempotent and no dry run, for the reasons of Execute: a harness is not deterministic, the host writes the dispatch of a run_id durably before dispatch, never dispatches a run_id twice, and a retry is a new run. Plan declares no evidence types, as Execute declares none: the host records the stream of the run and the document it stores as its own evidence, and a provider claim is never a receipt. Plan is a capability, not a Core verb: an adapter that serves it claims EXECUTOR_CAPABILITY_STRUCTURED_PLAN in its Capabilities answer (negotiated through that verb, as the host does just before a run), and the host dispatches Plan only to an adapter whose answer contains it (a request whose allowed_capabilities name it is refused when the answer omits it, as for any capability). An adapter that does not serve it answers UNIMPLEMENTED even so, which the host treats as an executor that cannot plan: the run fails closed and no write grant is issued. Not yet done: no host code dispatches this RPC. Today a planning run is dispatched through Execute, on the fake executor only (the policy decision is still taken under the READ verb and the grant capability authorexecutor.plan); the Plan dispatch, the host refusal of an adapter that omits STRUCTURED_PLAN and the UNIMPLEMENTED fail-closed defence are owed with the read-only worktree prerequisite (ADR 0046, C4).
	Plan(context.Context, *connect.Request[v1.PlanRequest]) (*connect.ServerStreamForClient[v1.PlanResponse], error)
	// StartSession starts a harness session for one contract in mode PLAN or EXECUTE and streams its ExecutionEvents (session streams, file comment). The contract is the boundary, the acceptance criteria and the grant of the run, under every rule of ChangeExecutionRequest; in mode PLAN it also follows the read-only rules of Plan (no work unit, plan_ref naming the task, allowed_paths empty, no credential_capabilities, no capability that writes), the host never assembles a candidate from a PLAN run, and a FILE_CHANGED event breaks the stream. MEDIUM, the worst case over both modes: in mode EXECUTE the harness writes inside the disposable work-unit sandbox as under Execute. The decision for a dispatch takes the higher of MEDIUM and the risk of every granted credential intent and egress destination, as for Execute. The verb is decided at MEDIUM in mode PLAN too, so the plan floor refuses a planning StartSession in Classified until the decision point decides a session verb by its mode; that question is open (ADR 0075, proposed) and Plan remains the planning dispatch until it is settled. Not idempotent: a harness is not deterministic, so the host writes the dispatch of the session id and run_id durably before dispatch and never dispatches either twice; a retry is a new session. No dry run: the plan was gated before an EXECUTE session (PlanGate), a PLAN session writes nothing the Change keeps, and running the harness is the only way to learn what it would do. No evidence types: the host records the stream as its own receipts, as for Execute.
	StartSession(context.Context, *connect.Request[v1.StartSessionRequest]) (*connect.ServerStreamForClient[v1.StartSessionResponse], error)
	// GetPlan returns the plan a mode PLAN session produced, as a reference to the plan document the host stored for the session (the reference of its PLAN_PRODUCED event). The Engine parses the document as untrusted input and freezes it as the plan digest before any write grant is issued. FAILED_PRECONDITION for a session that has produced no plan yet; NOT_FOUND for a session the adapter does not hold. Served by an adapter that claims EXECUTOR_CAPABILITY_PLAN_MODE. A provider names only an artifact the host stored and handed to it for this session (the rule of ExecutionEvent.references); plugin/v1 has no upload yet, so until a plugin/v1 minor adds one a provider on the plugin protocol cannot name a new artifact and answers UNIMPLEMENTED.
	GetPlan(context.Context, *connect.Request[v1.GetPlanRequest]) (*connect.Response[v1.GetPlanResponse], error)
	// Resume continues an existing session as a new run under a new contract (a new run_id and grant_id, and the boundary of the new grant) in mode PLAN or EXECUTE, and streams its ExecutionEvents (session streams, file comment). It is how a session planned under a read-only grant continues after PlanGate under the newly issued write grant, and how the review-comment and self-heal loops reach the same session; the grant never changes during a run, and a new grant applies only at a Resume. The host resumes only a session whose last stream ended with EXECUTION_COMPLETED or INTERRUPTED, and refuses with FAILED_PRECONDITION a session that is running, failed or unknown. MEDIUM, NOT idempotent and no dry run for the reasons of StartSession: the host writes the dispatch of the run_id durably before dispatch and never dispatches it twice. Served by an adapter that claims EXECUTOR_CAPABILITY_SESSION_RESUME; otherwise the Engine falls back to a snapshot restart.
	Resume(context.Context, *connect.Request[v1.ResumeRequest]) (*connect.ServerStreamForClient[v1.ResumeResponse], error)
	// Steer delivers human guidance into the running session; the running stream then holds a STEER_RECEIVED event. The guidance is the content of message_ref, human text delivered labelled as guidance and never as authority: it can neither widen the grant nor change the boundary of the run. The human named in principal is recorded by the host as a co-author of the Change, who cannot approve it (design section 12). MEDIUM: guidance can redirect the whole run inside its grant. Idempotent by the host's key: a replay delivers the guidance once. No dry run: delivery is the whole effect. Served by an adapter that claims EXECUTOR_CAPABILITY_STEER; FAILED_PRECONDITION for a session that is not running.
	Steer(context.Context, *connect.Request[v1.SteerRequest]) (*connect.Response[v1.SteerResponse], error)
	// Answer replies to a question the harness asked (a QUESTION_ASKED event whose subject is question_id) with the content of answer_ref, human text delivered as an answer and never as authority. The human named in principal is recorded by the host as a co-author of the Change. MEDIUM: an answer can redirect the whole run inside its grant. Idempotent by the host's key and by question_id: a second answer to the same question is FAILED_PRECONDITION. No dry run: delivery is the whole effect. Served by an adapter that claims EXECUTOR_CAPABILITY_APPROVAL_CALLBACKS.
	Answer(context.Context, *connect.Request[v1.AnswerRequest]) (*connect.Response[v1.AnswerResponse], error)
	// Approve replies to an approval the session is waiting on with the decision the host recorded for it: the approval named approval_ref was decided by the policy decision point and its approvers outside the session, as decision_id, and the harness learns only the outcome. The decision is the host's, never the harness's or the model's: the host refuses a request whose decision_id is not a recorded decision for that approval of this session, and an allowed write still passes the broker, the egress proxy and the plugin host under the run's grant. MEDIUM: it releases a held action of the run. Idempotent by the host's key and by approval_ref: a second reply to the same approval is FAILED_PRECONDITION. No dry run: delivery is the whole effect. Served by an adapter that claims EXECUTOR_CAPABILITY_APPROVAL_CALLBACKS.
	Approve(context.Context, *connect.Request[v1.ApproveRequest]) (*connect.Response[v1.ApproveResponse], error)
	// Interrupt asks the running session to stop at its next safe point; the running stream then ends with INTERRUPTED and the session can be resumed. The host still ends the call at the deadline whatever the harness does. LOW: stopping is narrowly scoped and undone by Resume. Idempotent: an interrupt of a session that is stopping or stopped answers accepted and changes nothing. No dry run: the request is the whole effect. Served by an adapter that claims EXECUTOR_CAPABILITY_INTERRUPT; otherwise the host cancels the call.
	Interrupt(context.Context, *connect.Request[v1.InterruptRequest]) (*connect.Response[v1.InterruptResponse], error)
	// Checkpoint snapshots the workspace of the session and returns a reference to the snapshot the host stored, which a later snapshot restart starts from; the running stream holds a CHECKPOINT event that names the same reference. LOW: it writes a snapshot artifact and changes nothing in the worktree. Idempotent by the host's key: a replay answers the first snapshot. No dry run: the snapshot is the whole effect. Served by an adapter that claims EXECUTOR_CAPABILITY_CHECKPOINT. A provider names only an artifact the host stored and handed to it for this session (the rule of ExecutionEvent.references); plugin/v1 has no upload yet, so until a plugin/v1 minor adds one a provider on the plugin protocol cannot name a new artifact and answers UNIMPLEMENTED.
	Checkpoint(context.Context, *connect.Request[v1.CheckpointRequest]) (*connect.Response[v1.CheckpointResponse], error)
}

// NewAuthorExecutorServiceClient constructs a client for the
// numinance.ports.authorexecutor.v1.AuthorExecutorService service. By default, it uses the Connect
// protocol with the binary Protobuf Codec, asks for gzipped responses, and sends uncompressed
// requests. To use the gRPC or gRPC-Web protocols, supply the connect.WithGRPC() or
// connect.WithGRPCWeb() options.
//
// The URL supplied here should be the base URL for the Connect or gRPC server (for example,
// http://api.acme.com or https://acme.com/grpc).
func NewAuthorExecutorServiceClient(httpClient connect.HTTPClient, baseURL string, opts ...connect.ClientOption) AuthorExecutorServiceClient {
	baseURL = strings.TrimRight(baseURL, "/")
	authorExecutorServiceMethods := v1.File_numinance_ports_authorexecutor_v1_authorexecutor_proto.Services().ByName("AuthorExecutorService").Methods()
	return &authorExecutorServiceClient{
		capabilities: connect.NewClient[v1.CapabilitiesRequest, v1.CapabilitiesResponse](
			httpClient,
			baseURL+AuthorExecutorServiceCapabilitiesProcedure,
			connect.WithSchema(authorExecutorServiceMethods.ByName("Capabilities")),
			connect.WithClientOptions(opts...),
		),
		execute: connect.NewClient[v1.ExecuteRequest, v1.ExecuteResponse](
			httpClient,
			baseURL+AuthorExecutorServiceExecuteProcedure,
			connect.WithSchema(authorExecutorServiceMethods.ByName("Execute")),
			connect.WithClientOptions(opts...),
		),
		plan: connect.NewClient[v1.PlanRequest, v1.PlanResponse](
			httpClient,
			baseURL+AuthorExecutorServicePlanProcedure,
			connect.WithSchema(authorExecutorServiceMethods.ByName("Plan")),
			connect.WithClientOptions(opts...),
		),
		startSession: connect.NewClient[v1.StartSessionRequest, v1.StartSessionResponse](
			httpClient,
			baseURL+AuthorExecutorServiceStartSessionProcedure,
			connect.WithSchema(authorExecutorServiceMethods.ByName("StartSession")),
			connect.WithClientOptions(opts...),
		),
		getPlan: connect.NewClient[v1.GetPlanRequest, v1.GetPlanResponse](
			httpClient,
			baseURL+AuthorExecutorServiceGetPlanProcedure,
			connect.WithSchema(authorExecutorServiceMethods.ByName("GetPlan")),
			connect.WithClientOptions(opts...),
		),
		resume: connect.NewClient[v1.ResumeRequest, v1.ResumeResponse](
			httpClient,
			baseURL+AuthorExecutorServiceResumeProcedure,
			connect.WithSchema(authorExecutorServiceMethods.ByName("Resume")),
			connect.WithClientOptions(opts...),
		),
		steer: connect.NewClient[v1.SteerRequest, v1.SteerResponse](
			httpClient,
			baseURL+AuthorExecutorServiceSteerProcedure,
			connect.WithSchema(authorExecutorServiceMethods.ByName("Steer")),
			connect.WithClientOptions(opts...),
		),
		answer: connect.NewClient[v1.AnswerRequest, v1.AnswerResponse](
			httpClient,
			baseURL+AuthorExecutorServiceAnswerProcedure,
			connect.WithSchema(authorExecutorServiceMethods.ByName("Answer")),
			connect.WithClientOptions(opts...),
		),
		approve: connect.NewClient[v1.ApproveRequest, v1.ApproveResponse](
			httpClient,
			baseURL+AuthorExecutorServiceApproveProcedure,
			connect.WithSchema(authorExecutorServiceMethods.ByName("Approve")),
			connect.WithClientOptions(opts...),
		),
		interrupt: connect.NewClient[v1.InterruptRequest, v1.InterruptResponse](
			httpClient,
			baseURL+AuthorExecutorServiceInterruptProcedure,
			connect.WithSchema(authorExecutorServiceMethods.ByName("Interrupt")),
			connect.WithClientOptions(opts...),
		),
		checkpoint: connect.NewClient[v1.CheckpointRequest, v1.CheckpointResponse](
			httpClient,
			baseURL+AuthorExecutorServiceCheckpointProcedure,
			connect.WithSchema(authorExecutorServiceMethods.ByName("Checkpoint")),
			connect.WithClientOptions(opts...),
		),
	}
}

// authorExecutorServiceClient implements AuthorExecutorServiceClient.
type authorExecutorServiceClient struct {
	capabilities *connect.Client[v1.CapabilitiesRequest, v1.CapabilitiesResponse]
	execute      *connect.Client[v1.ExecuteRequest, v1.ExecuteResponse]
	plan         *connect.Client[v1.PlanRequest, v1.PlanResponse]
	startSession *connect.Client[v1.StartSessionRequest, v1.StartSessionResponse]
	getPlan      *connect.Client[v1.GetPlanRequest, v1.GetPlanResponse]
	resume       *connect.Client[v1.ResumeRequest, v1.ResumeResponse]
	steer        *connect.Client[v1.SteerRequest, v1.SteerResponse]
	answer       *connect.Client[v1.AnswerRequest, v1.AnswerResponse]
	approve      *connect.Client[v1.ApproveRequest, v1.ApproveResponse]
	interrupt    *connect.Client[v1.InterruptRequest, v1.InterruptResponse]
	checkpoint   *connect.Client[v1.CheckpointRequest, v1.CheckpointResponse]
}

// Capabilities calls numinance.ports.authorexecutor.v1.AuthorExecutorService.Capabilities.
func (c *authorExecutorServiceClient) Capabilities(ctx context.Context, req *connect.Request[v1.CapabilitiesRequest]) (*connect.Response[v1.CapabilitiesResponse], error) {
	return c.capabilities.CallUnary(ctx, req)
}

// Execute calls numinance.ports.authorexecutor.v1.AuthorExecutorService.Execute.
func (c *authorExecutorServiceClient) Execute(ctx context.Context, req *connect.Request[v1.ExecuteRequest]) (*connect.ServerStreamForClient[v1.ExecuteResponse], error) {
	return c.execute.CallServerStream(ctx, req)
}

// Plan calls numinance.ports.authorexecutor.v1.AuthorExecutorService.Plan.
func (c *authorExecutorServiceClient) Plan(ctx context.Context, req *connect.Request[v1.PlanRequest]) (*connect.ServerStreamForClient[v1.PlanResponse], error) {
	return c.plan.CallServerStream(ctx, req)
}

// StartSession calls numinance.ports.authorexecutor.v1.AuthorExecutorService.StartSession.
func (c *authorExecutorServiceClient) StartSession(ctx context.Context, req *connect.Request[v1.StartSessionRequest]) (*connect.ServerStreamForClient[v1.StartSessionResponse], error) {
	return c.startSession.CallServerStream(ctx, req)
}

// GetPlan calls numinance.ports.authorexecutor.v1.AuthorExecutorService.GetPlan.
func (c *authorExecutorServiceClient) GetPlan(ctx context.Context, req *connect.Request[v1.GetPlanRequest]) (*connect.Response[v1.GetPlanResponse], error) {
	return c.getPlan.CallUnary(ctx, req)
}

// Resume calls numinance.ports.authorexecutor.v1.AuthorExecutorService.Resume.
func (c *authorExecutorServiceClient) Resume(ctx context.Context, req *connect.Request[v1.ResumeRequest]) (*connect.ServerStreamForClient[v1.ResumeResponse], error) {
	return c.resume.CallServerStream(ctx, req)
}

// Steer calls numinance.ports.authorexecutor.v1.AuthorExecutorService.Steer.
func (c *authorExecutorServiceClient) Steer(ctx context.Context, req *connect.Request[v1.SteerRequest]) (*connect.Response[v1.SteerResponse], error) {
	return c.steer.CallUnary(ctx, req)
}

// Answer calls numinance.ports.authorexecutor.v1.AuthorExecutorService.Answer.
func (c *authorExecutorServiceClient) Answer(ctx context.Context, req *connect.Request[v1.AnswerRequest]) (*connect.Response[v1.AnswerResponse], error) {
	return c.answer.CallUnary(ctx, req)
}

// Approve calls numinance.ports.authorexecutor.v1.AuthorExecutorService.Approve.
func (c *authorExecutorServiceClient) Approve(ctx context.Context, req *connect.Request[v1.ApproveRequest]) (*connect.Response[v1.ApproveResponse], error) {
	return c.approve.CallUnary(ctx, req)
}

// Interrupt calls numinance.ports.authorexecutor.v1.AuthorExecutorService.Interrupt.
func (c *authorExecutorServiceClient) Interrupt(ctx context.Context, req *connect.Request[v1.InterruptRequest]) (*connect.Response[v1.InterruptResponse], error) {
	return c.interrupt.CallUnary(ctx, req)
}

// Checkpoint calls numinance.ports.authorexecutor.v1.AuthorExecutorService.Checkpoint.
func (c *authorExecutorServiceClient) Checkpoint(ctx context.Context, req *connect.Request[v1.CheckpointRequest]) (*connect.Response[v1.CheckpointResponse], error) {
	return c.checkpoint.CallUnary(ctx, req)
}

// AuthorExecutorServiceHandler is an implementation of the
// numinance.ports.authorexecutor.v1.AuthorExecutorService service.
type AuthorExecutorServiceHandler interface {
	// Capabilities returns the executor capabilities the adapter claims (ExecutorCapabilities). The host calls it just before Execute, as its own READ invocation with its own decision under the run's grant, and keeps the answer for that run only; the router reads the ExecutorManifest pinned in the lockfile, never this answer. An answer that names a capability the pinned manifest does not declare is a provider fault and the host dispatches no Execute for the run; a request whose allowed_capabilities name one the answer omits is refused.
	Capabilities(context.Context, *connect.Request[v1.CapabilitiesRequest]) (*connect.Response[v1.CapabilitiesResponse], error)
	// Deprecated in 1.3.0: replaced by StartSession with mode EXECUTE, or Resume of the planning session with mode EXECUTE (ADR 0075); still served for the deprecation window, and the host reports a call with a DEPRECATED diagnostic (not yet done: no host code emits it).
	// Execute runs the harness for one run of one work unit and streams its ExecutionEvents. MEDIUM: the harness writes only inside the disposable work-unit sandbox, and its effects outside it pass the egress proxy and the broker under the run's grant; the decision for a dispatch takes the higher of MEDIUM and the risk of every granted credential intent (from the broker catalog) and egress destination (from the signed network policy), and an unclassified one counts as PRIVILEGED. Not idempotent: a harness is not deterministic, so the host writes the dispatch of a run_id durably before dispatch, never dispatches a run_id twice, and a retry is a new run. No dry run: the plan was gated before Execute (PlanGate), the sandbox is discarded unless the candidate is assembled, and running the harness is the only way to learn what it would change.
	Execute(context.Context, *connect.Request[v1.ExecuteRequest], *connect.ServerStream[v1.ExecuteResponse]) error
	// Deprecated in 1.3.0: replaced by StartSession with mode PLAN and GetPlan (ADR 0075); still served for the deprecation window, and the host reports a call with a DEPRECATED diagnostic (not yet done: no host code emits it). Until the decision point decides a StartSession by its mode (ADR 0075, proposed; see StartSession), Plan stays the planning dispatch that the plan floor allows in Classified.
	// Plan runs the harness as the planning run of a Change: read only, in state Classified, before any plan exists, and streams the same ExecutionEvents as Execute, in PlanResponse. READ: the run writes nothing the Change keeps. The host runs it with a read-only worktree, allowed_paths empty, no credential_capabilities and no capability that writes, and refuses any request that breaks one of these before it dispatches; it never assembles a candidate from a Plan run; a FILE_CHANGED event of a Plan run breaks the stream. The plan it produces is a document the host stores as an artifact of the run, which the Engine parses as untrusted input and freezes as the plan digest before any write grant (and so any Execute) can be issued. The decision for a dispatch takes the higher of READ and the risk of every granted credential intent (from the broker catalog) and egress destination (from the signed network policy), and an unclassified one counts as PRIVILEGED, exactly as for Execute, so a planner that reaches a model through the egress proxy is decided at that risk. It is a verb of its own, and not an Execute without a work unit, because the policy decision point derives side effect from the verb alone and Execute is MEDIUM and bound to a gated plan (the plan floor), which a planning run precedes. Not idempotent and no dry run, for the reasons of Execute: a harness is not deterministic, the host writes the dispatch of a run_id durably before dispatch, never dispatches a run_id twice, and a retry is a new run. Plan declares no evidence types, as Execute declares none: the host records the stream of the run and the document it stores as its own evidence, and a provider claim is never a receipt. Plan is a capability, not a Core verb: an adapter that serves it claims EXECUTOR_CAPABILITY_STRUCTURED_PLAN in its Capabilities answer (negotiated through that verb, as the host does just before a run), and the host dispatches Plan only to an adapter whose answer contains it (a request whose allowed_capabilities name it is refused when the answer omits it, as for any capability). An adapter that does not serve it answers UNIMPLEMENTED even so, which the host treats as an executor that cannot plan: the run fails closed and no write grant is issued. Not yet done: no host code dispatches this RPC. Today a planning run is dispatched through Execute, on the fake executor only (the policy decision is still taken under the READ verb and the grant capability authorexecutor.plan); the Plan dispatch, the host refusal of an adapter that omits STRUCTURED_PLAN and the UNIMPLEMENTED fail-closed defence are owed with the read-only worktree prerequisite (ADR 0046, C4).
	Plan(context.Context, *connect.Request[v1.PlanRequest], *connect.ServerStream[v1.PlanResponse]) error
	// StartSession starts a harness session for one contract in mode PLAN or EXECUTE and streams its ExecutionEvents (session streams, file comment). The contract is the boundary, the acceptance criteria and the grant of the run, under every rule of ChangeExecutionRequest; in mode PLAN it also follows the read-only rules of Plan (no work unit, plan_ref naming the task, allowed_paths empty, no credential_capabilities, no capability that writes), the host never assembles a candidate from a PLAN run, and a FILE_CHANGED event breaks the stream. MEDIUM, the worst case over both modes: in mode EXECUTE the harness writes inside the disposable work-unit sandbox as under Execute. The decision for a dispatch takes the higher of MEDIUM and the risk of every granted credential intent and egress destination, as for Execute. The verb is decided at MEDIUM in mode PLAN too, so the plan floor refuses a planning StartSession in Classified until the decision point decides a session verb by its mode; that question is open (ADR 0075, proposed) and Plan remains the planning dispatch until it is settled. Not idempotent: a harness is not deterministic, so the host writes the dispatch of the session id and run_id durably before dispatch and never dispatches either twice; a retry is a new session. No dry run: the plan was gated before an EXECUTE session (PlanGate), a PLAN session writes nothing the Change keeps, and running the harness is the only way to learn what it would do. No evidence types: the host records the stream as its own receipts, as for Execute.
	StartSession(context.Context, *connect.Request[v1.StartSessionRequest], *connect.ServerStream[v1.StartSessionResponse]) error
	// GetPlan returns the plan a mode PLAN session produced, as a reference to the plan document the host stored for the session (the reference of its PLAN_PRODUCED event). The Engine parses the document as untrusted input and freezes it as the plan digest before any write grant is issued. FAILED_PRECONDITION for a session that has produced no plan yet; NOT_FOUND for a session the adapter does not hold. Served by an adapter that claims EXECUTOR_CAPABILITY_PLAN_MODE. A provider names only an artifact the host stored and handed to it for this session (the rule of ExecutionEvent.references); plugin/v1 has no upload yet, so until a plugin/v1 minor adds one a provider on the plugin protocol cannot name a new artifact and answers UNIMPLEMENTED.
	GetPlan(context.Context, *connect.Request[v1.GetPlanRequest]) (*connect.Response[v1.GetPlanResponse], error)
	// Resume continues an existing session as a new run under a new contract (a new run_id and grant_id, and the boundary of the new grant) in mode PLAN or EXECUTE, and streams its ExecutionEvents (session streams, file comment). It is how a session planned under a read-only grant continues after PlanGate under the newly issued write grant, and how the review-comment and self-heal loops reach the same session; the grant never changes during a run, and a new grant applies only at a Resume. The host resumes only a session whose last stream ended with EXECUTION_COMPLETED or INTERRUPTED, and refuses with FAILED_PRECONDITION a session that is running, failed or unknown. MEDIUM, NOT idempotent and no dry run for the reasons of StartSession: the host writes the dispatch of the run_id durably before dispatch and never dispatches it twice. Served by an adapter that claims EXECUTOR_CAPABILITY_SESSION_RESUME; otherwise the Engine falls back to a snapshot restart.
	Resume(context.Context, *connect.Request[v1.ResumeRequest], *connect.ServerStream[v1.ResumeResponse]) error
	// Steer delivers human guidance into the running session; the running stream then holds a STEER_RECEIVED event. The guidance is the content of message_ref, human text delivered labelled as guidance and never as authority: it can neither widen the grant nor change the boundary of the run. The human named in principal is recorded by the host as a co-author of the Change, who cannot approve it (design section 12). MEDIUM: guidance can redirect the whole run inside its grant. Idempotent by the host's key: a replay delivers the guidance once. No dry run: delivery is the whole effect. Served by an adapter that claims EXECUTOR_CAPABILITY_STEER; FAILED_PRECONDITION for a session that is not running.
	Steer(context.Context, *connect.Request[v1.SteerRequest]) (*connect.Response[v1.SteerResponse], error)
	// Answer replies to a question the harness asked (a QUESTION_ASKED event whose subject is question_id) with the content of answer_ref, human text delivered as an answer and never as authority. The human named in principal is recorded by the host as a co-author of the Change. MEDIUM: an answer can redirect the whole run inside its grant. Idempotent by the host's key and by question_id: a second answer to the same question is FAILED_PRECONDITION. No dry run: delivery is the whole effect. Served by an adapter that claims EXECUTOR_CAPABILITY_APPROVAL_CALLBACKS.
	Answer(context.Context, *connect.Request[v1.AnswerRequest]) (*connect.Response[v1.AnswerResponse], error)
	// Approve replies to an approval the session is waiting on with the decision the host recorded for it: the approval named approval_ref was decided by the policy decision point and its approvers outside the session, as decision_id, and the harness learns only the outcome. The decision is the host's, never the harness's or the model's: the host refuses a request whose decision_id is not a recorded decision for that approval of this session, and an allowed write still passes the broker, the egress proxy and the plugin host under the run's grant. MEDIUM: it releases a held action of the run. Idempotent by the host's key and by approval_ref: a second reply to the same approval is FAILED_PRECONDITION. No dry run: delivery is the whole effect. Served by an adapter that claims EXECUTOR_CAPABILITY_APPROVAL_CALLBACKS.
	Approve(context.Context, *connect.Request[v1.ApproveRequest]) (*connect.Response[v1.ApproveResponse], error)
	// Interrupt asks the running session to stop at its next safe point; the running stream then ends with INTERRUPTED and the session can be resumed. The host still ends the call at the deadline whatever the harness does. LOW: stopping is narrowly scoped and undone by Resume. Idempotent: an interrupt of a session that is stopping or stopped answers accepted and changes nothing. No dry run: the request is the whole effect. Served by an adapter that claims EXECUTOR_CAPABILITY_INTERRUPT; otherwise the host cancels the call.
	Interrupt(context.Context, *connect.Request[v1.InterruptRequest]) (*connect.Response[v1.InterruptResponse], error)
	// Checkpoint snapshots the workspace of the session and returns a reference to the snapshot the host stored, which a later snapshot restart starts from; the running stream holds a CHECKPOINT event that names the same reference. LOW: it writes a snapshot artifact and changes nothing in the worktree. Idempotent by the host's key: a replay answers the first snapshot. No dry run: the snapshot is the whole effect. Served by an adapter that claims EXECUTOR_CAPABILITY_CHECKPOINT. A provider names only an artifact the host stored and handed to it for this session (the rule of ExecutionEvent.references); plugin/v1 has no upload yet, so until a plugin/v1 minor adds one a provider on the plugin protocol cannot name a new artifact and answers UNIMPLEMENTED.
	Checkpoint(context.Context, *connect.Request[v1.CheckpointRequest]) (*connect.Response[v1.CheckpointResponse], error)
}

// NewAuthorExecutorServiceHandler builds an HTTP handler from the service implementation. It
// returns the path on which to mount the handler and the handler itself.
//
// By default, handlers support the Connect, gRPC, and gRPC-Web protocols with the binary Protobuf
// and JSON codecs. They also support gzip compression.
func NewAuthorExecutorServiceHandler(svc AuthorExecutorServiceHandler, opts ...connect.HandlerOption) (string, http.Handler) {
	authorExecutorServiceMethods := v1.File_numinance_ports_authorexecutor_v1_authorexecutor_proto.Services().ByName("AuthorExecutorService").Methods()
	authorExecutorServiceCapabilitiesHandler := connect.NewUnaryHandler(
		AuthorExecutorServiceCapabilitiesProcedure,
		svc.Capabilities,
		connect.WithSchema(authorExecutorServiceMethods.ByName("Capabilities")),
		connect.WithHandlerOptions(opts...),
	)
	authorExecutorServiceExecuteHandler := connect.NewServerStreamHandler(
		AuthorExecutorServiceExecuteProcedure,
		svc.Execute,
		connect.WithSchema(authorExecutorServiceMethods.ByName("Execute")),
		connect.WithHandlerOptions(opts...),
	)
	authorExecutorServicePlanHandler := connect.NewServerStreamHandler(
		AuthorExecutorServicePlanProcedure,
		svc.Plan,
		connect.WithSchema(authorExecutorServiceMethods.ByName("Plan")),
		connect.WithHandlerOptions(opts...),
	)
	authorExecutorServiceStartSessionHandler := connect.NewServerStreamHandler(
		AuthorExecutorServiceStartSessionProcedure,
		svc.StartSession,
		connect.WithSchema(authorExecutorServiceMethods.ByName("StartSession")),
		connect.WithHandlerOptions(opts...),
	)
	authorExecutorServiceGetPlanHandler := connect.NewUnaryHandler(
		AuthorExecutorServiceGetPlanProcedure,
		svc.GetPlan,
		connect.WithSchema(authorExecutorServiceMethods.ByName("GetPlan")),
		connect.WithHandlerOptions(opts...),
	)
	authorExecutorServiceResumeHandler := connect.NewServerStreamHandler(
		AuthorExecutorServiceResumeProcedure,
		svc.Resume,
		connect.WithSchema(authorExecutorServiceMethods.ByName("Resume")),
		connect.WithHandlerOptions(opts...),
	)
	authorExecutorServiceSteerHandler := connect.NewUnaryHandler(
		AuthorExecutorServiceSteerProcedure,
		svc.Steer,
		connect.WithSchema(authorExecutorServiceMethods.ByName("Steer")),
		connect.WithHandlerOptions(opts...),
	)
	authorExecutorServiceAnswerHandler := connect.NewUnaryHandler(
		AuthorExecutorServiceAnswerProcedure,
		svc.Answer,
		connect.WithSchema(authorExecutorServiceMethods.ByName("Answer")),
		connect.WithHandlerOptions(opts...),
	)
	authorExecutorServiceApproveHandler := connect.NewUnaryHandler(
		AuthorExecutorServiceApproveProcedure,
		svc.Approve,
		connect.WithSchema(authorExecutorServiceMethods.ByName("Approve")),
		connect.WithHandlerOptions(opts...),
	)
	authorExecutorServiceInterruptHandler := connect.NewUnaryHandler(
		AuthorExecutorServiceInterruptProcedure,
		svc.Interrupt,
		connect.WithSchema(authorExecutorServiceMethods.ByName("Interrupt")),
		connect.WithHandlerOptions(opts...),
	)
	authorExecutorServiceCheckpointHandler := connect.NewUnaryHandler(
		AuthorExecutorServiceCheckpointProcedure,
		svc.Checkpoint,
		connect.WithSchema(authorExecutorServiceMethods.ByName("Checkpoint")),
		connect.WithHandlerOptions(opts...),
	)
	return "/numinance.ports.authorexecutor.v1.AuthorExecutorService/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case AuthorExecutorServiceCapabilitiesProcedure:
			authorExecutorServiceCapabilitiesHandler.ServeHTTP(w, r)
		case AuthorExecutorServiceExecuteProcedure:
			authorExecutorServiceExecuteHandler.ServeHTTP(w, r)
		case AuthorExecutorServicePlanProcedure:
			authorExecutorServicePlanHandler.ServeHTTP(w, r)
		case AuthorExecutorServiceStartSessionProcedure:
			authorExecutorServiceStartSessionHandler.ServeHTTP(w, r)
		case AuthorExecutorServiceGetPlanProcedure:
			authorExecutorServiceGetPlanHandler.ServeHTTP(w, r)
		case AuthorExecutorServiceResumeProcedure:
			authorExecutorServiceResumeHandler.ServeHTTP(w, r)
		case AuthorExecutorServiceSteerProcedure:
			authorExecutorServiceSteerHandler.ServeHTTP(w, r)
		case AuthorExecutorServiceAnswerProcedure:
			authorExecutorServiceAnswerHandler.ServeHTTP(w, r)
		case AuthorExecutorServiceApproveProcedure:
			authorExecutorServiceApproveHandler.ServeHTTP(w, r)
		case AuthorExecutorServiceInterruptProcedure:
			authorExecutorServiceInterruptHandler.ServeHTTP(w, r)
		case AuthorExecutorServiceCheckpointProcedure:
			authorExecutorServiceCheckpointHandler.ServeHTTP(w, r)
		default:
			http.NotFound(w, r)
		}
	})
}

// UnimplementedAuthorExecutorServiceHandler returns CodeUnimplemented from all methods.
type UnimplementedAuthorExecutorServiceHandler struct{}

func (UnimplementedAuthorExecutorServiceHandler) Capabilities(context.Context, *connect.Request[v1.CapabilitiesRequest]) (*connect.Response[v1.CapabilitiesResponse], error) {
	return nil, connect.NewError(connect.CodeUnimplemented, errors.New("numinance.ports.authorexecutor.v1.AuthorExecutorService.Capabilities is not implemented"))
}

func (UnimplementedAuthorExecutorServiceHandler) Execute(context.Context, *connect.Request[v1.ExecuteRequest], *connect.ServerStream[v1.ExecuteResponse]) error {
	return connect.NewError(connect.CodeUnimplemented, errors.New("numinance.ports.authorexecutor.v1.AuthorExecutorService.Execute is not implemented"))
}

func (UnimplementedAuthorExecutorServiceHandler) Plan(context.Context, *connect.Request[v1.PlanRequest], *connect.ServerStream[v1.PlanResponse]) error {
	return connect.NewError(connect.CodeUnimplemented, errors.New("numinance.ports.authorexecutor.v1.AuthorExecutorService.Plan is not implemented"))
}

func (UnimplementedAuthorExecutorServiceHandler) StartSession(context.Context, *connect.Request[v1.StartSessionRequest], *connect.ServerStream[v1.StartSessionResponse]) error {
	return connect.NewError(connect.CodeUnimplemented, errors.New("numinance.ports.authorexecutor.v1.AuthorExecutorService.StartSession is not implemented"))
}

func (UnimplementedAuthorExecutorServiceHandler) GetPlan(context.Context, *connect.Request[v1.GetPlanRequest]) (*connect.Response[v1.GetPlanResponse], error) {
	return nil, connect.NewError(connect.CodeUnimplemented, errors.New("numinance.ports.authorexecutor.v1.AuthorExecutorService.GetPlan is not implemented"))
}

func (UnimplementedAuthorExecutorServiceHandler) Resume(context.Context, *connect.Request[v1.ResumeRequest], *connect.ServerStream[v1.ResumeResponse]) error {
	return connect.NewError(connect.CodeUnimplemented, errors.New("numinance.ports.authorexecutor.v1.AuthorExecutorService.Resume is not implemented"))
}

func (UnimplementedAuthorExecutorServiceHandler) Steer(context.Context, *connect.Request[v1.SteerRequest]) (*connect.Response[v1.SteerResponse], error) {
	return nil, connect.NewError(connect.CodeUnimplemented, errors.New("numinance.ports.authorexecutor.v1.AuthorExecutorService.Steer is not implemented"))
}

func (UnimplementedAuthorExecutorServiceHandler) Answer(context.Context, *connect.Request[v1.AnswerRequest]) (*connect.Response[v1.AnswerResponse], error) {
	return nil, connect.NewError(connect.CodeUnimplemented, errors.New("numinance.ports.authorexecutor.v1.AuthorExecutorService.Answer is not implemented"))
}

func (UnimplementedAuthorExecutorServiceHandler) Approve(context.Context, *connect.Request[v1.ApproveRequest]) (*connect.Response[v1.ApproveResponse], error) {
	return nil, connect.NewError(connect.CodeUnimplemented, errors.New("numinance.ports.authorexecutor.v1.AuthorExecutorService.Approve is not implemented"))
}

func (UnimplementedAuthorExecutorServiceHandler) Interrupt(context.Context, *connect.Request[v1.InterruptRequest]) (*connect.Response[v1.InterruptResponse], error) {
	return nil, connect.NewError(connect.CodeUnimplemented, errors.New("numinance.ports.authorexecutor.v1.AuthorExecutorService.Interrupt is not implemented"))
}

func (UnimplementedAuthorExecutorServiceHandler) Checkpoint(context.Context, *connect.Request[v1.CheckpointRequest]) (*connect.Response[v1.CheckpointResponse], error) {
	return nil, connect.NewError(connect.CodeUnimplemented, errors.New("numinance.ports.authorexecutor.v1.AuthorExecutorService.Checkpoint is not implemented"))
}
