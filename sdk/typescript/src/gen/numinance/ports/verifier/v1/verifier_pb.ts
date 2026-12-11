// The verifier port (ADR 0009): one verifier runs its checks on one candidate and reports findings.
// Callers: only the verification context calls this port, for a run whose ActionContext.actor_kind is reviewer-agent, whose actor_principal and run_id each differ from those of every author run of the Change, not only the latest; the host refuses every other actor kind and a call that breaks either inequality. The verifier runs in its own sandbox with read-only access to the candidate, no write scope and no credential capability. The port is never a model tool, and no tool_groups or scopes are declared.
// Sandbox: Run executes candidate code, such as agent-written tests, so the verifier's sandbox has default-deny egress: no egress destination and no credential intent is granted, IMDS and link-local ranges are denied, and the only connection is the one to the host. The host refuses to dispatch Run to a verifier whose manifest or grant names any egress destination or credential intent, and runs it at least at the sandbox floor's minimum profile, recorded in evidence. What the checks need comes with the candidate or the verifier's image. Candidate code: any check that executes candidate code (tests, build scripts, hooks) runs in a nested sandbox under a separate uid and its own namespaces, with no access to the plugin or host channel or any inherited descriptor, no write access to the verifier's binaries, working files or reports, and no ptrace or signals to the verifier's processes; its output is data for that check only and never changes another check's report, the evidence the verifier emits or the RunResponse. The verifier reads that output as untrusted input: size-limited, where output over the limit ends the call FAILED and is never truncated to continue, parsed without entity or include expansion, and a parse failure ends the call FAILED. Where the nested sandbox cannot be built, as under the process profile, the call ends UNAVAILABLE and candidate code never runs unnested. LOW rests on these rules.
// Configuration: config_ref is the only configuration the checks honour. The host takes it from the LanguageToolchain or ArchitecturePack binding and refuses one that names an artifact of the candidate or of the author run. The provider ignores or overrides configuration and suppression directives inside the candidate (tool settings files, inline suppressions, test hooks); where a tool cannot ignore one, the provider reports each such directive as a finding, so an author cannot switch a check off from the candidate.
// Untrusted answers: every finding is a provider claim and untrusted data. The verification context checks the bounds below, stores the findings as an artifact referenced by digest, and the gate reads the Verdict, never raw findings. A message, path or rule_id is rendered delimited and labelled as untrusted wherever it reaches a prompt, a ticket or a PR, never as instructions.
// Payloads: candidate_ref and config_ref are references the provider resolves through HostService.ResolveReference; no request or response carries candidate content (a platform invariant: payloads carry references, never content).
// Operation: Run is one OPERATION call on PluginService.Invoke: RUNNING messages carry status and diagnostics only, and the terminal message carries RunResponse when SUCCEEDED. There are no start, get and cancel verbs because the host holds the stream: at the deadline or on a cancel the host ends the call and records the run as failed. A lost stream is not reattached; the verification context starts a new Run, which is safe because Run changes nothing outside its sandbox.
// Status codes: INVALID_ARGUMENT for a request that breaks a bound, NOT_FOUND for a reference the host cannot resolve, UNAVAILABLE when the checks cannot start, including a config naming a check the provider cannot run and a nested sandbox that cannot be built. A check that crashes, times out or cannot complete ends the call FAILED with no findings, never SUCCEEDED with a partial list, and the layer is inconclusive, never passed. Findings are results, not failures: a run that finds violations SUCCEEDS.
// Evidence: Run declares one record type, VerifierReport (fixed with the verification context before the first spec tag): a provider emits exactly one per call through HostService.EmitEvidence, a compact receipt of what the tool said, never the findings. Its payload is a google.protobuf.Struct of at most 16 KiB with the keys check (the check the config named), exit_code, output_bytes, output_sha256 (the digest of the raw tool output, so the evidence names what the tool said without storing it), findings (the count after merging by fingerprint) and replayed (true when a recorded output stood in for the tool). A call that ends SUCCEEDED without it is PARTIAL, and the verification context treats the layer as inconclusive. The design's evidence_refs are the ActionResult.evidence_ids of the terminal message (HostService.EmitEvidence), so a provider cannot name an artifact it did not emit.
// Bounds: every string is at most 1024 bytes unless stated; output still out of bounds after the normalisation stated on a field is rejected, never truncated by the host; enums are closed, and zero and unknown numbers are rejected; a field unknown to the host's descriptor copy is rejected (plugin/v1 Invoke strict decoding), so a provider sends a field added in a later minor only when HandshakeRequest.spec_version is at least that minor or behind a negotiated capability. Printable means Unicode categories L, M, N, P, S and U+0020. A RunResponse is at most 1024 findings of at most about 2.6 KiB each, so it fits one Invoke message of at most 4 MiB. The host rejects a RunResponse that breaks a rule of this file and records the run as failed.
// Receipt keys since 1.3.0: the VerifierReport payload may also carry command_sha256, tests_passed, tests_failed and screenshots, so a pull request's proof section can say what ran from receipts alone (commands, exit codes, test counts, screenshots). The keys of the payload are the proto field names of the VerifierReport message below, as protojson writes them with proto names; the payload stays a google.protobuf.Struct, and a host or reader built before 1.3.0 that does not know a key ignores it. A provider sends a 1.3.0 key only when HandshakeRequest.spec_version is at least 1.3.0.
// Command verifiers since 1.4.0: running a command is a typed provider, never a string in configuration. A command verifier's config_ref content is a CommandConfig (protojson with proto names, unknown keys refused): a fixed CommandTemplate (an argument array, an environment allow-list, a working directory, a timeout and a declared output shape) whose typed slots the binding fills with validated arguments passed as data, never through a shell, and an optional TestSelection that maps changed files to the tests to run. The provider runs a template only when it comes from signed or owner-approved configuration: the official providers take the set of approved template digests from their launch configuration and refuse any other template INVALID_ARGUMENT before anything runs. A destructive step (a database reset, a drop, a wipe) runs only when the template names it as a literal in destructive_steps; no argument, enum value or test selection can add one. A template that runs candidate code needs the nested sandbox of this port; where it cannot be built the call ends UNAVAILABLE.
// Remote-command verifier since 1.4.0: a command verifier whose CommandConfig sets remote runs the template on a remote test machine. Its candidate is a worktree pointer the host writes (the work unit's worktree and the commit recorded for it); the provider refuses a dirty worktree or one whose head is not that commit (CONFLICT), syncs the tree of that commit into the directory reserved for Numinance on the machine, runs the template there and returns findings and one VerifierReport whose remote_machine, synced_commit and residual_risk keys state where and what ran. It runs one job at a time per machine; a machine held by another run is CONFLICT. A sync or connection failure ends UNAVAILABLE, never SUCCEEDED, so the layer is inconclusive, never passed. A required interactive sign-in ends PERMISSION_DENIED, which the verification context escalates to a human. Exception to the sandbox rule above, for this provider only: its manifest names exactly one network intent (the machine, from the operator's launch configuration) and exactly one credential intent, verifier.remote.<machine>, whose handle the broker issues to the reviewer-identity run; the address and key reach the provider only through that handle, never through the candidate, the config or the author's harness, which has no shell, key or network route to the machine and cannot invoke this port. Agent-written tests still execute on that machine; residual_risk states it.
// Every element is since 1.0.0 unless its annotation states another version.

// @generated by protoc-gen-es v2.16.0 with parameter "target=ts"
// @generated from file numinance/ports/verifier/v1/verifier.proto (package numinance.ports.verifier.v1, syntax proto3)
/* eslint-disable */

import type { GenEnum, GenFile, GenMessage, GenService } from "@bufbuild/protobuf/codegenv2";
import { enumDesc, fileDesc, messageDesc, serviceDesc } from "@bufbuild/protobuf/codegenv2";
import { file_numinance_annotations_v1_annotations } from "../../../annotations/v1/annotations_pb";
import type { FindingSeverity, Reference } from "../../../types/v1/types_pb";
import { file_numinance_types_v1_types } from "../../../types/v1/types_pb";
import type { Message } from "@bufbuild/protobuf";

/**
 * Describes the file numinance/ports/verifier/v1/verifier.proto.
 */
export const file_numinance_ports_verifier_v1_verifier: GenFile = /*@__PURE__*/
  fileDesc("CipudW1pbmFuY2UvcG9ydHMvdmVyaWZpZXIvdjEvdmVyaWZpZXIucHJvdG8SG251bWluYW5jZS5wb3J0cy52ZXJpZmllci52MSKPAQoKUnVuUmVxdWVzdBJBCg1jYW5kaWRhdGVfcmVmGAEgASgLMh0ubnVtaW5hbmNlLnR5cGVzLnYxLlJlZmVyZW5jZUILkrUYBwoFMS4wLjASPgoKY29uZmlnX3JlZhgCIAEoCzIdLm51bWluYW5jZS50eXBlcy52MS5SZWZlcmVuY2VCC5K1GAcKBTEuMC4wIpsBCgtSdW5SZXNwb25zZRJACgVpdGVtcxgBIAMoCzIkLm51bWluYW5jZS5wb3J0cy52ZXJpZmllci52MS5GaW5kaW5nQguStRgHCgUxLjAuMBJKCgdzdW1tYXJ5GAIgASgLMiwubnVtaW5hbmNlLnBvcnRzLnZlcmlmaWVyLnYxLkZpbmRpbmdzU3VtbWFyeUILkrUYBwoFMS4wLjAi8QEKB0ZpbmRpbmcSHAoHcnVsZV9pZBgBIAEoCUILkrUYBwoFMS4wLjASQgoIc2V2ZXJpdHkYAiABKA4yIy5udW1pbmFuY2UudHlwZXMudjEuRmluZGluZ1NldmVyaXR5QguStRgHCgUxLjAuMBJECghsb2NhdGlvbhgDIAEoCzIlLm51bWluYW5jZS5wb3J0cy52ZXJpZmllci52MS5Mb2NhdGlvbkILkrUYBwoFMS4wLjASHAoHbWVzc2FnZRgEIAEoCUILkrUYBwoFMS4wLjASIAoLZmluZ2VycHJpbnQYBSABKAlCC5K1GAcKBTEuMC4wImUKCExvY2F0aW9uEhkKBHBhdGgYASABKAlCC5K1GAcKBTEuMC4wEh8KCnN0YXJ0X2xpbmUYAiABKA1CC5K1GAcKBTEuMC4wEh0KCGVuZF9saW5lGAMgASgNQguStRgHCgUxLjAuMCJaCg9GaW5kaW5nc1N1bW1hcnkSRwoGY291bnRzGAEgAygLMioubnVtaW5hbmNlLnBvcnRzLnZlcmlmaWVyLnYxLlNldmVyaXR5Q291bnRCC5K1GAcKBTEuMC4wIm8KDVNldmVyaXR5Q291bnQSQgoIc2V2ZXJpdHkYASABKA4yIy5udW1pbmFuY2UudHlwZXMudjEuRmluZGluZ1NldmVyaXR5QguStRgHCgUxLjAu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krUYBwoFMS40LjAimgEKDVRlc3RTZWxlY3Rpb24SGQoEc2xvdBgBIAEoCUILkrUYBwoFMS40LjASSgoFcnVsZXMYAiADKAsyLi5udW1pbmFuY2UucG9ydHMudmVyaWZpZXIudjEuVGVzdFNlbGVjdGlvblJ1bGVCC5K1GAcKBTEuNC4wEiIKDWNoYW5nZWRfcGF0aHMYAyADKAlCC5K1GAcKBTEuNC4wIlMKEVRlc3RTZWxlY3Rpb25SdWxlEiIKDXBhdGhfcHJlZml4ZXMYASADKAlCC5K1GAcKBTEuNC4wEhoKBXRlc3RzGAIgAygJQguStRgHCgUxLjQuMCIsCgxSZW1vdGVUYXJnZXQSHAoHbWFjaGluZRgBIAEoCUILkrUYBwoFMS40LjAqZAoIU2xvdFR5cGUSGQoVU0xPVF9UWVBFX1VOU1BFQ0lGSUVEEAASEgoOU0xPVF9UWVBFX1BBVEgQARIVChFTTE9UX1RZUEVfVEVTVF9JRBACEhIKDlNMT1RfVFlQRV9FTlVNEAMqYwoLT3V0cHV0U2hhcGUSHAoYT1VUUFVUX1NIQVBFX1VOU1BFQ0lGSUVEEAASGgoWT1VUUFVUX1NIQVBFX0VYSVRfQ09ERRABEhoKFk9VVFBVVF9TSEFQRV9KVU5JVF9YTUwQAjLUAQoPVmVyaWZpZXJTZXJ2aWNlEsABCgNSdW4SJy5udW1pbmFuY2UucG9ydHMudmVyaWZpZXIudjEuUnVuUmVxdWVzdBooLm51bWluYW5jZS5wb3J0cy52ZXJpZmllci52MS5SdW5SZXNwb25zZSJmirUYYggCEAIYATIOVmVyaWZpZXJSZXBvcnRCBTEuMC4wSkNSdW5zIG9uZSB2ZXJpZmllcidzIGNoZWNrcyBvbiBhIGNhbmRpZGF0ZSBhbmQgcmV0dXJucyBpdHMgZmluZGluZ3MuQpYCCh9jb20ubnVtaW5hbmNlLnBvcnRzLnZlcmlmaWVyLnYxQg1WZXJpZmllclByb3RvUAFaVWdpdGh1Yi5jb20vbnVtaW5hbmNlL251bWluYW5jZS1zcGVjL3Nkay9nby9nZW4vbnVtaW5hbmNlL3BvcnRzL3ZlcmlmaWVyL3YxO3ZlcmlmaWVydjGiAgNOUFaqAhtOdW1pbmFuY2UuUG9ydHMuVmVyaWZpZXIuVjHKAhtOdW1pbmFuY2VcUG9ydHNcVmVyaWZpZXJcVjHiAidOdW1pbmFuY2VcUG9ydHNcVmVyaWZpZXJcVjFcR1BCTWV0YWRhdGHqAh5OdW1pbmFuY2U6OlBvcnRzOjpWZXJpZmllcjo6VjFiBnByb3RvMw", [file_numinance_annotations_v1_annotations, file_numinance_types_v1_types]);

/**
 * RunRequest names the candidate and the verifier configuration.
 *
 * @generated from message numinance.ports.verifier.v1.RunRequest
 */
export type RunRequest = Message<"numinance.ports.verifier.v1.RunRequest"> & {
  /**
   * The candidate tree to check, read-only; required.
   *
   * @generated from field: numinance.types.v1.Reference candidate_ref = 1;
   */
  candidateRef?: Reference | undefined;

  /**
   * The verifier configuration the LanguageToolchain or ArchitecturePack binding resolved; required, and the only configuration the checks honour.
   *
   * @generated from field: numinance.types.v1.Reference config_ref = 2;
   */
  configRef?: Reference | undefined;
};

/**
 * Describes the message numinance.ports.verifier.v1.RunRequest.
 * Use `create(RunRequestSchema)` to create a new message.
 */
export const RunRequestSchema: GenMessage<RunRequest> = /*@__PURE__*/
  messageDesc(file_numinance_ports_verifier_v1_verifier, 0);

/**
 * RunResponse holds the findings: the findings of one run.
 *
 * @generated from message numinance.ports.verifier.v1.RunResponse
 */
export type RunResponse = Message<"numinance.ports.verifier.v1.RunResponse"> & {
  /**
   * Unique by fingerprint and ordered by severity, most severe first. Findings of one fingerprint are merged into one item before counting. The run's total is the sum of the summary counts; items holds every finding when the total is at most 1024, else the 1024 most severe, so len(items) is min(total, 1024).
   *
   * @generated from field: repeated numinance.ports.verifier.v1.Finding items = 1;
   */
  items: Finding[];

  /**
   * Counts of every finding of the run after merging by fingerprint; required, also when there are none.
   *
   * @generated from field: numinance.ports.verifier.v1.FindingsSummary summary = 2;
   */
  summary?: FindingsSummary | undefined;
};

/**
 * Describes the message numinance.ports.verifier.v1.RunResponse.
 * Use `create(RunResponseSchema)` to create a new message.
 */
export const RunResponseSchema: GenMessage<RunResponse> = /*@__PURE__*/
  messageDesc(file_numinance_ports_verifier_v1_verifier, 1);

/**
 * Finding is one violation a check reported.
 *
 * @generated from message numinance.ports.verifier.v1.Finding
 */
export type Finding = Message<"numinance.ports.verifier.v1.Finding"> & {
  /**
   * Required: the rule that produced the finding, matching ^[A-Za-z0-9][A-Za-z0-9._:/-]{0,255}$; an ArchitecturePack binds a convention to it.
   *
   * @generated from field: string rule_id = 1;
   */
  ruleId: string;

  /**
   * Required: the severity of the finding; what it blocks is policy.
   *
   * @generated from field: numinance.types.v1.FindingSeverity severity = 2;
   */
  severity: FindingSeverity;

  /**
   * Where in the candidate the finding is; unset for a finding about the candidate as a whole.
   *
   * @generated from field: numinance.ports.verifier.v1.Location location = 3;
   */
  location?: Location | undefined;

  /**
   * Required: what the check reported, 1 to 1024 bytes of printable characters, U+0009 and U+000A; untrusted. The provider replaces any other character with U+FFFD and shortens a longer report at a character boundary; the full tool output belongs in evidence, not here.
   *
   * @generated from field: string message = 4;
   */
  message: string;

  /**
   * Required: a stable identity of the finding across runs of the same check on related candidates, 1 to 256 bytes of printable ASCII without U+0020; the verification context uses it to compare runs, never to suppress a finding.
   *
   * @generated from field: string fingerprint = 5;
   */
  fingerprint: string;
};

/**
 * Describes the message numinance.ports.verifier.v1.Finding.
 * Use `create(FindingSchema)` to create a new message.
 */
export const FindingSchema: GenMessage<Finding> = /*@__PURE__*/
  messageDesc(file_numinance_ports_verifier_v1_verifier, 2);

/**
 * Location is a position in the candidate tree.
 *
 * @generated from message numinance.ports.verifier.v1.Location
 */
export type Location = Message<"numinance.ports.verifier.v1.Location"> & {
  /**
   * Required: a path relative to the candidate root, '/'-separated, printable, with no leading '/', no '\' and no empty, '.' or '..' segment.
   *
   * @generated from field: string path = 1;
   */
  path: string;

  /**
   * First line, 1-based; 0 when the finding is about the whole file.
   *
   * @generated from field: uint32 start_line = 2;
   */
  startLine: number;

  /**
   * Last line, at least start_line; 0 exactly when start_line is 0.
   *
   * @generated from field: uint32 end_line = 3;
   */
  endLine: number;
};

/**
 * Describes the message numinance.ports.verifier.v1.Location.
 * Use `create(LocationSchema)` to create a new message.
 */
export const LocationSchema: GenMessage<Location> = /*@__PURE__*/
  messageDesc(file_numinance_ports_verifier_v1_verifier, 3);

/**
 * FindingsSummary counts the findings of one run by severity.
 *
 * @generated from message numinance.ports.verifier.v1.FindingsSummary
 */
export type FindingsSummary = Message<"numinance.ports.verifier.v1.FindingsSummary"> & {
  /**
   * One entry per severity with at least one finding, unique by severity; a severity with none has no entry. Each count is at least the number of listed items of that severity, and equals it for every severity above the least severe one listed; the number of items equals min(sum of counts, 1024); the host rejects a response that breaks any of these three rules.
   *
   * @generated from field: repeated numinance.ports.verifier.v1.SeverityCount counts = 1;
   */
  counts: SeverityCount[];
};

/**
 * Describes the message numinance.ports.verifier.v1.FindingsSummary.
 * Use `create(FindingsSummarySchema)` to create a new message.
 */
export const FindingsSummarySchema: GenMessage<FindingsSummary> = /*@__PURE__*/
  messageDesc(file_numinance_ports_verifier_v1_verifier, 4);

/**
 * SeverityCount is the number of findings of one severity.
 *
 * @generated from message numinance.ports.verifier.v1.SeverityCount
 */
export type SeverityCount = Message<"numinance.ports.verifier.v1.SeverityCount"> & {
  /**
   * Required: the severity counted.
   *
   * @generated from field: numinance.types.v1.FindingSeverity severity = 1;
   */
  severity: FindingSeverity;

  /**
   * Number of findings of that severity, at least 1 and at most 2^53-1.
   *
   * @generated from field: uint64 count = 2;
   */
  count: bigint;
};

/**
 * Describes the message numinance.ports.verifier.v1.SeverityCount.
 * Use `create(SeverityCountSchema)` to create a new message.
 */
export const SeverityCountSchema: GenMessage<SeverityCount> = /*@__PURE__*/
  messageDesc(file_numinance_ports_verifier_v1_verifier, 5);

/**
 * VerifierReport is the schema of the VerifierReport evidence payload: the payload is a google.protobuf.Struct whose keys are the field names of this message, as protojson writes them with proto names (exit_code, not exitCode), and whose values follow the protojson mapping (a uint32 is a JSON number). It is a receipt of what the tool said, never the findings, at most 16 KiB serialised. The message names the keys; it is never a request or a response of the port.
 *
 * @generated from message numinance.ports.verifier.v1.VerifierReport
 */
export type VerifierReport = Message<"numinance.ports.verifier.v1.VerifierReport"> & {
  /**
   * Required: the check the config named, 1 to 128 bytes matching ^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$.
   *
   * @generated from field: string check = 1;
   */
  check: string;

  /**
   * Required: the exit status of the tool; negative when a signal ended it.
   *
   * @generated from field: int32 exit_code = 2;
   */
  exitCode: number;

  /**
   * Required: the size in bytes of the raw tool output the provider read.
   *
   * @generated from field: uint32 output_bytes = 3;
   */
  outputBytes: number;

  /**
   * Required: "sha256:" and the 64 lowercase hex digits of the digest of the raw tool output, so the evidence names what the tool said without storing it.
   *
   * @generated from field: string output_sha256 = 4;
   */
  outputSha256: string;

  /**
   * Required: the number of findings after merging by fingerprint, the sum of the summary counts.
   *
   * @generated from field: uint32 findings = 5;
   */
  findings: number;

  /**
   * Required: true when a recorded output stood in for the tool.
   *
   * @generated from field: bool replayed = 6;
   */
  replayed: boolean;

  /**
   * The digest of the command the provider ran, "sha256:" and 64 lowercase hex digits: the sha256 of the argument vector, each argument followed by U+0000, with every path of the provider's private working directory written as a fixed placeholder (<config>, <candidate>, <output>), so one command on two candidates has one digest and a replay states the digest of the command it stands in for. Unset for a check that runs no command.
   *
   * @generated from field: optional string command_sha256 = 7;
   */
  commandSha256?: string | undefined;

  /**
   * The number of tests the tool's own report counts as passed, a flaky test that passed on a retry included. Unset for a check that runs no tests; a reader never takes an unset count as zero.
   *
   * @generated from field: optional uint32 tests_passed = 8;
   */
  testsPassed?: number | undefined;

  /**
   * The number of tests the tool's own report counts as failed. Unset for a check that runs no tests.
   *
   * @generated from field: optional uint32 tests_failed = 9;
   */
  testsFailed?: number | undefined;

  /**
   * The screenshots the tool captured, in the order of its report, at most 32: each artifact_ref is "screenshot/" and the path of the image relative to the tool's output directory, artifact_type is "image-png", and sha256 is the digest of the image bytes. The plugin protocol v1 has no upload, so a reference names what was captured; the image is retrievable only once a store holds an artifact with that digest, and a reader never takes the reference as proof that it does.
   *
   * @generated from field: repeated numinance.types.v1.Reference screenshots = 10;
   */
  screenshots: Reference[];

  /**
   * The remote test machine the template ran on, the machine id of RemoteTarget; unset for a check that ran locally.
   *
   * @generated from field: optional string remote_machine = 11;
   */
  remoteMachine?: string | undefined;

  /**
   * The full commit id whose tree was synced to the remote machine and tested; unset for a check that ran locally.
   *
   * @generated from field: optional string synced_commit = 12;
   */
  syncedCommit?: string | undefined;

  /**
   * A fixed token naming the risk the run leaves, such as "candidate-code-on-remote-machine" when agent-written tests executed on a remote test machine; unset when there is none to state.
   *
   * @generated from field: optional string residual_risk = 13;
   */
  residualRisk?: string | undefined;
};

/**
 * Describes the message numinance.ports.verifier.v1.VerifierReport.
 * Use `create(VerifierReportSchema)` to create a new message.
 */
export const VerifierReportSchema: GenMessage<VerifierReport> = /*@__PURE__*/
  messageDesc(file_numinance_ports_verifier_v1_verifier, 6);

/**
 * CommandConfig is the schema of the config_ref content of a command verifier (since 1.4.0): protojson with proto names, at most 64 KiB, unknown keys refused. It is never a request or a response of the port. The binding writes it; the template comes from signed or owner-approved configuration and the arguments are data.
 *
 * @generated from message numinance.ports.verifier.v1.CommandConfig
 */
export type CommandConfig = Message<"numinance.ports.verifier.v1.CommandConfig"> & {
  /**
   * Required: the check the config names, 1 to 128 bytes matching ^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$; it is the check key of the VerifierReport and the prefix of every rule id the check reports.
   *
   * @generated from field: string check = 1;
   */
  check: string;

  /**
   * Required: the fixed command.
   *
   * @generated from field: numinance.ports.verifier.v1.CommandTemplate template = 2;
   */
  template?: CommandTemplate | undefined;

  /**
   * The values of the template's slots, at most one entry per slot; a slot with no entry contributes no argument. A value is data: it is validated against its slot's type and becomes exactly one argument, never parsed by a shell.
   *
   * @generated from field: repeated numinance.ports.verifier.v1.SlotValue arguments = 3;
   */
  arguments: SlotValue[];

  /**
   * The optional mapping from changed files to the tests to run; it fills the slot it names.
   *
   * @generated from field: numinance.ports.verifier.v1.TestSelection test_selection = 4;
   */
  testSelection?: TestSelection | undefined;

  /**
   * Set for the remote-command verifier only: the machine the template runs on.
   *
   * @generated from field: numinance.ports.verifier.v1.RemoteTarget remote = 5;
   */
  remote?: RemoteTarget | undefined;
};

/**
 * Describes the message numinance.ports.verifier.v1.CommandConfig.
 * Use `create(CommandConfigSchema)` to create a new message.
 */
export const CommandConfigSchema: GenMessage<CommandConfig> = /*@__PURE__*/
  messageDesc(file_numinance_ports_verifier_v1_verifier, 7);

/**
 * CommandTemplate is one fixed command: the program and its argument array, never a shell string.
 *
 * @generated from message numinance.ports.verifier.v1.CommandTemplate
 */
export type CommandTemplate = Message<"numinance.ports.verifier.v1.CommandTemplate"> & {
  /**
   * Required: the bare name of the executable, matching ^[A-Za-z0-9][A-Za-z0-9._+-]{0,127}$, found in the tool directories of the provider's launch configuration; never a path and never a shell.
   *
   * @generated from field: string program = 1;
   */
  program: string;

  /**
   * The argument array after the program, at most 256 elements, in order.
   *
   * @generated from field: repeated numinance.ports.verifier.v1.TemplateArgument args = 2;
   */
  args: TemplateArgument[];

  /**
   * The names of the environment variables passed from the provider's launch environment, at most 64, each matching ^[A-Z_][A-Z0-9_]{0,127}$; a name of the loader (LD_*, DYLD_*), PATH, HOME, a shell start file or one that names a secret, token, password, key or agent socket is refused. Nothing of the candidate sets a value.
   *
   * @generated from field: repeated string env_allow = 3;
   */
  envAllow: string[];

  /**
   * The typed slots the args refer to, at most 32, unique by name.
   *
   * @generated from field: repeated numinance.ports.verifier.v1.Slot slots = 4;
   */
  slots: Slot[];

  /**
   * The working directory relative to the candidate root, '/'-separated, with no leading '/', no '\' and no empty, '.' or '..' segment; empty is the root.
   *
   * @generated from field: string working_dir = 5;
   */
  workingDir: string;

  /**
   * Required: the bound of the run, 1 to 3600 seconds; at the bound the run ends FAILED (TIMEOUT).
   *
   * @generated from field: uint32 timeout_seconds = 6;
   */
  timeoutSeconds: number;

  /**
   * Required: how the provider reads what the command reports.
   *
   * @generated from field: numinance.ports.verifier.v1.OutputShape output = 7;
   */
  output: OutputShape;

  /**
   * True when the command executes candidate code (tests, build scripts); it then runs only in the nested sandbox of this port, or remotely.
   *
   * @generated from field: bool runs_candidate_code = 8;
   */
  runsCandidateCode: boolean;

  /**
   * The literal arguments of this template the owner names as destructive steps (a database reset), at most 16. A literal the provider recognises as destructive and that is not named here is refused, and no slot value may equal or contain one.
   *
   * @generated from field: repeated string destructive_steps = 9;
   */
  destructiveSteps: string[];
};

/**
 * Describes the message numinance.ports.verifier.v1.CommandTemplate.
 * Use `create(CommandTemplateSchema)` to create a new message.
 */
export const CommandTemplateSchema: GenMessage<CommandTemplate> = /*@__PURE__*/
  messageDesc(file_numinance_ports_verifier_v1_verifier, 8);

/**
 * TemplateArgument is one element of the argument array.
 *
 * @generated from message numinance.ports.verifier.v1.TemplateArgument
 */
export type TemplateArgument = Message<"numinance.ports.verifier.v1.TemplateArgument"> & {
  /**
   * What the element is.
   *
   * @generated from oneof numinance.ports.verifier.v1.TemplateArgument.kind
   */
  kind: {
    /**
     * A fixed argument, 1 to 1024 bytes of printable characters.
     *
     * @generated from field: string literal = 1;
     */
    value: string;
    case: "literal";
  } | {
    /**
     * The name of a slot of the template; it expands to the slot's values, each one argument, in order.
     *
     * @generated from field: string slot = 2;
     */
    value: string;
    case: "slot";
  } | {
    /**
     * The path of the report file the provider reads for a JUNIT_XML output, in its private output directory (the <output> placeholder of command_sha256); true is the only value.
     *
     * @generated from field: bool output_path = 3;
     */
    value: boolean;
    case: "outputPath";
  } | { case: undefined; value?: undefined };
};

/**
 * Describes the message numinance.ports.verifier.v1.TemplateArgument.
 * Use `create(TemplateArgumentSchema)` to create a new message.
 */
export const TemplateArgumentSchema: GenMessage<TemplateArgument> = /*@__PURE__*/
  messageDesc(file_numinance_ports_verifier_v1_verifier, 9);

/**
 * Slot is one typed hole of a template.
 *
 * @generated from message numinance.ports.verifier.v1.Slot
 */
export type Slot = Message<"numinance.ports.verifier.v1.Slot"> & {
  /**
   * Required: matching ^[a-z][a-z0-9_]{0,63}$, unique in the template.
   *
   * @generated from field: string name = 1;
   */
  name: string;

  /**
   * Required: what a value may be.
   *
   * @generated from field: numinance.ports.verifier.v1.SlotType type = 2;
   */
  type: SlotType;

  /**
   * For an ENUM slot, the values allowed, 1 to 64 of 1 to 128 printable bytes, none destructive; empty for any other type.
   *
   * @generated from field: repeated string allowed = 3;
   */
  allowed: string[];

  /**
   * The most values the slot takes, 1 to 256.
   *
   * @generated from field: uint32 max_values = 4;
   */
  maxValues: number;
};

/**
 * Describes the message numinance.ports.verifier.v1.Slot.
 * Use `create(SlotSchema)` to create a new message.
 */
export const SlotSchema: GenMessage<Slot> = /*@__PURE__*/
  messageDesc(file_numinance_ports_verifier_v1_verifier, 10);

/**
 * SlotValue is the values of one slot.
 *
 * @generated from message numinance.ports.verifier.v1.SlotValue
 */
export type SlotValue = Message<"numinance.ports.verifier.v1.SlotValue"> & {
  /**
   * Required: the slot's name.
   *
   * @generated from field: string name = 1;
   */
  name: string;

  /**
   * The values, at most the slot's max_values, each validated against the slot's type.
   *
   * @generated from field: repeated string values = 2;
   */
  values: string[];
};

/**
 * Describes the message numinance.ports.verifier.v1.SlotValue.
 * Use `create(SlotValueSchema)` to create a new message.
 */
export const SlotValueSchema: GenMessage<SlotValue> = /*@__PURE__*/
  messageDesc(file_numinance_ports_verifier_v1_verifier, 11);

/**
 * TestSelection maps the files a candidate changes to the tests to run. The selected tests are the union of the tests of every rule one of whose prefixes a changed path starts with. When a changed path matches no rule, or nothing is selected, the slot stays empty and the template runs its full suite: a selection never skips a test it cannot map.
 *
 * @generated from message numinance.ports.verifier.v1.TestSelection
 */
export type TestSelection = Message<"numinance.ports.verifier.v1.TestSelection"> & {
  /**
   * Required: the TEST_ID or PATH slot the selection fills; the slot takes no SlotValue of its own.
   *
   * @generated from field: string slot = 1;
   */
  slot: string;

  /**
   * The rules, at most 1024.
   *
   * @generated from field: repeated numinance.ports.verifier.v1.TestSelectionRule rules = 2;
   */
  rules: TestSelectionRule[];

  /**
   * The paths the candidate changes, at most 20000, as the verification context reads them from the candidate artifact (never from an author's account of the change); the binding writes them.
   *
   * @generated from field: repeated string changed_paths = 3;
   */
  changedPaths: string[];
};

/**
 * Describes the message numinance.ports.verifier.v1.TestSelection.
 * Use `create(TestSelectionSchema)` to create a new message.
 */
export const TestSelectionSchema: GenMessage<TestSelection> = /*@__PURE__*/
  messageDesc(file_numinance_ports_verifier_v1_verifier, 12);

/**
 * TestSelectionRule is one mapping from changed paths to tests.
 *
 * @generated from message numinance.ports.verifier.v1.TestSelectionRule
 */
export type TestSelectionRule = Message<"numinance.ports.verifier.v1.TestSelectionRule"> & {
  /**
   * Required: 1 to 64 path prefixes relative to the candidate root; a prefix ending in '/' is a directory, else an exact file.
   *
   * @generated from field: repeated string path_prefixes = 1;
   */
  pathPrefixes: string[];

  /**
   * Required: 1 to 256 tests, each a valid value of the slot the selection fills.
   *
   * @generated from field: repeated string tests = 2;
   */
  tests: string[];
};

/**
 * Describes the message numinance.ports.verifier.v1.TestSelectionRule.
 * Use `create(TestSelectionRuleSchema)` to create a new message.
 */
export const TestSelectionRuleSchema: GenMessage<TestSelectionRule> = /*@__PURE__*/
  messageDesc(file_numinance_ports_verifier_v1_verifier, 13);

/**
 * RemoteTarget names the remote test machine of a remote-command verifier.
 *
 * @generated from message numinance.ports.verifier.v1.RemoteTarget
 */
export type RemoteTarget = Message<"numinance.ports.verifier.v1.RemoteTarget"> & {
  /**
   * Required: the machine id, matching ^[a-z][a-z0-9-]{0,62}$; it must be the machine the provider was launched for, and it names the credential intent verifier.remote.<machine>.
   *
   * @generated from field: string machine = 1;
   */
  machine: string;
};

/**
 * Describes the message numinance.ports.verifier.v1.RemoteTarget.
 * Use `create(RemoteTargetSchema)` to create a new message.
 */
export const RemoteTargetSchema: GenMessage<RemoteTarget> = /*@__PURE__*/
  messageDesc(file_numinance_ports_verifier_v1_verifier, 14);

/**
 * SlotType is the closed set of what a slot value may be. Every value is since 1.4.0. No value may start with '-', so no value is read as an option.
 *
 * @generated from enum numinance.ports.verifier.v1.SlotType
 */
export enum SlotType {
  /**
   * SLOT_TYPE_UNSPECIFIED is the zero value; it is refused.
   *
   * @generated from enum value: SLOT_TYPE_UNSPECIFIED = 0;
   */
  UNSPECIFIED = 0,

  /**
   * SLOT_TYPE_PATH is a path relative to the candidate root, '/'-separated, printable, with no leading '/', no '\' and no empty, '.' or '..' segment.
   *
   * @generated from enum value: SLOT_TYPE_PATH = 1;
   */
  PATH = 1,

  /**
   * SLOT_TYPE_TEST_ID is a test identifier matching ^[A-Za-z0-9_][A-Za-z0-9_.:/\[\]=,+-]{0,511}$.
   *
   * @generated from enum value: SLOT_TYPE_TEST_ID = 2;
   */
  TEST_ID = 2,

  /**
   * SLOT_TYPE_ENUM is one of the slot's allowed values.
   *
   * @generated from enum value: SLOT_TYPE_ENUM = 3;
   */
  ENUM = 3,
}

/**
 * Describes the enum numinance.ports.verifier.v1.SlotType.
 */
export const SlotTypeSchema: GenEnum<SlotType> = /*@__PURE__*/
  enumDesc(file_numinance_ports_verifier_v1_verifier, 0);

/**
 * OutputShape is the closed set of how a command reports. Every value is since 1.4.0.
 *
 * @generated from enum numinance.ports.verifier.v1.OutputShape
 */
export enum OutputShape {
  /**
   * OUTPUT_SHAPE_UNSPECIFIED is the zero value; it is refused.
   *
   * @generated from enum value: OUTPUT_SHAPE_UNSPECIFIED = 0;
   */
  UNSPECIFIED = 0,

  /**
   * OUTPUT_SHAPE_EXIT_CODE: exit 0 is no finding; any other exit is one finding of the check; a signal is a crash (FAILED).
   *
   * @generated from enum value: OUTPUT_SHAPE_EXIT_CODE = 1;
   */
  EXIT_CODE = 1,

  /**
   * OUTPUT_SHAPE_JUNIT_XML: a JUnit XML report, at the output_path argument or on standard output; each failed or errored test case is one finding. A DOCTYPE, an entity or a report that does not parse is FAILED.
   *
   * @generated from enum value: OUTPUT_SHAPE_JUNIT_XML = 2;
   */
  JUNIT_XML = 2,
}

/**
 * Describes the enum numinance.ports.verifier.v1.OutputShape.
 */
export const OutputShapeSchema: GenEnum<OutputShape> = /*@__PURE__*/
  enumDesc(file_numinance_ports_verifier_v1_verifier, 1);

/**
 * VerifierService is the verifier port a verifier provider serves.
 *
 * @generated from service numinance.ports.verifier.v1.VerifierService
 */
export const VerifierService: GenService<{
  /**
   * Run runs the verifier's checks, as config_ref configures them, on the candidate of candidate_ref and returns the findings. LOW, not READ: it executes the checks, and through them candidate code such as tests, inside the verifier's own disposable sandbox with default-deny egress; it changes nothing outside that sandbox and the candidate is read-only. Idempotent, and the manifest declares IDEMPOTENCY_NATURAL: a replay has no effect outside the sandbox, though a flaky check may report other findings, so the host never returns a stored result for a new Run and the verification context records each run. No dry run: running the checks is the only way to learn the findings, and a dry run would be the run itself.
   *
   * @generated from rpc numinance.ports.verifier.v1.VerifierService.Run
   */
  run: {
    methodKind: "unary";
    input: typeof RunRequestSchema;
    output: typeof RunResponseSchema;
  },
}> = /*@__PURE__*/
  serviceDesc(file_numinance_ports_verifier_v1_verifier, 0);

