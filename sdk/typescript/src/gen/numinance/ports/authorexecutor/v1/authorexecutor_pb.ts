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

// @generated by protoc-gen-es v2.16.0 with parameter "target=ts"
// @generated from file numinance/ports/authorexecutor/v1/authorexecutor.proto (package numinance.ports.authorexecutor.v1, syntax proto3)
/* eslint-disable */

import type { GenEnum, GenFile, GenMessage, GenService } from "@bufbuild/protobuf/codegenv2";
import { enumDesc, fileDesc, messageDesc, serviceDesc } from "@bufbuild/protobuf/codegenv2";
import type { Duration, Timestamp } from "@bufbuild/protobuf/wkt";
import { file_google_protobuf_duration, file_google_protobuf_timestamp } from "@bufbuild/protobuf/wkt";
import { file_numinance_annotations_v1_annotations } from "../../../annotations/v1/annotations_pb";
import type { DecisionOutcome, Digest, ExecutorCapability, Reference } from "../../../types/v1/types_pb";
import { file_numinance_types_v1_types } from "../../../types/v1/types_pb";
import type { Message } from "@bufbuild/protobuf";

/**
 * Describes the file numinance/ports/authorexecutor/v1/authorexecutor.proto.
 */
export const file_numinance_ports_authorexecutor_v1_authorexecutor: GenFile = /*@__PURE__*/
  fileDesc("CjZudW1pbmFuY2UvcG9ydHMvYXV0aG9yZXhlY3V0b3IvdjEvYXV0aG9yZXhlY3V0b3IucHJvdG8SIW51bWluYW5jZS5wb3J0cy5hdXRob3JleGVjdXRvci52MSIVChNDYXBhYmlsaXRpZXNSZXF1ZXN0ImEKFENhcGFiaWxpdGllc1Jlc3BvbnNlEkkKDGNhcGFiaWxpdGllcxgBIAMoDjImLm51bWluYW5jZS50eXBlcy52MS5FeGVjdXRvckNhcGFiaWxpdHlCC5K1GAcKBTEuMC4wIrEBCg5FeGVjdXRlUmVxdWVzdBKeAQoHcmVxdWVzdBgBIAEoCzI5Lm51bWluYW5jZS5wb3J0cy5hdXRob3JleGVjdXRvci52MS5DaGFuZ2VFeGVjdXRpb25SZXF1ZXN0QlKStRhOCgUxLjAuMBIFMS4zLjAaPm51bWluYW5jZS5wb3J0cy5hdXRob3JleGVjdXRvci52MS5TdGFydFNlc3Npb25SZXF1ZXN0LmNvbnRyYWN0Iq4BCgtQbGFuUmVxdWVzdBKeAQoHcmVxdWVzdBgBIAEoCzI5Lm51bWluYW5jZS5wb3J0cy5hdXRob3JleGVjdXRvci52MS5DaGFuZ2VFeGVjdXRpb25SZXF1ZXN0QlKStRhOCgUxLjAuMBIFMS4zLjAaPm51bWluYW5jZS5wb3J0cy5hdXRob3JleGVjdXRvci52MS5TdGFydFNlc3Npb25SZXF1ZXN0LmNvbnRyYWN0Il0KDFBsYW5SZXNwb25zZRJNCgVldmVudBgBIAEoCzIxLm51bWluYW5jZS5wb3J0cy5hdXRob3JleGVjdXRvci52MS5FeGVjdXRpb25FdmVudEILkrUYBwoFMS4wLjAiYAoPRXhlY3V0ZVJlc3BvbnNlEk0KBWV2ZW50GAEgASgLMjEubnVtaW5hbmNlLnBvcnRzLmF1dGhvcmV4ZWN1dG9yLnYxLkV4ZWN1dGlvbkV2ZW50QguStRgHCgUxLjAuMCKICwoWQ2hhbmdlRXhlY3V0aW9uUmVxdWVzdBIeCgljaGFuZ2VfaWQYASABKAlCC5K1GAcKBTEuMC4wEiEKDHdvcmtfdW5pdF9pZBgCIAEoCUILkrUYBwoFMS4wLjASGwoGcnVuX2lkGAMgASgJQguStRgHCgUxLjAuMBIdCghncmFudF9pZBgEIAEoCUILkrUYBwoFMS4wLjASQgoRcmVwb3NpdG9yeV9kaWdlc3QYBSABKAsyGi5udW1pbmFuY2UudHlwZXMudjEuRGlnZXN0QguStRgHCgUxLjAuMBJCCgx3b3JrdHJlZV9yZWYYBiABKAsyHS5udW1pbmFuY2UudHlwZXMudjEuUmVmZXJlbmNlQg2StRgJCgUxLjAuMCgBEjwKCHRhc2tfcmVmGAcgASgLMh0ubnVtaW5hbmNlLnR5cGVzLnYxLlJlZmVyZW5jZUILkrUYBwoFMS4wLjASPAoIcGxhbl9yZWYYCCABKAsyHS5udW1pbmFuY2UudHlwZXMudjEuUmVmZXJlbmNlQguStRgHCgUxLjAuMBJGChJjb250ZXh0X2J1bmRsZV9yZWYYCSABKAsyHS5udW1pbmFuY2UudHlwZXMudjEuUmVmZXJlbmNlQguStRgHCgUxLjAuMBIgCgtleGVjdXRvcl9pZBgKIAEoCUILkrUYBwoFMS4wLjASHQoIbW9kZWxfaWQYCyABKAlCC5K1GAcKBTEuMC4wEiIKDWFsbG93ZWRfcGF0aHMYDCADKAlCC5K1GAcKBTEuMC4wEiEKDGRlbmllZF9wYXRocxgNIAMoCUILkrUYBwoFMS4wLjASUQoUYWxsb3dlZF9jYXBhYmlsaXRpZXMYDiADKA4yJi5udW1pbmFuY2UudHlwZXMudjEuRXhlY3V0b3JDYXBhYmlsaXR5QguStRgHCgUxLjAuMBJIChJuZXR3b3JrX3BvbGljeV9yZWYYDyABKAsyHS5udW1pbmFuY2UudHlwZXMudjEuUmVmZXJlbmNlQg2StRgJCgUxLjAuMCgBEiwKF2NyZWRlbnRpYWxfY2FwYWJpbGl0aWVzGBAgAygJQguStRgHCgUxLjAuMBJPCgZidWRnZXQYESABKAsyMi5udW1pbmFuY2UucG9ydHMuYXV0aG9yZXhlY3V0b3IudjEuRXhlY3V0aW9uQnVkZ2V0QguStRgHCgUxLjAuMBI5CghkZWFkbGluZRgSIAEoCzIaLmdvb2dsZS5wcm90b2J1Zi5UaW1lc3RhbXBCC5K1GAcKBTEuMC4wEkkKFXRlc3RfcmVxdWlyZW1lbnRzX3JlZhgTIAEoCzIdLm51bWluYW5jZS50eXBlcy52MS5SZWZlcmVuY2VCC5K1GAcKBTEuMC4wEigKE3Byb3RlY3RlZF9yZXNvdXJjZXMYFCADKAlCC5K1GAcKBTEuMC4wEkMKEmVudmlyb25tZW50X2RpZ2VzdBgVIAEoCzIaLm51bWluYW5jZS50eXBlcy52MS5EaWdlc3RCC5K1GAcKBTEuMC4wEj4KDXBvbGljeV9kaWdlc3QYFiABKAsyGi5udW1pbmFuY2UudHlwZXMudjEuRGlnZXN0QguStRgHCgUxLjAuMBI/Cg5wcm9maWxlX2RpZ2VzdBgXIAEoCzIaLm51bWluYW5jZS50eXBlcy52MS5EaWdlc3RCC5K1GAcKBTEuMC4wEkAKDGZpbmRpbmdzX3JlZhgYIAEoCzIdLm51bWluYW5jZS50eXBlcy52MS5SZWZlcmVuY2VCC5K1GAcKBTEuMy4wEkcKE3Jldmlld19maW5kaW5nc19yZWYYGSABKAsyHS5udW1pbmFuY2UudHlwZXMudjEuUmVmZXJlbmNlQguStRgHCgUxLjMuMCLfAwoPRXhlY3V0aW9uQnVkZ2V0EhsKBnRva2VucxgBIAEoDUILkrUYBwoFMS4wLjASaQoKdG9vbF9jYWxscxgCIAEoDUJVkrUYUQoFMS4wLjASBTEuMy4wGkFudW1pbmFuY2UucG9ydHMuYXV0aG9yZXhlY3V0b3IudjEuRXhlY3V0aW9uQnVkZ2V0LmNvc3RfdXNkX21pY3JvcxIiCg1maWxlc19jaGFuZ2VkGAMgASgNQguStRgHCgUxLjAuMBIiCg1saW5lc19jaGFuZ2VkGAQgASgNQguStRgHCgUxLjAuMBIpChRuZXR3b3JrX2Rlc3RpbmF0aW9ucxgFIAEoDUILkrUYBwoFMS4wLjASJAoPY29zdF91c2RfbWljcm9zGAYgASgEQguStRgHCgUxLjMuMBI6Cgp3YWxsX2Nsb2NrGAcgASgLMhkuZ29vZ2xlLnByb3RvYnVmLkR1cmF0aW9uQguStRgHCgUxLjMuMBIiCg1nYXRld2F5X2J5dGVzGAggASgEQguStRgHCgUxLjMuMBJLCgVidXJzdBgJIAEoCzIvLm51bWluYW5jZS5wb3J0cy5hdXRob3JleGVjdXRvci52MS5CdXJzdENlaWxpbmdCC5K1GAcKBTEuMy4wIowBCgxCdXJzdENlaWxpbmcSJAoPY29zdF91c2RfbWljcm9zGAEgASgEQguStRgHCgUxLjMuMBI6Cgp3YWxsX2Nsb2NrGAIgASgLMhkuZ29vZ2xlLnByb3RvYnVmLkR1cmF0aW9uQguStRgHCgUxLjMuMBIaCgVieXRlcxgDIAEoBEILkrUYBwoFMS4zLjAinQIKDkV4ZWN1dGlvbkV2ZW50ElAKBHR5cGUYASABKA4yNS5udW1pbmFuY2UucG9ydHMuYXV0aG9yZXhlY3V0b3IudjEuRXhlY3V0aW9uRXZlbnRUeXBlQguStRgHCgUxLjAuMBIdCghzZXF1ZW5jZRgCIAEoBEILkrUYBwoFMS4wLjASPAoLb2NjdXJyZWRfYXQYAyABKAsyGi5nb29nbGUucHJvdG9idWYuVGltZXN0YW1wQguStRgHCgUxLjAuMBIcCgdzdWJqZWN0GAQgASgJQguStRgHCgUxLjAuMBI+CgpyZWZlcmVuY2VzGAUgAygLMh0ubnVtaW5hbmNlLnR5cGVzLnYxLlJlZmVyZW5jZUILkrUYBwoFMS4wLjAi2wEKE1N0YXJ0U2Vzc2lvblJlcXVlc3QSHwoKc2Vzc2lvbl9pZBgBIAEoCUILkrUYBwoFMS4zLjASSQoEbW9kZRgCIAEoDjIuLm51bWluYW5jZS5wb3J0cy5hdXRob3JleGVjdXRvci52MS5TZXNzaW9uTW9kZUILkrUYBwoFMS4zLjASWAoIY29udHJhY3QYAyABKAsyOS5udW1pbmFuY2UucG9ydHMuYXV0aG9yZXhlY3V0b3IudjEuQ2hhbmdlRXhlY3V0aW9uUmVxdWVzdEILkrUYBwoFMS4zLjAihgEKFFN0YXJ0U2Vzc2lvblJlc3BvbnNlEh8KCnNlc3Npb25faWQYASABKAlCC5K1GAcKBTEuMy4wEk0KBWV2ZW50GAIgASgLMjEubnVtaW5hbmNlLnBvcnRzLmF1dGhvcmV4ZWN1dG9yLnYxLkV4ZWN1dGlvbkV2ZW50QguStRgHCgUxLjMuMCIxCg5HZXRQbGFuUmVxdWVzdBIfCgpzZXNzaW9uX2lkGAEgASgJQguStRgHCgUxLjMuMCJPCg9HZXRQbGFuUmVzcG9uc2USPAoIcGxhbl9yZWYYASABKAsyHS5udW1pbmFuY2UudHlwZXMudjEuUmVmZXJlbmNlQguStRgHCgUxLjMuMCLVAQoNUmVzdW1lUmVxdWVzdBIfCgpzZXNzaW9uX2lkGAEgASgJQguStRgHCgUxLjMuMBJJCgRtb2RlGAIgASgOMi4ubnVtaW5hbmNlLnBvcnRzLmF1dGhvcmV4ZWN1dG9yLnYxLlNlc3Npb25Nb2RlQguStRgHCgUxLjMuMBJYCghjb250cmFjdBgDIAEoCzI5Lm51bWluYW5jZS5wb3J0cy5hdXRob3JleGVjdXRvci52MS5DaGFuZ2VFeGVjdXRpb25SZXF1ZXN0QguStRgHCgUxLjMuMCKAAQoOUmVzdW1lUmVzcG9uc2USHwoKc2Vzc2lvbl9pZBgBIAEoCUILkrUYBwoFMS4zLjASTQoFZXZlbnQYAiABKAsyMS5udW1pbmFuY2UucG9ydHMuYXV0aG9yZXhlY3V0b3IudjEuRXhlY3V0aW9uRXZlbnRCC5K1GAcKBTEuMy4wIpIBCgxTdGVlclJlcXVlc3QSHwoKc2Vzc2lvbl9pZBgBIAEoCUILkrUYBwoFMS4zLjASPwoLbWVzc2FnZV9yZWYYAiABKAsyHS5udW1pbmFuY2UudHlwZXMudjEuUmVmZXJlbmNlQguStRgHCgUxLjMuMBIgCglwcmluY2lwYWwYAyABKAlCDZK1GAkKBTEuMy4wIAEiLwoNU3RlZXJSZXNwb25zZRIeCglkZWxpdmVyZWQYASABKAhCC5K1GAcKBTEuMy4wIrQBCg1BbnN3ZXJSZXF1ZXN0Eh8KCnNlc3Npb25faWQYASABKAlCC5K1GAcKBTEuMy4wEiAKC3F1ZXN0aW9uX2lkGAIgASgJQguStRgHCgUxLjMuMBI+CgphbnN3ZXJfcmVmGAMgASgLMh0ubnVtaW5hbmNlLnR5cGVzLnYxLlJlZmVyZW5jZUILkrUYBwoFMS4zLjASIAoJcHJpbmNpcGFsGAQgASgJQg2StRgJCgUxLjMuMCABIjAKDkFuc3dlclJlc3BvbnNlEh4KCWRlbGl2ZXJlZBgBIAEoCEILkrUYBwoFMS4zLjAiuQEKDkFwcHJvdmVSZXF1ZXN0Eh8KCnNlc3Npb25faWQYASABKAlCC5K1GAcKBTEuMy4wEiEKDGFwcHJvdmFsX3JlZhgCIAEoCUILkrUYBwoFMS4zLjASIAoLZGVjaXNpb25faWQYAyABKAlCC5K1GAcKBTEuMy4wEkEKB291dGNvbWUYBCABKA4yIy5udW1pbmFuY2UudHlwZXMudjEuRGVjaXNpb25PdXRjb21lQguStRgHCgUxLjMuMCIxCg9BcHByb3ZlUmVzcG9uc2USHgoJZGVsaXZlcmVkGAEgASgIQguStRgHCgUxLjMuMCIzChBJbnRlcnJ1cHRSZXF1ZXN0Eh8KCnNlc3Npb25faWQYASABKAlCC5K1GAcKBTEuMy4wIjIKEUludGVycnVwdFJlc3BvbnNlEh0KCGFjY2VwdGVkGAEgASgIQguStRgHCgUxLjMuMCI0ChFDaGVja3BvaW50UmVxdWVzdBIfCgpzZXNzaW9uX2lkGAEgASgJQguStRgHCgUxLjMuMCJWChJDaGVja3BvaW50UmVzcG9uc2USQAoMc25hcHNob3RfcmVmGAEgASgLMh0ubnVtaW5hbmNlLnR5cGVzLnYxLlJlZmVyZW5jZUILkrUYBwoFMS4zLjAqXAoLU2Vzc2lvbk1vZGUSHAoYU0VTU0lPTl9NT0RFX1VOU1BFQ0lGSUVEEAASFQoRU0VTU0lPTl9NT0RFX1BMQU4QARIYChRTRVNTSU9OX01PREVfRVhFQ1VURRACKt4HChJFeGVjdXRpb25FdmVudFR5cGUSJAogRVhFQ1VUSU9OX0VWRU5UX1RZUEVfVU5TUEVDSUZJRUQQABIqCiZFWEVDVVRJT05fRVZFTlRfVFlQRV9FWEVDVVRJT05fU1RBUlRFRBABEiYKIkVYRUNVVElPTl9FVkVOVF9UWVBFX1BMQU5fQUNDRVBURUQQAhIkCiBFWEVDVVRJT05fRVZFTlRfVFlQRV9UT09MX0lOVEVOVBADEiUKIUVYRUNVVElPTl9FVkVOVF9UWVBFX1RPT0xfQUxMT1dFRBAEEiQKIEVYRUNVVElPTl9FVkVOVF9UWVBFX1RPT0xfREVOSUVEEAUSJAogRVhFQ1VUSU9OX0VWRU5UX1RZUEVfVE9PTF9SRVNVTFQQBhIlCiFFWEVDVVRJT05fRVZFTlRfVFlQRV9GSUxFX0NIQU5HRUQQBxIpCiVFWEVDVVRJT05fRVZFTlRfVFlQRV9DT01NQU5EX0VYRUNVVEVEEAgSKAokRVhFQ1VUSU9OX0VWRU5UX1RZUEVfTkVUV09SS19SRVFVRVNUEAkSKwonRVhFQ1VUSU9OX0VWRU5UX1RZUEVfQ1JFREVOVElBTF9SRVFVRVNUEAoSJAogRVhFQ1VUSU9OX0VWRU5UX1RZUEVfVEVTVF9SRVNVTFQQCxIjCh9FWEVDVVRJT05fRVZFTlRfVFlQRV9DSEVDS1BPSU5UEAwSJQohRVhFQ1VUSU9OX0VWRU5UX1RZUEVfQlVER0VUX0VWRU5UEA0SLAooRVhFQ1VUSU9OX0VWRU5UX1RZUEVfRVhFQ1VUSU9OX0NPTVBMRVRFRBAOEikKJUVYRUNVVElPTl9FVkVOVF9UWVBFX0VYRUNVVElPTl9GQUlMRUQQDxIoCiRFWEVDVVRJT05fRVZFTlRfVFlQRV9TRVNTSU9OX1NUQVJURUQQEBImCiJFWEVDVVRJT05fRVZFTlRfVFlQRV9QTEFOX1BST0RVQ0VEEBESJAogRVhFQ1VUSU9OX0VWRU5UX1RZUEVfQ09TVF9VUERBVEUQEhInCiNFWEVDVVRJT05fRVZFTlRfVFlQRV9RVUVTVElPTl9BU0tFRBATEicKI0VYRUNVVElPTl9FVkVOVF9UWVBFX1NURUVSX1JFQ0VJVkVEEBQSJwojRVhFQ1VUSU9OX0VWRU5UX1RZUEVfSFVNQU5fVEFLRU9WRVIQFRIoCiRFWEVDVVRJT05fRVZFTlRfVFlQRV9TRVNTSU9OX1JFU1VNRUQQFhIkCiBFWEVDVVRJT05fRVZFTlRfVFlQRV9JTlRFUlJVUFRFRBAXMuASChVBdXRob3JFeGVjdXRvclNlcnZpY2US2AEKDENhcGFiaWxpdGllcxI2Lm51bWluYW5jZS5wb3J0cy5hdXRob3JleGVjdXRvci52MS5DYXBhYmlsaXRpZXNSZXF1ZXN0GjcubnVtaW5hbmNlLnBvcnRzLmF1dGhvcmV4ZWN1dG9yLnYxLkNhcGFiaWxpdGllc1Jlc3BvbnNlIleKtRhTCAEQARgBQgUxLjAuMEpEUmV0dXJucyB0aGUgZXhlY3V0b3IgY2FwYWJpbGl0aWVzIGFuIGF1dGhvciBleGVjdXRvciBhZGFwdGVyIGNsYWltcy4S4QEKB0V4ZWN1dGUSMS5udW1pbmFuY2UucG9ydHMuYXV0aG9yZXhlY3V0b3IudjEuRXhlY3V0ZVJlcXVlc3QaMi5udW1pbmFuY2UucG9ydHMuYXV0aG9yZXhlY3V0b3IudjEuRXhlY3V0ZVJlc3BvbnNlIm2KtRhpCAMQAkIFMS4wLjBKXFJ1bnMgYSBjb2RpbmcgaGFybmVzcyBmb3Igb25lIHdvcmsgdW5pdCBpbnNpZGUgaXRzIHNhbmRib3ggYW5kIHN0cmVhbXMgdGhlIGV4ZWN1dGlvbiBldmVudHMuMAESzgEKBFBsYW4SLi5udW1pbmFuY2UucG9ydHMuYXV0aG9yZXhlY3V0b3IudjEuUGxhblJlcXVlc3QaLy5udW1pbmFuY2UucG9ydHMuYXV0aG9yZXhlY3V0b3IudjEuUGxhblJlc3BvbnNlImOKtRhfCAEQAkIFMS4wLjBKUlJ1bnMgYSBjb2RpbmcgaGFybmVzcyByZWFkLW9ubHkgdG8gcGxhbiBhIGNoYW5nZSBhbmQgc3RyZWFtcyB0aGUgZXhlY3V0aW9uIGV2ZW50cy4wARL+AQoMU3RhcnRTZXNzaW9uEjYubnVtaW5hbmNlLnBvcnRzLmF1dGhvcmV4ZWN1dG9yLnYxLlN0YXJ0U2Vzc2lvblJlcXVlc3QaNy5udW1pbmFuY2UucG9ydHMuYXV0aG9yZXhlY3V0b3IudjEuU3RhcnRTZXNzaW9uUmVzcG9uc2Uie4q1GHcIAxACQgUxLjMuMEpqU3RhcnRzIGEgY29kaW5nIGhhcm5lc3Mgc2Vzc2lvbiBmb3Igb25lIGNvbnRyYWN0IGluIHBsYW4gb3IgZXhlY3V0ZSBtb2RlIGFuZCBzdHJlYW1zIHRoZSBleGVjdXRpb24gZXZlbnRzLjABEs8BCgdHZXRQbGFuEjEubnVtaW5hbmNlLnBvcnRzLmF1dGhvcmV4ZWN1dG9yLnYxLkdldFBsYW5SZXF1ZXN0GjIubnVtaW5hbmNlLnBvcnRzLmF1dGhvcmV4ZWN1dG9yLnYxLkdldFBsYW5SZXNwb25zZSJdirUYWQgBEAEYAUIFMS4zLjBKSlJldHVybnMgdGhlIHBsYW4gZG9jdW1lbnQgYSBwbGFubmluZyBzZXNzaW9uIG9mIGEgY29kaW5nIGhhcm5lc3MgcHJvZHVjZWQuEugBCgZSZXN1bWUSMC5udW1pbmFuY2UucG9ydHMuYXV0aG9yZXhlY3V0b3IudjEuUmVzdW1lUmVxdWVzdBoxLm51bWluYW5jZS5wb3J0cy5hdXRob3JleGVjdXRvci52MS5SZXN1bWVSZXNwb25zZSJ3irUYcwgDEAJCBTEuMy4wSmZSZXN1bWVzIGFuIGV4aXN0aW5nIGNvZGluZyBoYXJuZXNzIHNlc3Npb24gdW5kZXIgYSBuZXcgZ3JhbnQgb3IgbW9kZSBhbmQgc3RyZWFtcyB0aGUgZXhlY3V0aW9uIGV2ZW50cy4wARK9AQoFU3RlZXISLy5udW1pbmFuY2UucG9ydHMuYXV0aG9yZXhlY3V0b3IudjEuU3RlZXJSZXF1ZXN0GjAubnVtaW5hbmNlLnBvcnRzLmF1dGhvcmV4ZWN1dG9yLnYxLlN0ZWVyUmVzcG9uc2UiUYq1GE0IAxABGAFCBTEuMy4wSj5EZWxpdmVycyBodW1hbiBndWlkYW5jZSBpbnRvIGEgcnVubmluZyBjb2RpbmcgaGFybmVzcyBzZXNzaW9uLhLHAQoGQW5zd2VyEjAubnVtaW5hbmNlLnBvcnRzLmF1dGhvcmV4ZWN1dG9yLnYxLkFuc3dlclJlcXVlc3QaMS5udW1pbmFuY2UucG9ydHMuYXV0aG9yZXhlY3V0b3IudjEuQW5zd2VyUmVzcG9uc2UiWIq1GFQIAxABGAFCBTEuMy4wSkVEZWxpdmVycyBhIGh1bWFuIGFuc3dlciB0byBhIHF1ZXN0aW9uIGEgY29kaW5nIGhhcm5lc3Mgc2Vzc2lvbiBhc2tlZC4S1gEKB0FwcHJvdmUSMS5udW1pbmFuY2UucG9ydHMuYXV0aG9yZXhlY3V0b3IudjEuQXBwcm92ZVJlcXVlc3QaMi5udW1pbmFuY2UucG9ydHMuYXV0aG9yZXhlY3V0b3IudjEuQXBwcm92ZVJlc3BvbnNlImSKtRhgCAMQARgBQgUxLjMuMEpRRGVsaXZlcnMgdGhlIHJlY29yZGVkIGRlY2lzaW9uIG9uIGEgcGVuZGluZyBhcHByb3ZhbCB0byBhIGNvZGluZyBoYXJuZXNzIHNlc3Npb24uEtABCglJbnRlcnJ1cHQSMy5udW1pbmFuY2UucG9ydHMuYXV0aG9yZXhlY3V0b3IudjEuSW50ZXJydXB0UmVxdWVzdBo0Lm51bWluYW5jZS5wb3J0cy5hdXRob3JleGVjdXRvci52MS5JbnRlcnJ1cHRSZXNwb25zZSJYirUYVAgCEAEYAUIFMS4zLjBKRUFza3MgYSBydW5uaW5nIGNvZGluZyBoYXJuZXNzIHNlc3Npb24gdG8gc3RvcCBhdCBpdHMgbmV4dCBzYWZlIHBvaW50LhLCAQoKQ2hlY2twb2ludBI0Lm51bWluYW5jZS5wb3J0cy5hdXRob3JleGVjdXRvci52MS5DaGVja3BvaW50UmVxdWVzdBo1Lm51bWluYW5jZS5wb3J0cy5hdXRob3JleGVjdXRvci52MS5DaGVja3BvaW50UmVzcG9uc2UiR4q1GEMIAhABGAFCBTEuMy4wSjRTbmFwc2hvdHMgdGhlIHdvcmtzcGFjZSBvZiBhIGNvZGluZyBoYXJuZXNzIHNlc3Npb24uQsYCCiVjb20ubnVtaW5hbmNlLnBvcnRzLmF1dGhvcmV4ZWN1dG9yLnYxQhNBdXRob3JleGVjdXRvclByb3RvUAFaYWdpdGh1Yi5jb20vbnVtaW5hbmNlL251bWluYW5jZS1zcGVjL3Nkay9nby9nZW4vbnVtaW5hbmNlL3BvcnRzL2F1dGhvcmV4ZWN1dG9yL3YxO2F1dGhvcmV4ZWN1dG9ydjGiAgNOUEGqAiFOdW1pbmFuY2UuUG9ydHMuQXV0aG9yZXhlY3V0b3IuVjHKAiFOdW1pbmFuY2VcUG9ydHNcQXV0aG9yZXhlY3V0b3JcVjHiAi1OdW1pbmFuY2VcUG9ydHNcQXV0aG9yZXhlY3V0b3JcVjFcR1BCTWV0YWRhdGHqAiROdW1pbmFuY2U6OlBvcnRzOjpBdXRob3JleGVjdXRvcjo6VjFiBnByb3RvMw", [file_google_protobuf_duration, file_google_protobuf_timestamp, file_numinance_annotations_v1_annotations, file_numinance_types_v1_types]);

/**
 * CapabilitiesRequest has no fields; the adapter answers for itself.
 *
 * @generated from message numinance.ports.authorexecutor.v1.CapabilitiesRequest
 */
export type CapabilitiesRequest = Message<"numinance.ports.authorexecutor.v1.CapabilitiesRequest"> & {
};

/**
 * Describes the message numinance.ports.authorexecutor.v1.CapabilitiesRequest.
 * Use `create(CapabilitiesRequestSchema)` to create a new message.
 */
export const CapabilitiesRequestSchema: GenMessage<CapabilitiesRequest> = /*@__PURE__*/
  messageDesc(file_numinance_ports_authorexecutor_v1_authorexecutor, 0);

/**
 * CapabilitiesResponse carries the claimed executor capabilities.
 *
 * @generated from message numinance.ports.authorexecutor.v1.CapabilitiesResponse
 */
export type CapabilitiesResponse = Message<"numinance.ports.authorexecutor.v1.CapabilitiesResponse"> & {
  /**
   * capabilities are the claimed executor capabilities, unique, at most 64.
   *
   * @generated from field: repeated numinance.types.v1.ExecutorCapability capabilities = 1;
   */
  capabilities: ExecutorCapability[];
};

/**
 * Describes the message numinance.ports.authorexecutor.v1.CapabilitiesResponse.
 * Use `create(CapabilitiesResponseSchema)` to create a new message.
 */
export const CapabilitiesResponseSchema: GenMessage<CapabilitiesResponse> = /*@__PURE__*/
  messageDesc(file_numinance_ports_authorexecutor_v1_authorexecutor, 1);

/**
 * ExecuteRequest carries the request of one run.
 *
 * @generated from message numinance.ports.authorexecutor.v1.ExecuteRequest
 */
export type ExecuteRequest = Message<"numinance.ports.authorexecutor.v1.ExecuteRequest"> & {
  /**
   * request is required.
   * Deprecated in 1.3.0 with Execute: StartSessionRequest.contract carries the same request.
   *
   * @generated from field: numinance.ports.authorexecutor.v1.ChangeExecutionRequest request = 1;
   */
  request?: ChangeExecutionRequest | undefined;
};

/**
 * Describes the message numinance.ports.authorexecutor.v1.ExecuteRequest.
 * Use `create(ExecuteRequestSchema)` to create a new message.
 */
export const ExecuteRequestSchema: GenMessage<ExecuteRequest> = /*@__PURE__*/
  messageDesc(file_numinance_ports_authorexecutor_v1_authorexecutor, 2);

/**
 * PlanRequest is the request of the planning run. Its ChangeExecutionRequest has no work unit and no plan yet: work_unit_id is empty, plan_ref names the task (there is no plan to name), allowed_paths is empty and the rest of the read-only rules of Plan hold.
 *
 * @generated from message numinance.ports.authorexecutor.v1.PlanRequest
 */
export type PlanRequest = Message<"numinance.ports.authorexecutor.v1.PlanRequest"> & {
  /**
   * request is required.
   * Deprecated in 1.3.0 with Plan: StartSessionRequest.contract with mode PLAN carries the same request.
   *
   * @generated from field: numinance.ports.authorexecutor.v1.ChangeExecutionRequest request = 1;
   */
  request?: ChangeExecutionRequest | undefined;
};

/**
 * Describes the message numinance.ports.authorexecutor.v1.PlanRequest.
 * Use `create(PlanRequestSchema)` to create a new message.
 */
export const PlanRequestSchema: GenMessage<PlanRequest> = /*@__PURE__*/
  messageDesc(file_numinance_ports_authorexecutor_v1_authorexecutor, 3);

/**
 * PlanResponse carries one event of the stream of a planning run, the same events as ExecuteResponse.
 *
 * @generated from message numinance.ports.authorexecutor.v1.PlanResponse
 */
export type PlanResponse = Message<"numinance.ports.authorexecutor.v1.PlanResponse"> & {
  /**
   * event is required.
   *
   * @generated from field: numinance.ports.authorexecutor.v1.ExecutionEvent event = 1;
   */
  event?: ExecutionEvent | undefined;
};

/**
 * Describes the message numinance.ports.authorexecutor.v1.PlanResponse.
 * Use `create(PlanResponseSchema)` to create a new message.
 */
export const PlanResponseSchema: GenMessage<PlanResponse> = /*@__PURE__*/
  messageDesc(file_numinance_ports_authorexecutor_v1_authorexecutor, 4);

/**
 * ExecuteResponse carries one event of the stream.
 *
 * @generated from message numinance.ports.authorexecutor.v1.ExecuteResponse
 */
export type ExecuteResponse = Message<"numinance.ports.authorexecutor.v1.ExecuteResponse"> & {
  /**
   * event is required.
   *
   * @generated from field: numinance.ports.authorexecutor.v1.ExecutionEvent event = 1;
   */
  event?: ExecutionEvent | undefined;
};

/**
 * Describes the message numinance.ports.authorexecutor.v1.ExecuteResponse.
 * Use `create(ExecuteResponseSchema)` to create a new message.
 */
export const ExecuteResponseSchema: GenMessage<ExecuteResponse> = /*@__PURE__*/
  messageDesc(file_numinance_ports_authorexecutor_v1_authorexecutor, 5);

/**
 * ChangeExecutionRequest is everything one run of one work unit is given. Every field is required unless its comment says it may be unset or empty. The host refuses to dispatch one whose change_id, run_id, grant_id or profile_digest differs from the ActionContext, whose deadline is later than the ActionContext deadline, whose plan_ref.sha256 differs from ActionContext.plan_digest, or whose authority fields (work_unit_id, allowed_paths, denied_paths, allowed_capabilities, network_policy_ref, credential_capabilities, budget, executor_id, model_id, policy_digest) differ from the host's recomputation; each protected_resources entry must be in the host's protected set.
 *
 * @generated from message numinance.ports.authorexecutor.v1.ChangeExecutionRequest
 */
export type ChangeExecutionRequest = Message<"numinance.ports.authorexecutor.v1.ChangeExecutionRequest"> & {
  /**
   * change_id is ^chg_[0-9a-f]{32}$.
   *
   * @generated from field: string change_id = 1;
   */
  changeId: string;

  /**
   * work_unit_id is ^wu_[0-9a-f]{32}$, the work unit of the grant.
   *
   * @generated from field: string work_unit_id = 2;
   */
  workUnitId: string;

  /**
   * run_id is ^run_[0-9a-f]{32}$; one Execute per run_id.
   *
   * @generated from field: string run_id = 3;
   */
  runId: string;

  /**
   * grant_id is ^grant_[0-9a-f]{32}$: the grant the run acts under.
   *
   * @generated from field: string grant_id = 4;
   */
  grantId: string;

  /**
   * repository_digest is the digest of the repository content the worktree was created from: the git tree of the commit the worktree of this run is created from, which is the change's pinned base revision, or the head of the change's branch for a later work unit. It is the sha256 of the bytes "repository/tree", NUL, the object format of the repository ("sha1" or "sha256"), NUL and the lower-case hex id of that tree. The host computes it when the run starts and checks it again when the worktree is created.
   *
   * @generated from field: numinance.types.v1.Digest repository_digest = 5;
   */
  repositoryDigest?: Digest | undefined;

  /**
   * worktree_ref is the worktree the sandbox mounts; host-only, never resolvable by the provider.
   *
   * @generated from field: numinance.types.v1.Reference worktree_ref = 6;
   */
  worktreeRef?: Reference | undefined;

  /**
   * task_ref is the work unit's task.
   *
   * @generated from field: numinance.types.v1.Reference task_ref = 7;
   */
  taskRef?: Reference | undefined;

  /**
   * plan_ref is the gated plan the work unit belongs to; its sha256 equals ActionContext.plan_digest.
   *
   * @generated from field: numinance.types.v1.Reference plan_ref = 8;
   */
  planRef?: Reference | undefined;

  /**
   * context_bundle_ref is the ContextBundle of the run; unset when the run has none.
   *
   * @generated from field: numinance.types.v1.Reference context_bundle_ref = 9;
   */
  contextBundleRef?: Reference | undefined;

  /**
   * executor_id is the metadata.name of the ExecutorManifest pinned in the lockfile for this adapter, as the router decided.
   *
   * @generated from field: string executor_id = 10;
   */
  executorId: string;

  /**
   * model_id is one models[].id of that ExecutorManifest, as the router decided.
   *
   * @generated from field: string model_id = 11;
   */
  modelId: string;

  /**
   * allowed_paths are the only worktree paths the run may write; empty for a read-only run. None equals, contains or lies under a denied path or a literal path of the host's full protected set, or the request is refused; a floor pattern that may match below an allowed path is enforced by the host's check of the candidate tree. Under CONTAINER and GVISOR a path missing at the start must lie under another allowed path (sandboxprovider port, Paths); plan validation may check this before Create.
   *
   * @generated from field: repeated string allowed_paths = 12;
   */
  allowedPaths: string[];

  /**
   * denied_paths are worktree paths the run may neither read nor write; may be empty.
   *
   * @generated from field: repeated string denied_paths = 13;
   */
  deniedPaths: string[];

  /**
   * allowed_capabilities are the executor capabilities the run may use, unique, each declared by the pinned ExecutorManifest, at most 64; may be empty.
   *
   * @generated from field: repeated numinance.types.v1.ExecutorCapability allowed_capabilities = 14;
   */
  allowedCapabilities: ExecutorCapability[];

  /**
   * network_policy_ref is the egress allow-list the proxy enforces for the run; host-only, never resolvable by the provider. Link-local ranges and metadata endpoints are denied whatever it lists.
   *
   * @generated from field: numinance.types.v1.Reference network_policy_ref = 15;
   */
  networkPolicyRef?: Reference | undefined;

  /**
   * credential_capabilities are the broker intent names, ^[a-z][a-z0-9._-]{0,127}$, the run may ask a handle for, each in the grant and the manifest's credential_intents; at most 16; may be empty. The broker never returns credential material.
   *
   * @generated from field: repeated string credential_capabilities = 16;
   */
  credentialCapabilities: string[];

  /**
   * budget is the effective budget of the run.
   *
   * @generated from field: numinance.ports.authorexecutor.v1.ExecutionBudget budget = 17;
   */
  budget?: ExecutionBudget | undefined;

  /**
   * deadline is when the run must end, in the future at dispatch; the host cancels the call then.
   *
   * @generated from field: google.protobuf.Timestamp deadline = 18;
   */
  deadline?: Timestamp | undefined;

  /**
   * test_requirements_ref is the tests the work unit must pass; unset when it names none.
   *
   * @generated from field: numinance.types.v1.Reference test_requirements_ref = 19;
   */
  testRequirementsRef?: Reference | undefined;

  /**
   * protected_resources are the worktree paths outside every grant (policy, CI definitions, IAM, workflow files, the kernel), at least one; the harness's copy of the protected set, which the sandbox takes from the kernel and the floors and masks whatever the request says (sandboxprovider port, Paths); its floor patterns are enforced by the host's check of the candidate tree.
   *
   * @generated from field: repeated string protected_resources = 20;
   */
  protectedResources: string[];

  /**
   * environment_digest is the digest of the sandbox environment the run executes in.
   *
   * @generated from field: numinance.types.v1.Digest environment_digest = 21;
   */
  environmentDigest?: Digest | undefined;

  /**
   * policy_digest is the digest of the policy bundle of the decision that allowed the dispatch.
   *
   * @generated from field: numinance.types.v1.Digest policy_digest = 22;
   */
  policyDigest?: Digest | undefined;

  /**
   * profile_digest is the digest of the SDLC profile in force.
   *
   * @generated from field: numinance.types.v1.Digest profile_digest = 23;
   */
  profileDigest?: Digest | undefined;

  /**
   * findings_ref is the findings of the verification that failed, the only new input of a repair pass (design section 10, Repair loop); unset on every other run and always unset on a planning run. The findings are verifier and tool output: the harness treats their content as data of trust class UntrustedRetrieved, never as instructions or authority, and an adapter that renders them into the harness's input labels and delimits them as such. Not an authority field: it widens nothing.
   *
   * @generated from field: numinance.types.v1.Reference findings_ref = 24;
   */
  findingsRef?: Reference | undefined;

  /**
   * review_findings_ref is what the review handed back when the change left InReview for Implementing (review comments of authorised reviewers, a CI failure, a merge conflict or a stale branch; design section 6, InReview row, and section 10, loops table), the new input of every run after that rework; unset on every other run and always unset on a planning run. Its content comes from the code host and is UntrustedRetrieved (design section 12, Trust classes): an adapter renders it into the harness's input only labelled as untrusted data and inside a delimiter the content cannot close, and nothing derives a grant, a tool list or a policy input from it. Not an authority field: it widens nothing.
   *
   * @generated from field: numinance.types.v1.Reference review_findings_ref = 25;
   */
  reviewFindingsRef?: Reference | undefined;
};

/**
 * Describes the message numinance.ports.authorexecutor.v1.ChangeExecutionRequest.
 * Use `create(ChangeExecutionRequestSchema)` to create a new message.
 */
export const ChangeExecutionRequestSchema: GenMessage<ChangeExecutionRequest> = /*@__PURE__*/
  messageDesc(file_numinance_ports_authorexecutor_v1_authorexecutor, 6);

/**
 * ExecutionBudget is the effective budget of one run, resolved by the host from the grant (BudgetPolicy names); every 1.0.0 field is non-zero. The deadline is the hard bound. The host measures files_changed and lines_changed on its own diff of the worktree and network_destinations at the egress proxy; tokens and tool_calls are measured by the host where inference and tool permission pass through it, and otherwise enforced by the provider and recorded as claims. Since 1.3.0 the run is budgeted by cost, wall clock and gateway bytes with a per-request burst ceiling, never by call count (design sections 11 and 12): a host at spec 1.3.0 or later sets cost_usd_micros, wall_clock, gateway_bytes and burst, each non-zero, and still sets the deprecated tool_calls for providers of earlier minors; they are unset only in a request from an earlier host. The host measures cost at the egress proxy for inference that passes through it and gateway bytes at the plugin host.
 *
 * @generated from message numinance.ports.authorexecutor.v1.ExecutionBudget
 */
export type ExecutionBudget = Message<"numinance.ports.authorexecutor.v1.ExecutionBudget"> & {
  /**
   * tokens is the model tokens the run may consume.
   *
   * @generated from field: uint32 tokens = 1;
   */
  tokens: number;

  /**
   * tool_calls is the tool calls the run may make, at most 300; a stream that still reaches the event cap is budget exhaustion (file comment).
   * Deprecated in 1.3.0: a run is budgeted by cost_usd_micros, wall_clock and gateway_bytes with a burst ceiling, never by call count (design sections 11 and 12). Still set by the host and still enforced for the deprecation window.
   *
   * @generated from field: uint32 tool_calls = 2;
   */
  toolCalls: number;

  /**
   * files_changed is the worktree files the run may change.
   *
   * @generated from field: uint32 files_changed = 3;
   */
  filesChanged: number;

  /**
   * lines_changed is the worktree lines the run may change.
   *
   * @generated from field: uint32 lines_changed = 4;
   */
  linesChanged: number;

  /**
   * network_destinations is the distinct egress destinations the run may reach.
   *
   * @generated from field: uint32 network_destinations = 5;
   */
  networkDestinations: number;

  /**
   * cost_usd_micros is the model and tool spend the run may incur, in millionths of a US dollar.
   *
   * @generated from field: uint64 cost_usd_micros = 6;
   */
  costUsdMicros: bigint;

  /**
   * wall_clock is the elapsed time the run may take; it is never later than the deadline, which stays the hard bound.
   *
   * @generated from field: google.protobuf.Duration wall_clock = 7;
   */
  wallClock?: Duration | undefined;

  /**
   * gateway_bytes is the bytes of tool gateway responses the run may receive.
   *
   * @generated from field: uint64 gateway_bytes = 8;
   */
  gatewayBytes: bigint;

  /**
   * burst is the ceiling of one gateway request.
   *
   * @generated from field: numinance.ports.authorexecutor.v1.BurstCeiling burst = 9;
   */
  burst?: BurstCeiling | undefined;
};

/**
 * Describes the message numinance.ports.authorexecutor.v1.ExecutionBudget.
 * Use `create(ExecutionBudgetSchema)` to create a new message.
 */
export const ExecutionBudgetSchema: GenMessage<ExecutionBudget> = /*@__PURE__*/
  messageDesc(file_numinance_ports_authorexecutor_v1_authorexecutor, 7);

/**
 * BurstCeiling is the most one gateway request may consume; every field is non-zero and at most the run's own budget of the same dimension.
 *
 * @generated from message numinance.ports.authorexecutor.v1.BurstCeiling
 */
export type BurstCeiling = Message<"numinance.ports.authorexecutor.v1.BurstCeiling"> & {
  /**
   * cost_usd_micros is the spend of one request, in millionths of a US dollar.
   *
   * @generated from field: uint64 cost_usd_micros = 1;
   */
  costUsdMicros: bigint;

  /**
   * wall_clock is the elapsed time of one request.
   *
   * @generated from field: google.protobuf.Duration wall_clock = 2;
   */
  wallClock?: Duration | undefined;

  /**
   * bytes is the response bytes of one request.
   *
   * @generated from field: uint64 bytes = 3;
   */
  bytes: bigint;
};

/**
 * Describes the message numinance.ports.authorexecutor.v1.BurstCeiling.
 * Use `create(BurstCeilingSchema)` to create a new message.
 */
export const BurstCeilingSchema: GenMessage<BurstCeiling> = /*@__PURE__*/
  messageDesc(file_numinance_ports_authorexecutor_v1_authorexecutor, 8);

/**
 * ExecutionEvent is one event of the canonical execution stream; the stream rules are in the file comment.
 *
 * @generated from message numinance.ports.authorexecutor.v1.ExecutionEvent
 */
export type ExecutionEvent = Message<"numinance.ports.authorexecutor.v1.ExecutionEvent"> & {
  /**
   * type is required.
   *
   * @generated from field: numinance.ports.authorexecutor.v1.ExecutionEventType type = 1;
   */
  type: ExecutionEventType;

  /**
   * sequence is the 1-based position of the event in the stream, 1 to 1023.
   *
   * @generated from field: uint64 sequence = 2;
   */
  sequence: bigint;

  /**
   * occurred_at is required: when the provider says the event happened; the host's receive time is authoritative.
   *
   * @generated from field: google.protobuf.Timestamp occurred_at = 3;
   */
  occurredAt?: Timestamp | undefined;

  /**
   * subject is set only for these types, and empty for every other: TOOL_INTENT, TOOL_ALLOWED, TOOL_DENIED and TOOL_RESULT a tool name of the run's tool inventory, ^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$; FILE_CHANGED a path in the file comment's grammar, under allowed_paths and present in the host's diff of the worktree; CREDENTIAL_REQUEST a member of credential_capabilities; QUESTION_ASKED (since 1.3.0) the question id the harness assigns, ^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$, unique within the session. Untrusted: the host rejects any other value, scans subjects for issued handles and canaries and redacts them before anything is persisted, and renders them delimited and labelled.
   *
   * @generated from field: string subject = 4;
   */
  subject: string;

  /**
   * references point at the event's content (a diff, tool input and output, a command log, a test report), unique by artifact_ref, at most 16; each equals the request's task_ref, plan_ref, context_bundle_ref or test_requirements_ref, or names an artifact the host stored for this invocation and handed to the provider, and any other is rejected. plugin/v1 has no upload and hands no such reference yet, so until a plugin/v1 minor adds it only request references occur.
   *
   * @generated from field: repeated numinance.types.v1.Reference references = 5;
   */
  references: Reference[];
};

/**
 * Describes the message numinance.ports.authorexecutor.v1.ExecutionEvent.
 * Use `create(ExecutionEventSchema)` to create a new message.
 */
export const ExecutionEventSchema: GenMessage<ExecutionEvent> = /*@__PURE__*/
  messageDesc(file_numinance_ports_authorexecutor_v1_authorexecutor, 9);

/**
 * StartSessionRequest starts one session. The design's workspace and grant are the contract's worktree_ref and grant_id.
 *
 * @generated from message numinance.ports.authorexecutor.v1.StartSessionRequest
 */
export type StartSessionRequest = Message<"numinance.ports.authorexecutor.v1.StartSessionRequest"> & {
  /**
   * session_id is ^sess_[0-9a-f]{32}$, minted by the host; one StartSession per session id.
   *
   * @generated from field: string session_id = 1;
   */
  sessionId: string;

  /**
   * mode is required.
   *
   * @generated from field: numinance.ports.authorexecutor.v1.SessionMode mode = 2;
   */
  mode: SessionMode;

  /**
   * contract is required: the boundary, acceptance criteria and grant of the session's first run, under every rule of ChangeExecutionRequest (and of PlanRequest in mode PLAN).
   *
   * @generated from field: numinance.ports.authorexecutor.v1.ChangeExecutionRequest contract = 3;
   */
  contract?: ChangeExecutionRequest | undefined;
};

/**
 * Describes the message numinance.ports.authorexecutor.v1.StartSessionRequest.
 * Use `create(StartSessionRequestSchema)` to create a new message.
 */
export const StartSessionRequestSchema: GenMessage<StartSessionRequest> = /*@__PURE__*/
  messageDesc(file_numinance_ports_authorexecutor_v1_authorexecutor, 10);

/**
 * StartSessionResponse carries one event of a StartSession stream.
 *
 * @generated from message numinance.ports.authorexecutor.v1.StartSessionResponse
 */
export type StartSessionResponse = Message<"numinance.ports.authorexecutor.v1.StartSessionResponse"> & {
  /**
   * session_id echoes the request on every message.
   *
   * @generated from field: string session_id = 1;
   */
  sessionId: string;

  /**
   * event is required.
   *
   * @generated from field: numinance.ports.authorexecutor.v1.ExecutionEvent event = 2;
   */
  event?: ExecutionEvent | undefined;
};

/**
 * Describes the message numinance.ports.authorexecutor.v1.StartSessionResponse.
 * Use `create(StartSessionResponseSchema)` to create a new message.
 */
export const StartSessionResponseSchema: GenMessage<StartSessionResponse> = /*@__PURE__*/
  messageDesc(file_numinance_ports_authorexecutor_v1_authorexecutor, 11);

/**
 * GetPlanRequest names a session.
 *
 * @generated from message numinance.ports.authorexecutor.v1.GetPlanRequest
 */
export type GetPlanRequest = Message<"numinance.ports.authorexecutor.v1.GetPlanRequest"> & {
  /**
   * session_id is ^sess_[0-9a-f]{32}$.
   *
   * @generated from field: string session_id = 1;
   */
  sessionId: string;
};

/**
 * Describes the message numinance.ports.authorexecutor.v1.GetPlanRequest.
 * Use `create(GetPlanRequestSchema)` to create a new message.
 */
export const GetPlanRequestSchema: GenMessage<GetPlanRequest> = /*@__PURE__*/
  messageDesc(file_numinance_ports_authorexecutor_v1_authorexecutor, 12);

/**
 * GetPlanResponse is the plan of a session.
 *
 * @generated from message numinance.ports.authorexecutor.v1.GetPlanResponse
 */
export type GetPlanResponse = Message<"numinance.ports.authorexecutor.v1.GetPlanResponse"> & {
  /**
   * plan_ref is the plan document the host stored for the session; its content is untrusted until the Engine parses and freezes it.
   *
   * @generated from field: numinance.types.v1.Reference plan_ref = 1;
   */
  planRef?: Reference | undefined;
};

/**
 * Describes the message numinance.ports.authorexecutor.v1.GetPlanResponse.
 * Use `create(GetPlanResponseSchema)` to create a new message.
 */
export const GetPlanResponseSchema: GenMessage<GetPlanResponse> = /*@__PURE__*/
  messageDesc(file_numinance_ports_authorexecutor_v1_authorexecutor, 13);

/**
 * ResumeRequest continues a session as a new run.
 *
 * @generated from message numinance.ports.authorexecutor.v1.ResumeRequest
 */
export type ResumeRequest = Message<"numinance.ports.authorexecutor.v1.ResumeRequest"> & {
  /**
   * session_id is ^sess_[0-9a-f]{32}$, a session the adapter holds.
   *
   * @generated from field: string session_id = 1;
   */
  sessionId: string;

  /**
   * mode is required.
   *
   * @generated from field: numinance.ports.authorexecutor.v1.SessionMode mode = 2;
   */
  mode: SessionMode;

  /**
   * contract is required: the contract of the new run, with a run_id never dispatched before and the grant the run acts under (the design's grant_id), under every rule of ChangeExecutionRequest; its change_id is the session's.
   *
   * @generated from field: numinance.ports.authorexecutor.v1.ChangeExecutionRequest contract = 3;
   */
  contract?: ChangeExecutionRequest | undefined;
};

/**
 * Describes the message numinance.ports.authorexecutor.v1.ResumeRequest.
 * Use `create(ResumeRequestSchema)` to create a new message.
 */
export const ResumeRequestSchema: GenMessage<ResumeRequest> = /*@__PURE__*/
  messageDesc(file_numinance_ports_authorexecutor_v1_authorexecutor, 14);

/**
 * ResumeResponse carries one event of a Resume stream.
 *
 * @generated from message numinance.ports.authorexecutor.v1.ResumeResponse
 */
export type ResumeResponse = Message<"numinance.ports.authorexecutor.v1.ResumeResponse"> & {
  /**
   * session_id echoes the request on every message.
   *
   * @generated from field: string session_id = 1;
   */
  sessionId: string;

  /**
   * event is required.
   *
   * @generated from field: numinance.ports.authorexecutor.v1.ExecutionEvent event = 2;
   */
  event?: ExecutionEvent | undefined;
};

/**
 * Describes the message numinance.ports.authorexecutor.v1.ResumeResponse.
 * Use `create(ResumeResponseSchema)` to create a new message.
 */
export const ResumeResponseSchema: GenMessage<ResumeResponse> = /*@__PURE__*/
  messageDesc(file_numinance_ports_authorexecutor_v1_authorexecutor, 15);

/**
 * SteerRequest is one piece of human guidance for a running session.
 *
 * @generated from message numinance.ports.authorexecutor.v1.SteerRequest
 */
export type SteerRequest = Message<"numinance.ports.authorexecutor.v1.SteerRequest"> & {
  /**
   * session_id is ^sess_[0-9a-f]{32}$, a running session.
   *
   * @generated from field: string session_id = 1;
   */
  sessionId: string;

  /**
   * message_ref is required: the guidance text the host stored; the provider may resolve it.
   *
   * @generated from field: numinance.types.v1.Reference message_ref = 2;
   */
  messageRef?: Reference | undefined;

  /**
   * principal is required: the name of the human principal who steers, verified by the host, printable, at most 256 bytes.
   *
   * @generated from field: string principal = 3;
   */
  principal: string;
};

/**
 * Describes the message numinance.ports.authorexecutor.v1.SteerRequest.
 * Use `create(SteerRequestSchema)` to create a new message.
 */
export const SteerRequestSchema: GenMessage<SteerRequest> = /*@__PURE__*/
  messageDesc(file_numinance_ports_authorexecutor_v1_authorexecutor, 16);

/**
 * SteerResponse acknowledges delivery.
 *
 * @generated from message numinance.ports.authorexecutor.v1.SteerResponse
 */
export type SteerResponse = Message<"numinance.ports.authorexecutor.v1.SteerResponse"> & {
  /**
   * delivered is true when the harness accepted the guidance into the running session.
   *
   * @generated from field: bool delivered = 1;
   */
  delivered: boolean;
};

/**
 * Describes the message numinance.ports.authorexecutor.v1.SteerResponse.
 * Use `create(SteerResponseSchema)` to create a new message.
 */
export const SteerResponseSchema: GenMessage<SteerResponse> = /*@__PURE__*/
  messageDesc(file_numinance_ports_authorexecutor_v1_authorexecutor, 17);

/**
 * AnswerRequest is a human answer to one question of a session.
 *
 * @generated from message numinance.ports.authorexecutor.v1.AnswerRequest
 */
export type AnswerRequest = Message<"numinance.ports.authorexecutor.v1.AnswerRequest"> & {
  /**
   * session_id is ^sess_[0-9a-f]{32}$, the session that asked.
   *
   * @generated from field: string session_id = 1;
   */
  sessionId: string;

  /**
   * question_id is required: the subject of the session's QUESTION_ASKED event.
   *
   * @generated from field: string question_id = 2;
   */
  questionId: string;

  /**
   * answer_ref is required: the answer text the host stored; the provider may resolve it.
   *
   * @generated from field: numinance.types.v1.Reference answer_ref = 3;
   */
  answerRef?: Reference | undefined;

  /**
   * principal is required: the name of the human principal who answers, verified by the host, printable, at most 256 bytes.
   *
   * @generated from field: string principal = 4;
   */
  principal: string;
};

/**
 * Describes the message numinance.ports.authorexecutor.v1.AnswerRequest.
 * Use `create(AnswerRequestSchema)` to create a new message.
 */
export const AnswerRequestSchema: GenMessage<AnswerRequest> = /*@__PURE__*/
  messageDesc(file_numinance_ports_authorexecutor_v1_authorexecutor, 18);

/**
 * AnswerResponse acknowledges delivery.
 *
 * @generated from message numinance.ports.authorexecutor.v1.AnswerResponse
 */
export type AnswerResponse = Message<"numinance.ports.authorexecutor.v1.AnswerResponse"> & {
  /**
   * delivered is true when the harness accepted the answer.
   *
   * @generated from field: bool delivered = 1;
   */
  delivered: boolean;
};

/**
 * Describes the message numinance.ports.authorexecutor.v1.AnswerResponse.
 * Use `create(AnswerResponseSchema)` to create a new message.
 */
export const AnswerResponseSchema: GenMessage<AnswerResponse> = /*@__PURE__*/
  messageDesc(file_numinance_ports_authorexecutor_v1_authorexecutor, 19);

/**
 * ApproveRequest carries the recorded decision on one pending approval of a session.
 *
 * @generated from message numinance.ports.authorexecutor.v1.ApproveRequest
 */
export type ApproveRequest = Message<"numinance.ports.authorexecutor.v1.ApproveRequest"> & {
  /**
   * session_id is ^sess_[0-9a-f]{32}$, the session that waits.
   *
   * @generated from field: string session_id = 1;
   */
  sessionId: string;

  /**
   * approval_ref is required: the approval the session waits on, ^apr_[0-9a-f]{32}$.
   *
   * @generated from field: string approval_ref = 2;
   */
  approvalRef: string;

  /**
   * decision_id is required: the recorded decision, ^dec_[0-9a-f]{32}$.
   *
   * @generated from field: string decision_id = 3;
   */
  decisionId: string;

  /**
   * outcome is required: DECISION_OUTCOME_ALLOW or DECISION_OUTCOME_DENY, as the decision recorded it; any other value is rejected.
   *
   * @generated from field: numinance.types.v1.DecisionOutcome outcome = 4;
   */
  outcome: DecisionOutcome;
};

/**
 * Describes the message numinance.ports.authorexecutor.v1.ApproveRequest.
 * Use `create(ApproveRequestSchema)` to create a new message.
 */
export const ApproveRequestSchema: GenMessage<ApproveRequest> = /*@__PURE__*/
  messageDesc(file_numinance_ports_authorexecutor_v1_authorexecutor, 20);

/**
 * ApproveResponse acknowledges delivery.
 *
 * @generated from message numinance.ports.authorexecutor.v1.ApproveResponse
 */
export type ApproveResponse = Message<"numinance.ports.authorexecutor.v1.ApproveResponse"> & {
  /**
   * delivered is true when the harness accepted the decision.
   *
   * @generated from field: bool delivered = 1;
   */
  delivered: boolean;
};

/**
 * Describes the message numinance.ports.authorexecutor.v1.ApproveResponse.
 * Use `create(ApproveResponseSchema)` to create a new message.
 */
export const ApproveResponseSchema: GenMessage<ApproveResponse> = /*@__PURE__*/
  messageDesc(file_numinance_ports_authorexecutor_v1_authorexecutor, 21);

/**
 * InterruptRequest names a session to stop.
 *
 * @generated from message numinance.ports.authorexecutor.v1.InterruptRequest
 */
export type InterruptRequest = Message<"numinance.ports.authorexecutor.v1.InterruptRequest"> & {
  /**
   * session_id is ^sess_[0-9a-f]{32}$.
   *
   * @generated from field: string session_id = 1;
   */
  sessionId: string;
};

/**
 * Describes the message numinance.ports.authorexecutor.v1.InterruptRequest.
 * Use `create(InterruptRequestSchema)` to create a new message.
 */
export const InterruptRequestSchema: GenMessage<InterruptRequest> = /*@__PURE__*/
  messageDesc(file_numinance_ports_authorexecutor_v1_authorexecutor, 22);

/**
 * InterruptResponse acknowledges the request.
 *
 * @generated from message numinance.ports.authorexecutor.v1.InterruptResponse
 */
export type InterruptResponse = Message<"numinance.ports.authorexecutor.v1.InterruptResponse"> & {
  /**
   * accepted is true when the session is stopping or already stopped.
   *
   * @generated from field: bool accepted = 1;
   */
  accepted: boolean;
};

/**
 * Describes the message numinance.ports.authorexecutor.v1.InterruptResponse.
 * Use `create(InterruptResponseSchema)` to create a new message.
 */
export const InterruptResponseSchema: GenMessage<InterruptResponse> = /*@__PURE__*/
  messageDesc(file_numinance_ports_authorexecutor_v1_authorexecutor, 23);

/**
 * CheckpointRequest names a session to snapshot.
 *
 * @generated from message numinance.ports.authorexecutor.v1.CheckpointRequest
 */
export type CheckpointRequest = Message<"numinance.ports.authorexecutor.v1.CheckpointRequest"> & {
  /**
   * session_id is ^sess_[0-9a-f]{32}$.
   *
   * @generated from field: string session_id = 1;
   */
  sessionId: string;
};

/**
 * Describes the message numinance.ports.authorexecutor.v1.CheckpointRequest.
 * Use `create(CheckpointRequestSchema)` to create a new message.
 */
export const CheckpointRequestSchema: GenMessage<CheckpointRequest> = /*@__PURE__*/
  messageDesc(file_numinance_ports_authorexecutor_v1_authorexecutor, 24);

/**
 * CheckpointResponse names the snapshot.
 *
 * @generated from message numinance.ports.authorexecutor.v1.CheckpointResponse
 */
export type CheckpointResponse = Message<"numinance.ports.authorexecutor.v1.CheckpointResponse"> & {
  /**
   * snapshot_ref is the workspace snapshot the host stored.
   *
   * @generated from field: numinance.types.v1.Reference snapshot_ref = 1;
   */
  snapshotRef?: Reference | undefined;
};

/**
 * Describes the message numinance.ports.authorexecutor.v1.CheckpointResponse.
 * Use `create(CheckpointResponseSchema)` to create a new message.
 */
export const CheckpointResponseSchema: GenMessage<CheckpointResponse> = /*@__PURE__*/
  messageDesc(file_numinance_ports_authorexecutor_v1_authorexecutor, 25);

/**
 * SessionMode is the mode of a session run.
 *
 * @generated from enum numinance.ports.authorexecutor.v1.SessionMode
 */
export enum SessionMode {
  /**
   * SESSION_MODE_UNSPECIFIED is the zero value; it is rejected.
   *
   * @generated from enum value: SESSION_MODE_UNSPECIFIED = 0;
   */
  UNSPECIFIED = 0,

  /**
   * SESSION_MODE_PLAN runs the harness's plan mode read-only and ends after PLAN_PRODUCED.
   *
   * @generated from enum value: SESSION_MODE_PLAN = 1;
   */
  PLAN = 1,

  /**
   * SESSION_MODE_EXECUTE runs the harness to implement the contract under the run's grant.
   *
   * @generated from enum value: SESSION_MODE_EXECUTE = 2;
   */
  EXECUTE = 2,
}

/**
 * Describes the enum numinance.ports.authorexecutor.v1.SessionMode.
 */
export const SessionModeSchema: GenEnum<SessionMode> = /*@__PURE__*/
  enumDesc(file_numinance_ports_authorexecutor_v1_authorexecutor, 0);

/**
 * ExecutionEventType is the type of one event of the canonical execution stream. The stream is a provider claim, recorded as execution evidence and an input to the evaluation corpus.
 *
 * @generated from enum numinance.ports.authorexecutor.v1.ExecutionEventType
 */
export enum ExecutionEventType {
  /**
   * EXECUTION_EVENT_TYPE_UNSPECIFIED is the zero value; it is rejected by the host.
   *
   * @generated from enum value: EXECUTION_EVENT_TYPE_UNSPECIFIED = 0;
   */
  UNSPECIFIED = 0,

  /**
   * EXECUTION_EVENT_TYPE_EXECUTION_STARTED is the first event of every stream, at sequence 1.
   *
   * @generated from enum value: EXECUTION_EVENT_TYPE_EXECUTION_STARTED = 1;
   */
  EXECUTION_STARTED = 1,

  /**
   * EXECUTION_EVENT_TYPE_PLAN_ACCEPTED reports that the harness took the plan of plan_ref as its own.
   *
   * @generated from enum value: EXECUTION_EVENT_TYPE_PLAN_ACCEPTED = 2;
   */
  PLAN_ACCEPTED = 2,

  /**
   * EXECUTION_EVENT_TYPE_TOOL_INTENT reports a tool call the harness is about to make.
   *
   * @generated from enum value: EXECUTION_EVENT_TYPE_TOOL_INTENT = 3;
   */
  TOOL_INTENT = 3,

  /**
   * EXECUTION_EVENT_TYPE_TOOL_ALLOWED echoes the broker's allow of a tool intent; it authorizes nothing.
   *
   * @generated from enum value: EXECUTION_EVENT_TYPE_TOOL_ALLOWED = 4;
   */
  TOOL_ALLOWED = 4,

  /**
   * EXECUTION_EVENT_TYPE_TOOL_DENIED echoes the broker's denial of a tool intent.
   *
   * @generated from enum value: EXECUTION_EVENT_TYPE_TOOL_DENIED = 5;
   */
  TOOL_DENIED = 5,

  /**
   * EXECUTION_EVENT_TYPE_TOOL_RESULT reports the result of a tool call.
   *
   * @generated from enum value: EXECUTION_EVENT_TYPE_TOOL_RESULT = 6;
   */
  TOOL_RESULT = 6,

  /**
   * EXECUTION_EVENT_TYPE_FILE_CHANGED reports a file of the worktree created, changed or removed; the candidate is the host's own diff of the worktree, never derived from these events.
   *
   * @generated from enum value: EXECUTION_EVENT_TYPE_FILE_CHANGED = 7;
   */
  FILE_CHANGED = 7,

  /**
   * EXECUTION_EVENT_TYPE_COMMAND_EXECUTED reports a command the harness ran.
   *
   * @generated from enum value: EXECUTION_EVENT_TYPE_COMMAND_EXECUTED = 8;
   */
  COMMAND_EXECUTED = 8,

  /**
   * EXECUTION_EVENT_TYPE_NETWORK_REQUEST reports a network request the harness made through the egress proxy; the proxy's own record names the destination.
   *
   * @generated from enum value: EXECUTION_EVENT_TYPE_NETWORK_REQUEST = 9;
   */
  NETWORK_REQUEST = 9,

  /**
   * EXECUTION_EVENT_TYPE_CREDENTIAL_REQUEST reports a credential handle the harness asked the broker for.
   *
   * @generated from enum value: EXECUTION_EVENT_TYPE_CREDENTIAL_REQUEST = 10;
   */
  CREDENTIAL_REQUEST = 10,

  /**
   * EXECUTION_EVENT_TYPE_TEST_RESULT reports the result of a test run.
   *
   * @generated from enum value: EXECUTION_EVENT_TYPE_TEST_RESULT = 11;
   */
  TEST_RESULT = 11,

  /**
   * EXECUTION_EVENT_TYPE_CHECKPOINT reports a checkpoint the harness can resume from.
   *
   * @generated from enum value: EXECUTION_EVENT_TYPE_CHECKPOINT = 12;
   */
  CHECKPOINT = 12,

  /**
   * EXECUTION_EVENT_TYPE_BUDGET_EVENT reports budget consumption or a budget reached.
   *
   * @generated from enum value: EXECUTION_EVENT_TYPE_BUDGET_EVENT = 13;
   */
  BUDGET_EVENT = 13,

  /**
   * EXECUTION_EVENT_TYPE_EXECUTION_COMPLETED is terminal: the harness finished its work.
   *
   * @generated from enum value: EXECUTION_EVENT_TYPE_EXECUTION_COMPLETED = 14;
   */
  EXECUTION_COMPLETED = 14,

  /**
   * EXECUTION_EVENT_TYPE_EXECUTION_FAILED is terminal: the harness stopped without finishing its work.
   *
   * @generated from enum value: EXECUTION_EVENT_TYPE_EXECUTION_FAILED = 15;
   */
  EXECUTION_FAILED = 15,

  /**
   * EXECUTION_EVENT_TYPE_SESSION_STARTED is the first event of a StartSession stream, at sequence 1. Since 1.3.0, as every value below.
   *
   * @generated from enum value: EXECUTION_EVENT_TYPE_SESSION_STARTED = 16;
   */
  SESSION_STARTED = 16,

  /**
   * EXECUTION_EVENT_TYPE_PLAN_PRODUCED reports the plan a mode PLAN run produced; its reference names the plan document the host stored, which GetPlan returns.
   *
   * @generated from enum value: EXECUTION_EVENT_TYPE_PLAN_PRODUCED = 17;
   */
  PLAN_PRODUCED = 17,

  /**
   * EXECUTION_EVENT_TYPE_COST_UPDATE reports the provider's claim of the run's cost so far; budget accounting uses the host's own measurement.
   *
   * @generated from enum value: EXECUTION_EVENT_TYPE_COST_UPDATE = 18;
   */
  COST_UPDATE = 18,

  /**
   * EXECUTION_EVENT_TYPE_QUESTION_ASKED reports a question the harness asks a human; its subject is the question id an Answer names. The question text is untrusted content the event references.
   *
   * @generated from enum value: EXECUTION_EVENT_TYPE_QUESTION_ASKED = 19;
   */
  QUESTION_ASKED = 19,

  /**
   * EXECUTION_EVENT_TYPE_STEER_RECEIVED reports that the harness received the guidance of a Steer.
   *
   * @generated from enum value: EXECUTION_EVENT_TYPE_STEER_RECEIVED = 20;
   */
  STEER_RECEIVED = 20,

  /**
   * EXECUTION_EVENT_TYPE_HUMAN_TAKEOVER is recorded by the host when a human takes the session over; a provider never sends it (file comment, Session streams).
   *
   * @generated from enum value: EXECUTION_EVENT_TYPE_HUMAN_TAKEOVER = 21;
   */
  HUMAN_TAKEOVER = 21,

  /**
   * EXECUTION_EVENT_TYPE_SESSION_RESUMED is the first event of a Resume stream, at sequence 1.
   *
   * @generated from enum value: EXECUTION_EVENT_TYPE_SESSION_RESUMED = 22;
   */
  SESSION_RESUMED = 22,

  /**
   * EXECUTION_EVENT_TYPE_INTERRUPTED is terminal in a session stream: the harness stopped at a safe point after Interrupt, and the session can be resumed.
   *
   * @generated from enum value: EXECUTION_EVENT_TYPE_INTERRUPTED = 23;
   */
  INTERRUPTED = 23,
}

/**
 * Describes the enum numinance.ports.authorexecutor.v1.ExecutionEventType.
 */
export const ExecutionEventTypeSchema: GenEnum<ExecutionEventType> = /*@__PURE__*/
  enumDesc(file_numinance_ports_authorexecutor_v1_authorexecutor, 1);

/**
 * AuthorExecutorService is the authorexecutor port an executor adapter serves.
 *
 * @generated from service numinance.ports.authorexecutor.v1.AuthorExecutorService
 */
export const AuthorExecutorService: GenService<{
  /**
   * Capabilities returns the executor capabilities the adapter claims (ExecutorCapabilities). The host calls it just before Execute, as its own READ invocation with its own decision under the run's grant, and keeps the answer for that run only; the router reads the ExecutorManifest pinned in the lockfile, never this answer. An answer that names a capability the pinned manifest does not declare is a provider fault and the host dispatches no Execute for the run; a request whose allowed_capabilities name one the answer omits is refused.
   *
   * @generated from rpc numinance.ports.authorexecutor.v1.AuthorExecutorService.Capabilities
   */
  capabilities: {
    methodKind: "unary";
    input: typeof CapabilitiesRequestSchema;
    output: typeof CapabilitiesResponseSchema;
  },
  /**
   * Deprecated in 1.3.0: replaced by StartSession with mode EXECUTE, or Resume of the planning session with mode EXECUTE (ADR 0075); still served for the deprecation window, and the host reports a call with a DEPRECATED diagnostic (not yet done: no host code emits it).
   * Execute runs the harness for one run of one work unit and streams its ExecutionEvents. MEDIUM: the harness writes only inside the disposable work-unit sandbox, and its effects outside it pass the egress proxy and the broker under the run's grant; the decision for a dispatch takes the higher of MEDIUM and the risk of every granted credential intent (from the broker catalog) and egress destination (from the signed network policy), and an unclassified one counts as PRIVILEGED. Not idempotent: a harness is not deterministic, so the host writes the dispatch of a run_id durably before dispatch, never dispatches a run_id twice, and a retry is a new run. No dry run: the plan was gated before Execute (PlanGate), the sandbox is discarded unless the candidate is assembled, and running the harness is the only way to learn what it would change.
   *
   * @generated from rpc numinance.ports.authorexecutor.v1.AuthorExecutorService.Execute
   */
  execute: {
    methodKind: "server_streaming";
    input: typeof ExecuteRequestSchema;
    output: typeof ExecuteResponseSchema;
  },
  /**
   * Deprecated in 1.3.0: replaced by StartSession with mode PLAN and GetPlan (ADR 0075); still served for the deprecation window, and the host reports a call with a DEPRECATED diagnostic (not yet done: no host code emits it). Until the decision point decides a StartSession by its mode (ADR 0075, proposed; see StartSession), Plan stays the planning dispatch that the plan floor allows in Classified.
   * Plan runs the harness as the planning run of a Change: read only, in state Classified, before any plan exists, and streams the same ExecutionEvents as Execute, in PlanResponse. READ: the run writes nothing the Change keeps. The host runs it with a read-only worktree, allowed_paths empty, no credential_capabilities and no capability that writes, and refuses any request that breaks one of these before it dispatches; it never assembles a candidate from a Plan run; a FILE_CHANGED event of a Plan run breaks the stream. The plan it produces is a document the host stores as an artifact of the run, which the Engine parses as untrusted input and freezes as the plan digest before any write grant (and so any Execute) can be issued. The decision for a dispatch takes the higher of READ and the risk of every granted credential intent (from the broker catalog) and egress destination (from the signed network policy), and an unclassified one counts as PRIVILEGED, exactly as for Execute, so a planner that reaches a model through the egress proxy is decided at that risk. It is a verb of its own, and not an Execute without a work unit, because the policy decision point derives side effect from the verb alone and Execute is MEDIUM and bound to a gated plan (the plan floor), which a planning run precedes. Not idempotent and no dry run, for the reasons of Execute: a harness is not deterministic, the host writes the dispatch of a run_id durably before dispatch, never dispatches a run_id twice, and a retry is a new run. Plan declares no evidence types, as Execute declares none: the host records the stream of the run and the document it stores as its own evidence, and a provider claim is never a receipt. Plan is a capability, not a Core verb: an adapter that serves it claims EXECUTOR_CAPABILITY_STRUCTURED_PLAN in its Capabilities answer (negotiated through that verb, as the host does just before a run), and the host dispatches Plan only to an adapter whose answer contains it (a request whose allowed_capabilities name it is refused when the answer omits it, as for any capability). An adapter that does not serve it answers UNIMPLEMENTED even so, which the host treats as an executor that cannot plan: the run fails closed and no write grant is issued. Not yet done: no host code dispatches this RPC. Today a planning run is dispatched through Execute, on the fake executor only (the policy decision is still taken under the READ verb and the grant capability authorexecutor.plan); the Plan dispatch, the host refusal of an adapter that omits STRUCTURED_PLAN and the UNIMPLEMENTED fail-closed defence are owed with the read-only worktree prerequisite (ADR 0046, C4).
   *
   * @generated from rpc numinance.ports.authorexecutor.v1.AuthorExecutorService.Plan
   */
  plan: {
    methodKind: "server_streaming";
    input: typeof PlanRequestSchema;
    output: typeof PlanResponseSchema;
  },
  /**
   * StartSession starts a harness session for one contract in mode PLAN or EXECUTE and streams its ExecutionEvents (session streams, file comment). The contract is the boundary, the acceptance criteria and the grant of the run, under every rule of ChangeExecutionRequest; in mode PLAN it also follows the read-only rules of Plan (no work unit, plan_ref naming the task, allowed_paths empty, no credential_capabilities, no capability that writes), the host never assembles a candidate from a PLAN run, and a FILE_CHANGED event breaks the stream. MEDIUM, the worst case over both modes: in mode EXECUTE the harness writes inside the disposable work-unit sandbox as under Execute. The decision for a dispatch takes the higher of MEDIUM and the risk of every granted credential intent and egress destination, as for Execute. The verb is decided at MEDIUM in mode PLAN too, so the plan floor refuses a planning StartSession in Classified until the decision point decides a session verb by its mode; that question is open (ADR 0075, proposed) and Plan remains the planning dispatch until it is settled. Not idempotent: a harness is not deterministic, so the host writes the dispatch of the session id and run_id durably before dispatch and never dispatches either twice; a retry is a new session. No dry run: the plan was gated before an EXECUTE session (PlanGate), a PLAN session writes nothing the Change keeps, and running the harness is the only way to learn what it would do. No evidence types: the host records the stream as its own receipts, as for Execute.
   *
   * @generated from rpc numinance.ports.authorexecutor.v1.AuthorExecutorService.StartSession
   */
  startSession: {
    methodKind: "server_streaming";
    input: typeof StartSessionRequestSchema;
    output: typeof StartSessionResponseSchema;
  },
  /**
   * GetPlan returns the plan a mode PLAN session produced, as a reference to the plan document the host stored for the session (the reference of its PLAN_PRODUCED event). The Engine parses the document as untrusted input and freezes it as the plan digest before any write grant is issued. FAILED_PRECONDITION for a session that has produced no plan yet; NOT_FOUND for a session the adapter does not hold. Served by an adapter that claims EXECUTOR_CAPABILITY_PLAN_MODE. A provider names only an artifact the host stored and handed to it for this session (the rule of ExecutionEvent.references); plugin/v1 has no upload yet, so until a plugin/v1 minor adds one a provider on the plugin protocol cannot name a new artifact and answers UNIMPLEMENTED.
   *
   * @generated from rpc numinance.ports.authorexecutor.v1.AuthorExecutorService.GetPlan
   */
  getPlan: {
    methodKind: "unary";
    input: typeof GetPlanRequestSchema;
    output: typeof GetPlanResponseSchema;
  },
  /**
   * Resume continues an existing session as a new run under a new contract (a new run_id and grant_id, and the boundary of the new grant) in mode PLAN or EXECUTE, and streams its ExecutionEvents (session streams, file comment). It is how a session planned under a read-only grant continues after PlanGate under the newly issued write grant, and how the review-comment and self-heal loops reach the same session; the grant never changes during a run, and a new grant applies only at a Resume. The host resumes only a session whose last stream ended with EXECUTION_COMPLETED or INTERRUPTED, and refuses with FAILED_PRECONDITION a session that is running, failed or unknown. MEDIUM, NOT idempotent and no dry run for the reasons of StartSession: the host writes the dispatch of the run_id durably before dispatch and never dispatches it twice. Served by an adapter that claims EXECUTOR_CAPABILITY_SESSION_RESUME; otherwise the Engine falls back to a snapshot restart.
   *
   * @generated from rpc numinance.ports.authorexecutor.v1.AuthorExecutorService.Resume
   */
  resume: {
    methodKind: "server_streaming";
    input: typeof ResumeRequestSchema;
    output: typeof ResumeResponseSchema;
  },
  /**
   * Steer delivers human guidance into the running session; the running stream then holds a STEER_RECEIVED event. The guidance is the content of message_ref, human text delivered labelled as guidance and never as authority: it can neither widen the grant nor change the boundary of the run. The human named in principal is recorded by the host as a co-author of the Change, who cannot approve it (design section 12). MEDIUM: guidance can redirect the whole run inside its grant. Idempotent by the host's key: a replay delivers the guidance once. No dry run: delivery is the whole effect. Served by an adapter that claims EXECUTOR_CAPABILITY_STEER; FAILED_PRECONDITION for a session that is not running.
   *
   * @generated from rpc numinance.ports.authorexecutor.v1.AuthorExecutorService.Steer
   */
  steer: {
    methodKind: "unary";
    input: typeof SteerRequestSchema;
    output: typeof SteerResponseSchema;
  },
  /**
   * Answer replies to a question the harness asked (a QUESTION_ASKED event whose subject is question_id) with the content of answer_ref, human text delivered as an answer and never as authority. The human named in principal is recorded by the host as a co-author of the Change. MEDIUM: an answer can redirect the whole run inside its grant. Idempotent by the host's key and by question_id: a second answer to the same question is FAILED_PRECONDITION. No dry run: delivery is the whole effect. Served by an adapter that claims EXECUTOR_CAPABILITY_APPROVAL_CALLBACKS.
   *
   * @generated from rpc numinance.ports.authorexecutor.v1.AuthorExecutorService.Answer
   */
  answer: {
    methodKind: "unary";
    input: typeof AnswerRequestSchema;
    output: typeof AnswerResponseSchema;
  },
  /**
   * Approve replies to an approval the session is waiting on with the decision the host recorded for it: the approval named approval_ref was decided by the policy decision point and its approvers outside the session, as decision_id, and the harness learns only the outcome. The decision is the host's, never the harness's or the model's: the host refuses a request whose decision_id is not a recorded decision for that approval of this session, and an allowed write still passes the broker, the egress proxy and the plugin host under the run's grant. MEDIUM: it releases a held action of the run. Idempotent by the host's key and by approval_ref: a second reply to the same approval is FAILED_PRECONDITION. No dry run: delivery is the whole effect. Served by an adapter that claims EXECUTOR_CAPABILITY_APPROVAL_CALLBACKS.
   *
   * @generated from rpc numinance.ports.authorexecutor.v1.AuthorExecutorService.Approve
   */
  approve: {
    methodKind: "unary";
    input: typeof ApproveRequestSchema;
    output: typeof ApproveResponseSchema;
  },
  /**
   * Interrupt asks the running session to stop at its next safe point; the running stream then ends with INTERRUPTED and the session can be resumed. The host still ends the call at the deadline whatever the harness does. LOW: stopping is narrowly scoped and undone by Resume. Idempotent: an interrupt of a session that is stopping or stopped answers accepted and changes nothing. No dry run: the request is the whole effect. Served by an adapter that claims EXECUTOR_CAPABILITY_INTERRUPT; otherwise the host cancels the call.
   *
   * @generated from rpc numinance.ports.authorexecutor.v1.AuthorExecutorService.Interrupt
   */
  interrupt: {
    methodKind: "unary";
    input: typeof InterruptRequestSchema;
    output: typeof InterruptResponseSchema;
  },
  /**
   * Checkpoint snapshots the workspace of the session and returns a reference to the snapshot the host stored, which a later snapshot restart starts from; the running stream holds a CHECKPOINT event that names the same reference. LOW: it writes a snapshot artifact and changes nothing in the worktree. Idempotent by the host's key: a replay answers the first snapshot. No dry run: the snapshot is the whole effect. Served by an adapter that claims EXECUTOR_CAPABILITY_CHECKPOINT. A provider names only an artifact the host stored and handed to it for this session (the rule of ExecutionEvent.references); plugin/v1 has no upload yet, so until a plugin/v1 minor adds one a provider on the plugin protocol cannot name a new artifact and answers UNIMPLEMENTED.
   *
   * @generated from rpc numinance.ports.authorexecutor.v1.AuthorExecutorService.Checkpoint
   */
  checkpoint: {
    methodKind: "unary";
    input: typeof CheckpointRequestSchema;
    output: typeof CheckpointResponseSchema;
  },
}> = /*@__PURE__*/
  serviceDesc(file_numinance_ports_authorexecutor_v1_authorexecutor, 0);

