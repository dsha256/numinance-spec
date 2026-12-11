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

// Code generated by protoc-gen-go. DO NOT EDIT.
// versions:
// 	protoc-gen-go v1.36.12
// 	protoc        (unknown)
// source: numinance/ports/verifier/v1/verifier.proto

package verifierv1

import (
	_ "github.com/numinance/numinance-spec/sdk/go/gen/numinance/annotations/v1"
	v1 "github.com/numinance/numinance-spec/sdk/go/gen/numinance/types/v1"
	protoreflect "google.golang.org/protobuf/reflect/protoreflect"
	protoimpl "google.golang.org/protobuf/runtime/protoimpl"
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

// SlotType is the closed set of what a slot value may be. Every value is since 1.4.0. No value may start with '-', so no value is read as an option.
type SlotType int32

const (
	// SLOT_TYPE_UNSPECIFIED is the zero value; it is refused.
	SlotType_SLOT_TYPE_UNSPECIFIED SlotType = 0
	// SLOT_TYPE_PATH is a path relative to the candidate root, '/'-separated, printable, with no leading '/', no '\' and no empty, '.' or '..' segment.
	SlotType_SLOT_TYPE_PATH SlotType = 1
	// SLOT_TYPE_TEST_ID is a test identifier matching ^[A-Za-z0-9_][A-Za-z0-9_.:/\[\]=,+-]{0,511}$.
	SlotType_SLOT_TYPE_TEST_ID SlotType = 2
	// SLOT_TYPE_ENUM is one of the slot's allowed values.
	SlotType_SLOT_TYPE_ENUM SlotType = 3
)

// Enum value maps for SlotType.
var (
	SlotType_name = map[int32]string{
		0: "SLOT_TYPE_UNSPECIFIED",
		1: "SLOT_TYPE_PATH",
		2: "SLOT_TYPE_TEST_ID",
		3: "SLOT_TYPE_ENUM",
	}
	SlotType_value = map[string]int32{
		"SLOT_TYPE_UNSPECIFIED": 0,
		"SLOT_TYPE_PATH":        1,
		"SLOT_TYPE_TEST_ID":     2,
		"SLOT_TYPE_ENUM":        3,
	}
)

func (x SlotType) Enum() *SlotType {
	p := new(SlotType)
	*p = x
	return p
}

func (x SlotType) String() string {
	return protoimpl.X.EnumStringOf(x.Descriptor(), protoreflect.EnumNumber(x))
}

func (SlotType) Descriptor() protoreflect.EnumDescriptor {
	return file_numinance_ports_verifier_v1_verifier_proto_enumTypes[0].Descriptor()
}

func (SlotType) Type() protoreflect.EnumType {
	return &file_numinance_ports_verifier_v1_verifier_proto_enumTypes[0]
}

func (x SlotType) Number() protoreflect.EnumNumber {
	return protoreflect.EnumNumber(x)
}

// Deprecated: Use SlotType.Descriptor instead.
func (SlotType) EnumDescriptor() ([]byte, []int) {
	return file_numinance_ports_verifier_v1_verifier_proto_rawDescGZIP(), []int{0}
}

// OutputShape is the closed set of how a command reports. Every value is since 1.4.0.
type OutputShape int32

const (
	// OUTPUT_SHAPE_UNSPECIFIED is the zero value; it is refused.
	OutputShape_OUTPUT_SHAPE_UNSPECIFIED OutputShape = 0
	// OUTPUT_SHAPE_EXIT_CODE: exit 0 is no finding; any other exit is one finding of the check; a signal is a crash (FAILED).
	OutputShape_OUTPUT_SHAPE_EXIT_CODE OutputShape = 1
	// OUTPUT_SHAPE_JUNIT_XML: a JUnit XML report, at the output_path argument or on standard output; each failed or errored test case is one finding. A DOCTYPE, an entity or a report that does not parse is FAILED.
	OutputShape_OUTPUT_SHAPE_JUNIT_XML OutputShape = 2
)

// Enum value maps for OutputShape.
var (
	OutputShape_name = map[int32]string{
		0: "OUTPUT_SHAPE_UNSPECIFIED",
		1: "OUTPUT_SHAPE_EXIT_CODE",
		2: "OUTPUT_SHAPE_JUNIT_XML",
	}
	OutputShape_value = map[string]int32{
		"OUTPUT_SHAPE_UNSPECIFIED": 0,
		"OUTPUT_SHAPE_EXIT_CODE":   1,
		"OUTPUT_SHAPE_JUNIT_XML":   2,
	}
)

func (x OutputShape) Enum() *OutputShape {
	p := new(OutputShape)
	*p = x
	return p
}

func (x OutputShape) String() string {
	return protoimpl.X.EnumStringOf(x.Descriptor(), protoreflect.EnumNumber(x))
}

func (OutputShape) Descriptor() protoreflect.EnumDescriptor {
	return file_numinance_ports_verifier_v1_verifier_proto_enumTypes[1].Descriptor()
}

func (OutputShape) Type() protoreflect.EnumType {
	return &file_numinance_ports_verifier_v1_verifier_proto_enumTypes[1]
}

func (x OutputShape) Number() protoreflect.EnumNumber {
	return protoreflect.EnumNumber(x)
}

// Deprecated: Use OutputShape.Descriptor instead.
func (OutputShape) EnumDescriptor() ([]byte, []int) {
	return file_numinance_ports_verifier_v1_verifier_proto_rawDescGZIP(), []int{1}
}

// RunRequest names the candidate and the verifier configuration.
type RunRequest struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// The candidate tree to check, read-only; required.
	CandidateRef *v1.Reference `protobuf:"bytes,1,opt,name=candidate_ref,json=candidateRef,proto3" json:"candidate_ref,omitempty"`
	// The verifier configuration the LanguageToolchain or ArchitecturePack binding resolved; required, and the only configuration the checks honour.
	ConfigRef     *v1.Reference `protobuf:"bytes,2,opt,name=config_ref,json=configRef,proto3" json:"config_ref,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *RunRequest) Reset() {
	*x = RunRequest{}
	mi := &file_numinance_ports_verifier_v1_verifier_proto_msgTypes[0]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *RunRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*RunRequest) ProtoMessage() {}

func (x *RunRequest) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_verifier_v1_verifier_proto_msgTypes[0]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use RunRequest.ProtoReflect.Descriptor instead.
func (*RunRequest) Descriptor() ([]byte, []int) {
	return file_numinance_ports_verifier_v1_verifier_proto_rawDescGZIP(), []int{0}
}

func (x *RunRequest) GetCandidateRef() *v1.Reference {
	if x != nil {
		return x.CandidateRef
	}
	return nil
}

func (x *RunRequest) GetConfigRef() *v1.Reference {
	if x != nil {
		return x.ConfigRef
	}
	return nil
}

// RunResponse holds the findings: the findings of one run.
type RunResponse struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// Unique by fingerprint and ordered by severity, most severe first. Findings of one fingerprint are merged into one item before counting. The run's total is the sum of the summary counts; items holds every finding when the total is at most 1024, else the 1024 most severe, so len(items) is min(total, 1024).
	Items []*Finding `protobuf:"bytes,1,rep,name=items,proto3" json:"items,omitempty"`
	// Counts of every finding of the run after merging by fingerprint; required, also when there are none.
	Summary       *FindingsSummary `protobuf:"bytes,2,opt,name=summary,proto3" json:"summary,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *RunResponse) Reset() {
	*x = RunResponse{}
	mi := &file_numinance_ports_verifier_v1_verifier_proto_msgTypes[1]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *RunResponse) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*RunResponse) ProtoMessage() {}

func (x *RunResponse) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_verifier_v1_verifier_proto_msgTypes[1]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use RunResponse.ProtoReflect.Descriptor instead.
func (*RunResponse) Descriptor() ([]byte, []int) {
	return file_numinance_ports_verifier_v1_verifier_proto_rawDescGZIP(), []int{1}
}

func (x *RunResponse) GetItems() []*Finding {
	if x != nil {
		return x.Items
	}
	return nil
}

func (x *RunResponse) GetSummary() *FindingsSummary {
	if x != nil {
		return x.Summary
	}
	return nil
}

// Finding is one violation a check reported.
type Finding struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// Required: the rule that produced the finding, matching ^[A-Za-z0-9][A-Za-z0-9._:/-]{0,255}$; an ArchitecturePack binds a convention to it.
	RuleId string `protobuf:"bytes,1,opt,name=rule_id,json=ruleId,proto3" json:"rule_id,omitempty"`
	// Required: the severity of the finding; what it blocks is policy.
	Severity v1.FindingSeverity `protobuf:"varint,2,opt,name=severity,proto3,enum=numinance.types.v1.FindingSeverity" json:"severity,omitempty"`
	// Where in the candidate the finding is; unset for a finding about the candidate as a whole.
	Location *Location `protobuf:"bytes,3,opt,name=location,proto3" json:"location,omitempty"`
	// Required: what the check reported, 1 to 1024 bytes of printable characters, U+0009 and U+000A; untrusted. The provider replaces any other character with U+FFFD and shortens a longer report at a character boundary; the full tool output belongs in evidence, not here.
	Message string `protobuf:"bytes,4,opt,name=message,proto3" json:"message,omitempty"`
	// Required: a stable identity of the finding across runs of the same check on related candidates, 1 to 256 bytes of printable ASCII without U+0020; the verification context uses it to compare runs, never to suppress a finding.
	Fingerprint   string `protobuf:"bytes,5,opt,name=fingerprint,proto3" json:"fingerprint,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *Finding) Reset() {
	*x = Finding{}
	mi := &file_numinance_ports_verifier_v1_verifier_proto_msgTypes[2]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *Finding) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*Finding) ProtoMessage() {}

func (x *Finding) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_verifier_v1_verifier_proto_msgTypes[2]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use Finding.ProtoReflect.Descriptor instead.
func (*Finding) Descriptor() ([]byte, []int) {
	return file_numinance_ports_verifier_v1_verifier_proto_rawDescGZIP(), []int{2}
}

func (x *Finding) GetRuleId() string {
	if x != nil {
		return x.RuleId
	}
	return ""
}

func (x *Finding) GetSeverity() v1.FindingSeverity {
	if x != nil {
		return x.Severity
	}
	return v1.FindingSeverity(0)
}

func (x *Finding) GetLocation() *Location {
	if x != nil {
		return x.Location
	}
	return nil
}

func (x *Finding) GetMessage() string {
	if x != nil {
		return x.Message
	}
	return ""
}

func (x *Finding) GetFingerprint() string {
	if x != nil {
		return x.Fingerprint
	}
	return ""
}

// Location is a position in the candidate tree.
type Location struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// Required: a path relative to the candidate root, '/'-separated, printable, with no leading '/', no '\' and no empty, '.' or '..' segment.
	Path string `protobuf:"bytes,1,opt,name=path,proto3" json:"path,omitempty"`
	// First line, 1-based; 0 when the finding is about the whole file.
	StartLine uint32 `protobuf:"varint,2,opt,name=start_line,json=startLine,proto3" json:"start_line,omitempty"`
	// Last line, at least start_line; 0 exactly when start_line is 0.
	EndLine       uint32 `protobuf:"varint,3,opt,name=end_line,json=endLine,proto3" json:"end_line,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *Location) Reset() {
	*x = Location{}
	mi := &file_numinance_ports_verifier_v1_verifier_proto_msgTypes[3]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *Location) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*Location) ProtoMessage() {}

func (x *Location) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_verifier_v1_verifier_proto_msgTypes[3]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use Location.ProtoReflect.Descriptor instead.
func (*Location) Descriptor() ([]byte, []int) {
	return file_numinance_ports_verifier_v1_verifier_proto_rawDescGZIP(), []int{3}
}

func (x *Location) GetPath() string {
	if x != nil {
		return x.Path
	}
	return ""
}

func (x *Location) GetStartLine() uint32 {
	if x != nil {
		return x.StartLine
	}
	return 0
}

func (x *Location) GetEndLine() uint32 {
	if x != nil {
		return x.EndLine
	}
	return 0
}

// FindingsSummary counts the findings of one run by severity.
type FindingsSummary struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// One entry per severity with at least one finding, unique by severity; a severity with none has no entry. Each count is at least the number of listed items of that severity, and equals it for every severity above the least severe one listed; the number of items equals min(sum of counts, 1024); the host rejects a response that breaks any of these three rules.
	Counts        []*SeverityCount `protobuf:"bytes,1,rep,name=counts,proto3" json:"counts,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *FindingsSummary) Reset() {
	*x = FindingsSummary{}
	mi := &file_numinance_ports_verifier_v1_verifier_proto_msgTypes[4]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *FindingsSummary) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*FindingsSummary) ProtoMessage() {}

func (x *FindingsSummary) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_verifier_v1_verifier_proto_msgTypes[4]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use FindingsSummary.ProtoReflect.Descriptor instead.
func (*FindingsSummary) Descriptor() ([]byte, []int) {
	return file_numinance_ports_verifier_v1_verifier_proto_rawDescGZIP(), []int{4}
}

func (x *FindingsSummary) GetCounts() []*SeverityCount {
	if x != nil {
		return x.Counts
	}
	return nil
}

// SeverityCount is the number of findings of one severity.
type SeverityCount struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// Required: the severity counted.
	Severity v1.FindingSeverity `protobuf:"varint,1,opt,name=severity,proto3,enum=numinance.types.v1.FindingSeverity" json:"severity,omitempty"`
	// Number of findings of that severity, at least 1 and at most 2^53-1.
	Count         uint64 `protobuf:"varint,2,opt,name=count,proto3" json:"count,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *SeverityCount) Reset() {
	*x = SeverityCount{}
	mi := &file_numinance_ports_verifier_v1_verifier_proto_msgTypes[5]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *SeverityCount) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*SeverityCount) ProtoMessage() {}

func (x *SeverityCount) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_verifier_v1_verifier_proto_msgTypes[5]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use SeverityCount.ProtoReflect.Descriptor instead.
func (*SeverityCount) Descriptor() ([]byte, []int) {
	return file_numinance_ports_verifier_v1_verifier_proto_rawDescGZIP(), []int{5}
}

func (x *SeverityCount) GetSeverity() v1.FindingSeverity {
	if x != nil {
		return x.Severity
	}
	return v1.FindingSeverity(0)
}

func (x *SeverityCount) GetCount() uint64 {
	if x != nil {
		return x.Count
	}
	return 0
}

// VerifierReport is the schema of the VerifierReport evidence payload: the payload is a google.protobuf.Struct whose keys are the field names of this message, as protojson writes them with proto names (exit_code, not exitCode), and whose values follow the protojson mapping (a uint32 is a JSON number). It is a receipt of what the tool said, never the findings, at most 16 KiB serialised. The message names the keys; it is never a request or a response of the port.
type VerifierReport struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// Required: the check the config named, 1 to 128 bytes matching ^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$.
	Check string `protobuf:"bytes,1,opt,name=check,proto3" json:"check,omitempty"`
	// Required: the exit status of the tool; negative when a signal ended it.
	ExitCode int32 `protobuf:"varint,2,opt,name=exit_code,json=exitCode,proto3" json:"exit_code,omitempty"`
	// Required: the size in bytes of the raw tool output the provider read.
	OutputBytes uint32 `protobuf:"varint,3,opt,name=output_bytes,json=outputBytes,proto3" json:"output_bytes,omitempty"`
	// Required: "sha256:" and the 64 lowercase hex digits of the digest of the raw tool output, so the evidence names what the tool said without storing it.
	OutputSha256 string `protobuf:"bytes,4,opt,name=output_sha256,json=outputSha256,proto3" json:"output_sha256,omitempty"`
	// Required: the number of findings after merging by fingerprint, the sum of the summary counts.
	Findings uint32 `protobuf:"varint,5,opt,name=findings,proto3" json:"findings,omitempty"`
	// Required: true when a recorded output stood in for the tool.
	Replayed bool `protobuf:"varint,6,opt,name=replayed,proto3" json:"replayed,omitempty"`
	// The digest of the command the provider ran, "sha256:" and 64 lowercase hex digits: the sha256 of the argument vector, each argument followed by U+0000, with every path of the provider's private working directory written as a fixed placeholder (<config>, <candidate>, <output>), so one command on two candidates has one digest and a replay states the digest of the command it stands in for. Unset for a check that runs no command.
	CommandSha256 *string `protobuf:"bytes,7,opt,name=command_sha256,json=commandSha256,proto3,oneof" json:"command_sha256,omitempty"`
	// The number of tests the tool's own report counts as passed, a flaky test that passed on a retry included. Unset for a check that runs no tests; a reader never takes an unset count as zero.
	TestsPassed *uint32 `protobuf:"varint,8,opt,name=tests_passed,json=testsPassed,proto3,oneof" json:"tests_passed,omitempty"`
	// The number of tests the tool's own report counts as failed. Unset for a check that runs no tests.
	TestsFailed *uint32 `protobuf:"varint,9,opt,name=tests_failed,json=testsFailed,proto3,oneof" json:"tests_failed,omitempty"`
	// The screenshots the tool captured, in the order of its report, at most 32: each artifact_ref is "screenshot/" and the path of the image relative to the tool's output directory, artifact_type is "image-png", and sha256 is the digest of the image bytes. The plugin protocol v1 has no upload, so a reference names what was captured; the image is retrievable only once a store holds an artifact with that digest, and a reader never takes the reference as proof that it does.
	Screenshots []*v1.Reference `protobuf:"bytes,10,rep,name=screenshots,proto3" json:"screenshots,omitempty"`
	// The remote test machine the template ran on, the machine id of RemoteTarget; unset for a check that ran locally.
	RemoteMachine *string `protobuf:"bytes,11,opt,name=remote_machine,json=remoteMachine,proto3,oneof" json:"remote_machine,omitempty"`
	// The full commit id whose tree was synced to the remote machine and tested; unset for a check that ran locally.
	SyncedCommit *string `protobuf:"bytes,12,opt,name=synced_commit,json=syncedCommit,proto3,oneof" json:"synced_commit,omitempty"`
	// A fixed token naming the risk the run leaves, such as "candidate-code-on-remote-machine" when agent-written tests executed on a remote test machine; unset when there is none to state.
	ResidualRisk  *string `protobuf:"bytes,13,opt,name=residual_risk,json=residualRisk,proto3,oneof" json:"residual_risk,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *VerifierReport) Reset() {
	*x = VerifierReport{}
	mi := &file_numinance_ports_verifier_v1_verifier_proto_msgTypes[6]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *VerifierReport) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*VerifierReport) ProtoMessage() {}

func (x *VerifierReport) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_verifier_v1_verifier_proto_msgTypes[6]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use VerifierReport.ProtoReflect.Descriptor instead.
func (*VerifierReport) Descriptor() ([]byte, []int) {
	return file_numinance_ports_verifier_v1_verifier_proto_rawDescGZIP(), []int{6}
}

func (x *VerifierReport) GetCheck() string {
	if x != nil {
		return x.Check
	}
	return ""
}

func (x *VerifierReport) GetExitCode() int32 {
	if x != nil {
		return x.ExitCode
	}
	return 0
}

func (x *VerifierReport) GetOutputBytes() uint32 {
	if x != nil {
		return x.OutputBytes
	}
	return 0
}

func (x *VerifierReport) GetOutputSha256() string {
	if x != nil {
		return x.OutputSha256
	}
	return ""
}

func (x *VerifierReport) GetFindings() uint32 {
	if x != nil {
		return x.Findings
	}
	return 0
}

func (x *VerifierReport) GetReplayed() bool {
	if x != nil {
		return x.Replayed
	}
	return false
}

func (x *VerifierReport) GetCommandSha256() string {
	if x != nil && x.CommandSha256 != nil {
		return *x.CommandSha256
	}
	return ""
}

func (x *VerifierReport) GetTestsPassed() uint32 {
	if x != nil && x.TestsPassed != nil {
		return *x.TestsPassed
	}
	return 0
}

func (x *VerifierReport) GetTestsFailed() uint32 {
	if x != nil && x.TestsFailed != nil {
		return *x.TestsFailed
	}
	return 0
}

func (x *VerifierReport) GetScreenshots() []*v1.Reference {
	if x != nil {
		return x.Screenshots
	}
	return nil
}

func (x *VerifierReport) GetRemoteMachine() string {
	if x != nil && x.RemoteMachine != nil {
		return *x.RemoteMachine
	}
	return ""
}

func (x *VerifierReport) GetSyncedCommit() string {
	if x != nil && x.SyncedCommit != nil {
		return *x.SyncedCommit
	}
	return ""
}

func (x *VerifierReport) GetResidualRisk() string {
	if x != nil && x.ResidualRisk != nil {
		return *x.ResidualRisk
	}
	return ""
}

// CommandConfig is the schema of the config_ref content of a command verifier (since 1.4.0): protojson with proto names, at most 64 KiB, unknown keys refused. It is never a request or a response of the port. The binding writes it; the template comes from signed or owner-approved configuration and the arguments are data.
type CommandConfig struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// Required: the check the config names, 1 to 128 bytes matching ^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$; it is the check key of the VerifierReport and the prefix of every rule id the check reports.
	Check string `protobuf:"bytes,1,opt,name=check,proto3" json:"check,omitempty"`
	// Required: the fixed command.
	Template *CommandTemplate `protobuf:"bytes,2,opt,name=template,proto3" json:"template,omitempty"`
	// The values of the template's slots, at most one entry per slot; a slot with no entry contributes no argument. A value is data: it is validated against its slot's type and becomes exactly one argument, never parsed by a shell.
	Arguments []*SlotValue `protobuf:"bytes,3,rep,name=arguments,proto3" json:"arguments,omitempty"`
	// The optional mapping from changed files to the tests to run; it fills the slot it names.
	TestSelection *TestSelection `protobuf:"bytes,4,opt,name=test_selection,json=testSelection,proto3" json:"test_selection,omitempty"`
	// Set for the remote-command verifier only: the machine the template runs on.
	Remote        *RemoteTarget `protobuf:"bytes,5,opt,name=remote,proto3" json:"remote,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *CommandConfig) Reset() {
	*x = CommandConfig{}
	mi := &file_numinance_ports_verifier_v1_verifier_proto_msgTypes[7]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *CommandConfig) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*CommandConfig) ProtoMessage() {}

func (x *CommandConfig) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_verifier_v1_verifier_proto_msgTypes[7]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use CommandConfig.ProtoReflect.Descriptor instead.
func (*CommandConfig) Descriptor() ([]byte, []int) {
	return file_numinance_ports_verifier_v1_verifier_proto_rawDescGZIP(), []int{7}
}

func (x *CommandConfig) GetCheck() string {
	if x != nil {
		return x.Check
	}
	return ""
}

func (x *CommandConfig) GetTemplate() *CommandTemplate {
	if x != nil {
		return x.Template
	}
	return nil
}

func (x *CommandConfig) GetArguments() []*SlotValue {
	if x != nil {
		return x.Arguments
	}
	return nil
}

func (x *CommandConfig) GetTestSelection() *TestSelection {
	if x != nil {
		return x.TestSelection
	}
	return nil
}

func (x *CommandConfig) GetRemote() *RemoteTarget {
	if x != nil {
		return x.Remote
	}
	return nil
}

// CommandTemplate is one fixed command: the program and its argument array, never a shell string.
type CommandTemplate struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// Required: the bare name of the executable, matching ^[A-Za-z0-9][A-Za-z0-9._+-]{0,127}$, found in the tool directories of the provider's launch configuration; never a path and never a shell.
	Program string `protobuf:"bytes,1,opt,name=program,proto3" json:"program,omitempty"`
	// The argument array after the program, at most 256 elements, in order.
	Args []*TemplateArgument `protobuf:"bytes,2,rep,name=args,proto3" json:"args,omitempty"`
	// The names of the environment variables passed from the provider's launch environment, at most 64, each matching ^[A-Z_][A-Z0-9_]{0,127}$; a name of the loader (LD_*, DYLD_*), PATH, HOME, a shell start file or one that names a secret, token, password, key or agent socket is refused. Nothing of the candidate sets a value.
	EnvAllow []string `protobuf:"bytes,3,rep,name=env_allow,json=envAllow,proto3" json:"env_allow,omitempty"`
	// The typed slots the args refer to, at most 32, unique by name.
	Slots []*Slot `protobuf:"bytes,4,rep,name=slots,proto3" json:"slots,omitempty"`
	// The working directory relative to the candidate root, '/'-separated, with no leading '/', no '\' and no empty, '.' or '..' segment; empty is the root.
	WorkingDir string `protobuf:"bytes,5,opt,name=working_dir,json=workingDir,proto3" json:"working_dir,omitempty"`
	// Required: the bound of the run, 1 to 3600 seconds; at the bound the run ends FAILED (TIMEOUT).
	TimeoutSeconds uint32 `protobuf:"varint,6,opt,name=timeout_seconds,json=timeoutSeconds,proto3" json:"timeout_seconds,omitempty"`
	// Required: how the provider reads what the command reports.
	Output OutputShape `protobuf:"varint,7,opt,name=output,proto3,enum=numinance.ports.verifier.v1.OutputShape" json:"output,omitempty"`
	// True when the command executes candidate code (tests, build scripts); it then runs only in the nested sandbox of this port, or remotely.
	RunsCandidateCode bool `protobuf:"varint,8,opt,name=runs_candidate_code,json=runsCandidateCode,proto3" json:"runs_candidate_code,omitempty"`
	// The literal arguments of this template the owner names as destructive steps (a database reset), at most 16. A literal the provider recognises as destructive and that is not named here is refused, and no slot value may equal or contain one.
	DestructiveSteps []string `protobuf:"bytes,9,rep,name=destructive_steps,json=destructiveSteps,proto3" json:"destructive_steps,omitempty"`
	unknownFields    protoimpl.UnknownFields
	sizeCache        protoimpl.SizeCache
}

func (x *CommandTemplate) Reset() {
	*x = CommandTemplate{}
	mi := &file_numinance_ports_verifier_v1_verifier_proto_msgTypes[8]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *CommandTemplate) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*CommandTemplate) ProtoMessage() {}

func (x *CommandTemplate) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_verifier_v1_verifier_proto_msgTypes[8]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use CommandTemplate.ProtoReflect.Descriptor instead.
func (*CommandTemplate) Descriptor() ([]byte, []int) {
	return file_numinance_ports_verifier_v1_verifier_proto_rawDescGZIP(), []int{8}
}

func (x *CommandTemplate) GetProgram() string {
	if x != nil {
		return x.Program
	}
	return ""
}

func (x *CommandTemplate) GetArgs() []*TemplateArgument {
	if x != nil {
		return x.Args
	}
	return nil
}

func (x *CommandTemplate) GetEnvAllow() []string {
	if x != nil {
		return x.EnvAllow
	}
	return nil
}

func (x *CommandTemplate) GetSlots() []*Slot {
	if x != nil {
		return x.Slots
	}
	return nil
}

func (x *CommandTemplate) GetWorkingDir() string {
	if x != nil {
		return x.WorkingDir
	}
	return ""
}

func (x *CommandTemplate) GetTimeoutSeconds() uint32 {
	if x != nil {
		return x.TimeoutSeconds
	}
	return 0
}

func (x *CommandTemplate) GetOutput() OutputShape {
	if x != nil {
		return x.Output
	}
	return OutputShape_OUTPUT_SHAPE_UNSPECIFIED
}

func (x *CommandTemplate) GetRunsCandidateCode() bool {
	if x != nil {
		return x.RunsCandidateCode
	}
	return false
}

func (x *CommandTemplate) GetDestructiveSteps() []string {
	if x != nil {
		return x.DestructiveSteps
	}
	return nil
}

// TemplateArgument is one element of the argument array.
type TemplateArgument struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// What the element is.
	//
	// Types that are valid to be assigned to Kind:
	//
	//	*TemplateArgument_Literal
	//	*TemplateArgument_Slot
	//	*TemplateArgument_OutputPath
	Kind          isTemplateArgument_Kind `protobuf_oneof:"kind"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *TemplateArgument) Reset() {
	*x = TemplateArgument{}
	mi := &file_numinance_ports_verifier_v1_verifier_proto_msgTypes[9]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *TemplateArgument) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*TemplateArgument) ProtoMessage() {}

func (x *TemplateArgument) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_verifier_v1_verifier_proto_msgTypes[9]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use TemplateArgument.ProtoReflect.Descriptor instead.
func (*TemplateArgument) Descriptor() ([]byte, []int) {
	return file_numinance_ports_verifier_v1_verifier_proto_rawDescGZIP(), []int{9}
}

func (x *TemplateArgument) GetKind() isTemplateArgument_Kind {
	if x != nil {
		return x.Kind
	}
	return nil
}

func (x *TemplateArgument) GetLiteral() string {
	if x != nil {
		if x, ok := x.Kind.(*TemplateArgument_Literal); ok {
			return x.Literal
		}
	}
	return ""
}

func (x *TemplateArgument) GetSlot() string {
	if x != nil {
		if x, ok := x.Kind.(*TemplateArgument_Slot); ok {
			return x.Slot
		}
	}
	return ""
}

func (x *TemplateArgument) GetOutputPath() bool {
	if x != nil {
		if x, ok := x.Kind.(*TemplateArgument_OutputPath); ok {
			return x.OutputPath
		}
	}
	return false
}

type isTemplateArgument_Kind interface {
	isTemplateArgument_Kind()
}

type TemplateArgument_Literal struct {
	// A fixed argument, 1 to 1024 bytes of printable characters.
	Literal string `protobuf:"bytes,1,opt,name=literal,proto3,oneof"`
}

type TemplateArgument_Slot struct {
	// The name of a slot of the template; it expands to the slot's values, each one argument, in order.
	Slot string `protobuf:"bytes,2,opt,name=slot,proto3,oneof"`
}

type TemplateArgument_OutputPath struct {
	// The path of the report file the provider reads for a JUNIT_XML output, in its private output directory (the <output> placeholder of command_sha256); true is the only value.
	OutputPath bool `protobuf:"varint,3,opt,name=output_path,json=outputPath,proto3,oneof"`
}

func (*TemplateArgument_Literal) isTemplateArgument_Kind() {}

func (*TemplateArgument_Slot) isTemplateArgument_Kind() {}

func (*TemplateArgument_OutputPath) isTemplateArgument_Kind() {}

// Slot is one typed hole of a template.
type Slot struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// Required: matching ^[a-z][a-z0-9_]{0,63}$, unique in the template.
	Name string `protobuf:"bytes,1,opt,name=name,proto3" json:"name,omitempty"`
	// Required: what a value may be.
	Type SlotType `protobuf:"varint,2,opt,name=type,proto3,enum=numinance.ports.verifier.v1.SlotType" json:"type,omitempty"`
	// For an ENUM slot, the values allowed, 1 to 64 of 1 to 128 printable bytes, none destructive; empty for any other type.
	Allowed []string `protobuf:"bytes,3,rep,name=allowed,proto3" json:"allowed,omitempty"`
	// The most values the slot takes, 1 to 256.
	MaxValues     uint32 `protobuf:"varint,4,opt,name=max_values,json=maxValues,proto3" json:"max_values,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *Slot) Reset() {
	*x = Slot{}
	mi := &file_numinance_ports_verifier_v1_verifier_proto_msgTypes[10]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *Slot) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*Slot) ProtoMessage() {}

func (x *Slot) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_verifier_v1_verifier_proto_msgTypes[10]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use Slot.ProtoReflect.Descriptor instead.
func (*Slot) Descriptor() ([]byte, []int) {
	return file_numinance_ports_verifier_v1_verifier_proto_rawDescGZIP(), []int{10}
}

func (x *Slot) GetName() string {
	if x != nil {
		return x.Name
	}
	return ""
}

func (x *Slot) GetType() SlotType {
	if x != nil {
		return x.Type
	}
	return SlotType_SLOT_TYPE_UNSPECIFIED
}

func (x *Slot) GetAllowed() []string {
	if x != nil {
		return x.Allowed
	}
	return nil
}

func (x *Slot) GetMaxValues() uint32 {
	if x != nil {
		return x.MaxValues
	}
	return 0
}

// SlotValue is the values of one slot.
type SlotValue struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// Required: the slot's name.
	Name string `protobuf:"bytes,1,opt,name=name,proto3" json:"name,omitempty"`
	// The values, at most the slot's max_values, each validated against the slot's type.
	Values        []string `protobuf:"bytes,2,rep,name=values,proto3" json:"values,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *SlotValue) Reset() {
	*x = SlotValue{}
	mi := &file_numinance_ports_verifier_v1_verifier_proto_msgTypes[11]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *SlotValue) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*SlotValue) ProtoMessage() {}

func (x *SlotValue) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_verifier_v1_verifier_proto_msgTypes[11]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use SlotValue.ProtoReflect.Descriptor instead.
func (*SlotValue) Descriptor() ([]byte, []int) {
	return file_numinance_ports_verifier_v1_verifier_proto_rawDescGZIP(), []int{11}
}

func (x *SlotValue) GetName() string {
	if x != nil {
		return x.Name
	}
	return ""
}

func (x *SlotValue) GetValues() []string {
	if x != nil {
		return x.Values
	}
	return nil
}

// TestSelection maps the files a candidate changes to the tests to run. The selected tests are the union of the tests of every rule one of whose prefixes a changed path starts with. When a changed path matches no rule, or nothing is selected, the slot stays empty and the template runs its full suite: a selection never skips a test it cannot map.
type TestSelection struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// Required: the TEST_ID or PATH slot the selection fills; the slot takes no SlotValue of its own.
	Slot string `protobuf:"bytes,1,opt,name=slot,proto3" json:"slot,omitempty"`
	// The rules, at most 1024.
	Rules []*TestSelectionRule `protobuf:"bytes,2,rep,name=rules,proto3" json:"rules,omitempty"`
	// The paths the candidate changes, at most 20000, as the verification context reads them from the candidate artifact (never from an author's account of the change); the binding writes them.
	ChangedPaths  []string `protobuf:"bytes,3,rep,name=changed_paths,json=changedPaths,proto3" json:"changed_paths,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *TestSelection) Reset() {
	*x = TestSelection{}
	mi := &file_numinance_ports_verifier_v1_verifier_proto_msgTypes[12]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *TestSelection) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*TestSelection) ProtoMessage() {}

func (x *TestSelection) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_verifier_v1_verifier_proto_msgTypes[12]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use TestSelection.ProtoReflect.Descriptor instead.
func (*TestSelection) Descriptor() ([]byte, []int) {
	return file_numinance_ports_verifier_v1_verifier_proto_rawDescGZIP(), []int{12}
}

func (x *TestSelection) GetSlot() string {
	if x != nil {
		return x.Slot
	}
	return ""
}

func (x *TestSelection) GetRules() []*TestSelectionRule {
	if x != nil {
		return x.Rules
	}
	return nil
}

func (x *TestSelection) GetChangedPaths() []string {
	if x != nil {
		return x.ChangedPaths
	}
	return nil
}

// TestSelectionRule is one mapping from changed paths to tests.
type TestSelectionRule struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// Required: 1 to 64 path prefixes relative to the candidate root; a prefix ending in '/' is a directory, else an exact file.
	PathPrefixes []string `protobuf:"bytes,1,rep,name=path_prefixes,json=pathPrefixes,proto3" json:"path_prefixes,omitempty"`
	// Required: 1 to 256 tests, each a valid value of the slot the selection fills.
	Tests         []string `protobuf:"bytes,2,rep,name=tests,proto3" json:"tests,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *TestSelectionRule) Reset() {
	*x = TestSelectionRule{}
	mi := &file_numinance_ports_verifier_v1_verifier_proto_msgTypes[13]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *TestSelectionRule) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*TestSelectionRule) ProtoMessage() {}

func (x *TestSelectionRule) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_verifier_v1_verifier_proto_msgTypes[13]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use TestSelectionRule.ProtoReflect.Descriptor instead.
func (*TestSelectionRule) Descriptor() ([]byte, []int) {
	return file_numinance_ports_verifier_v1_verifier_proto_rawDescGZIP(), []int{13}
}

func (x *TestSelectionRule) GetPathPrefixes() []string {
	if x != nil {
		return x.PathPrefixes
	}
	return nil
}

func (x *TestSelectionRule) GetTests() []string {
	if x != nil {
		return x.Tests
	}
	return nil
}

// RemoteTarget names the remote test machine of a remote-command verifier.
type RemoteTarget struct {
	state protoimpl.MessageState `protogen:"open.v1"`
	// Required: the machine id, matching ^[a-z][a-z0-9-]{0,62}$; it must be the machine the provider was launched for, and it names the credential intent verifier.remote.<machine>.
	Machine       string `protobuf:"bytes,1,opt,name=machine,proto3" json:"machine,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *RemoteTarget) Reset() {
	*x = RemoteTarget{}
	mi := &file_numinance_ports_verifier_v1_verifier_proto_msgTypes[14]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *RemoteTarget) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*RemoteTarget) ProtoMessage() {}

func (x *RemoteTarget) ProtoReflect() protoreflect.Message {
	mi := &file_numinance_ports_verifier_v1_verifier_proto_msgTypes[14]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use RemoteTarget.ProtoReflect.Descriptor instead.
func (*RemoteTarget) Descriptor() ([]byte, []int) {
	return file_numinance_ports_verifier_v1_verifier_proto_rawDescGZIP(), []int{14}
}

func (x *RemoteTarget) GetMachine() string {
	if x != nil {
		return x.Machine
	}
	return ""
}

var File_numinance_ports_verifier_v1_verifier_proto protoreflect.FileDescriptor

const file_numinance_ports_verifier_v1_verifier_proto_rawDesc = "" +
	"\n" +
	"*numinance/ports/verifier/v1/verifier.proto\x12\x1bnuminance.ports.verifier.v1\x1a*numinance/annotations/v1/annotations.proto\x1a\x1enuminance/types/v1/types.proto\"\xa8\x01\n" +
	"\n" +
	"RunRequest\x12O\n" +
	"\rcandidate_ref\x18\x01 \x01(\v2\x1d.numinance.types.v1.ReferenceB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\fcandidateRef\x12I\n" +
	"\n" +
	"config_ref\x18\x02 \x01(\v2\x1d.numinance.types.v1.ReferenceB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\tconfigRef\"\xab\x01\n" +
	"\vRunResponse\x12G\n" +
	"\x05items\x18\x01 \x03(\v2$.numinance.ports.verifier.v1.FindingB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\x05items\x12S\n" +
	"\asummary\x18\x02 \x01(\v2,.numinance.ports.verifier.v1.FindingsSummaryB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\asummary\"\xa3\x02\n" +
	"\aFinding\x12$\n" +
	"\arule_id\x18\x01 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\x06ruleId\x12L\n" +
	"\bseverity\x18\x02 \x01(\x0e2#.numinance.types.v1.FindingSeverityB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\bseverity\x12N\n" +
	"\blocation\x18\x03 \x01(\v2%.numinance.ports.verifier.v1.LocationB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\blocation\x12%\n" +
	"\amessage\x18\x04 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\amessage\x12-\n" +
	"\vfingerprint\x18\x05 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\vfingerprint\"\x7f\n" +
	"\bLocation\x12\x1f\n" +
	"\x04path\x18\x01 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\x04path\x12*\n" +
	"\n" +
	"start_line\x18\x02 \x01(\rB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\tstartLine\x12&\n" +
	"\bend_line\x18\x03 \x01(\rB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\aendLine\"b\n" +
	"\x0fFindingsSummary\x12O\n" +
	"\x06counts\x18\x01 \x03(\v2*.numinance.ports.verifier.v1.SeverityCountB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\x06counts\"\x80\x01\n" +
	"\rSeverityCount\x12L\n" +
	"\bseverity\x18\x01 \x01(\x0e2#.numinance.types.v1.FindingSeverityB\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\bseverity\x12!\n" +
	"\x05count\x18\x02 \x01(\x04B\v\x92\xb5\x18\a\n" +
	"\x051.0.0R\x05count\"\x95\x06\n" +
	"\x0eVerifierReport\x12!\n" +
	"\x05check\x18\x01 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\x05check\x12(\n" +
	"\texit_code\x18\x02 \x01(\x05B\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\bexitCode\x12.\n" +
	"\foutput_bytes\x18\x03 \x01(\rB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\voutputBytes\x120\n" +
	"\routput_sha256\x18\x04 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\foutputSha256\x12'\n" +
	"\bfindings\x18\x05 \x01(\rB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\bfindings\x12'\n" +
	"\breplayed\x18\x06 \x01(\bB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\breplayed\x127\n" +
	"\x0ecommand_sha256\x18\a \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.3.0H\x00R\rcommandSha256\x88\x01\x01\x123\n" +
	"\ftests_passed\x18\b \x01(\rB\v\x92\xb5\x18\a\n" +
	"\x051.3.0H\x01R\vtestsPassed\x88\x01\x01\x123\n" +
	"\ftests_failed\x18\t \x01(\rB\v\x92\xb5\x18\a\n" +
	"\x051.3.0H\x02R\vtestsFailed\x88\x01\x01\x12L\n" +
	"\vscreenshots\x18\n" +
	" \x03(\v2\x1d.numinance.types.v1.ReferenceB\v\x92\xb5\x18\a\n" +
	"\x051.3.0R\vscreenshots\x127\n" +
	"\x0eremote_machine\x18\v \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.4.0H\x03R\rremoteMachine\x88\x01\x01\x125\n" +
	"\rsynced_commit\x18\f \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.4.0H\x04R\fsyncedCommit\x88\x01\x01\x125\n" +
	"\rresidual_risk\x18\r \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.4.0H\x05R\fresidualRisk\x88\x01\x01B\x11\n" +
	"\x0f_command_sha256B\x0f\n" +
	"\r_tests_passedB\x0f\n" +
	"\r_tests_failedB\x11\n" +
	"\x0f_remote_machineB\x10\n" +
	"\x0e_synced_commitB\x10\n" +
	"\x0e_residual_risk\"\x8c\x03\n" +
	"\rCommandConfig\x12!\n" +
	"\x05check\x18\x01 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.4.0R\x05check\x12U\n" +
	"\btemplate\x18\x02 \x01(\v2,.numinance.ports.verifier.v1.CommandTemplateB\v\x92\xb5\x18\a\n" +
	"\x051.4.0R\btemplate\x12Q\n" +
	"\targuments\x18\x03 \x03(\v2&.numinance.ports.verifier.v1.SlotValueB\v\x92\xb5\x18\a\n" +
	"\x051.4.0R\targuments\x12^\n" +
	"\x0etest_selection\x18\x04 \x01(\v2*.numinance.ports.verifier.v1.TestSelectionB\v\x92\xb5\x18\a\n" +
	"\x051.4.0R\rtestSelection\x12N\n" +
	"\x06remote\x18\x05 \x01(\v2).numinance.ports.verifier.v1.RemoteTargetB\v\x92\xb5\x18\a\n" +
	"\x051.4.0R\x06remote\"\xa2\x04\n" +
	"\x0fCommandTemplate\x12%\n" +
	"\aprogram\x18\x01 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.4.0R\aprogram\x12N\n" +
	"\x04args\x18\x02 \x03(\v2-.numinance.ports.verifier.v1.TemplateArgumentB\v\x92\xb5\x18\a\n" +
	"\x051.4.0R\x04args\x12(\n" +
	"\tenv_allow\x18\x03 \x03(\tB\v\x92\xb5\x18\a\n" +
	"\x051.4.0R\benvAllow\x12D\n" +
	"\x05slots\x18\x04 \x03(\v2!.numinance.ports.verifier.v1.SlotB\v\x92\xb5\x18\a\n" +
	"\x051.4.0R\x05slots\x12,\n" +
	"\vworking_dir\x18\x05 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.4.0R\n" +
	"workingDir\x124\n" +
	"\x0ftimeout_seconds\x18\x06 \x01(\rB\v\x92\xb5\x18\a\n" +
	"\x051.4.0R\x0etimeoutSeconds\x12M\n" +
	"\x06output\x18\a \x01(\x0e2(.numinance.ports.verifier.v1.OutputShapeB\v\x92\xb5\x18\a\n" +
	"\x051.4.0R\x06output\x12;\n" +
	"\x13runs_candidate_code\x18\b \x01(\bB\v\x92\xb5\x18\a\n" +
	"\x051.4.0R\x11runsCandidateCode\x128\n" +
	"\x11destructive_steps\x18\t \x03(\tB\v\x92\xb5\x18\a\n" +
	"\x051.4.0R\x10destructiveSteps\"\x96\x01\n" +
	"\x10TemplateArgument\x12'\n" +
	"\aliteral\x18\x01 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.4.0H\x00R\aliteral\x12!\n" +
	"\x04slot\x18\x02 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.4.0H\x00R\x04slot\x12.\n" +
	"\voutput_path\x18\x03 \x01(\bB\v\x92\xb5\x18\a\n" +
	"\x051.4.0H\x00R\n" +
	"outputPathB\x06\n" +
	"\x04kind\"\xc2\x01\n" +
	"\x04Slot\x12\x1f\n" +
	"\x04name\x18\x01 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.4.0R\x04name\x12F\n" +
	"\x04type\x18\x02 \x01(\x0e2%.numinance.ports.verifier.v1.SlotTypeB\v\x92\xb5\x18\a\n" +
	"\x051.4.0R\x04type\x12%\n" +
	"\aallowed\x18\x03 \x03(\tB\v\x92\xb5\x18\a\n" +
	"\x051.4.0R\aallowed\x12*\n" +
	"\n" +
	"max_values\x18\x04 \x01(\rB\v\x92\xb5\x18\a\n" +
	"\x051.4.0R\tmaxValues\"Q\n" +
	"\tSlotValue\x12\x1f\n" +
	"\x04name\x18\x01 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.4.0R\x04name\x12#\n" +
	"\x06values\x18\x02 \x03(\tB\v\x92\xb5\x18\a\n" +
	"\x051.4.0R\x06values\"\xb5\x01\n" +
	"\rTestSelection\x12\x1f\n" +
	"\x04slot\x18\x01 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.4.0R\x04slot\x12Q\n" +
	"\x05rules\x18\x02 \x03(\v2..numinance.ports.verifier.v1.TestSelectionRuleB\v\x92\xb5\x18\a\n" +
	"\x051.4.0R\x05rules\x120\n" +
	"\rchanged_paths\x18\x03 \x03(\tB\v\x92\xb5\x18\a\n" +
	"\x051.4.0R\fchangedPaths\"h\n" +
	"\x11TestSelectionRule\x120\n" +
	"\rpath_prefixes\x18\x01 \x03(\tB\v\x92\xb5\x18\a\n" +
	"\x051.4.0R\fpathPrefixes\x12!\n" +
	"\x05tests\x18\x02 \x03(\tB\v\x92\xb5\x18\a\n" +
	"\x051.4.0R\x05tests\"5\n" +
	"\fRemoteTarget\x12%\n" +
	"\amachine\x18\x01 \x01(\tB\v\x92\xb5\x18\a\n" +
	"\x051.4.0R\amachine*d\n" +
	"\bSlotType\x12\x19\n" +
	"\x15SLOT_TYPE_UNSPECIFIED\x10\x00\x12\x12\n" +
	"\x0eSLOT_TYPE_PATH\x10\x01\x12\x15\n" +
	"\x11SLOT_TYPE_TEST_ID\x10\x02\x12\x12\n" +
	"\x0eSLOT_TYPE_ENUM\x10\x03*c\n" +
	"\vOutputShape\x12\x1c\n" +
	"\x18OUTPUT_SHAPE_UNSPECIFIED\x10\x00\x12\x1a\n" +
	"\x16OUTPUT_SHAPE_EXIT_CODE\x10\x01\x12\x1a\n" +
	"\x16OUTPUT_SHAPE_JUNIT_XML\x10\x022\xd4\x01\n" +
	"\x0fVerifierService\x12\xc0\x01\n" +
	"\x03Run\x12'.numinance.ports.verifier.v1.RunRequest\x1a(.numinance.ports.verifier.v1.RunResponse\"f\x8a\xb5\x18b\b\x02\x10\x02\x18\x012\x0eVerifierReportB\x051.0.0JCRuns one verifier's checks on a candidate and returns its findings.B\x96\x02\n" +
	"\x1fcom.numinance.ports.verifier.v1B\rVerifierProtoP\x01ZUgithub.com/numinance/numinance-spec/sdk/go/gen/numinance/ports/verifier/v1;verifierv1\xa2\x02\x03NPV\xaa\x02\x1bNuminance.Ports.Verifier.V1\xca\x02\x1bNuminance\\Ports\\Verifier\\V1\xe2\x02'Numinance\\Ports\\Verifier\\V1\\GPBMetadata\xea\x02\x1eNuminance::Ports::Verifier::V1b\x06proto3"

var (
	file_numinance_ports_verifier_v1_verifier_proto_rawDescOnce sync.Once
	file_numinance_ports_verifier_v1_verifier_proto_rawDescData []byte
)

func file_numinance_ports_verifier_v1_verifier_proto_rawDescGZIP() []byte {
	file_numinance_ports_verifier_v1_verifier_proto_rawDescOnce.Do(func() {
		file_numinance_ports_verifier_v1_verifier_proto_rawDescData = protoimpl.X.CompressGZIP(unsafe.Slice(unsafe.StringData(file_numinance_ports_verifier_v1_verifier_proto_rawDesc), len(file_numinance_ports_verifier_v1_verifier_proto_rawDesc)))
	})
	return file_numinance_ports_verifier_v1_verifier_proto_rawDescData
}

var file_numinance_ports_verifier_v1_verifier_proto_enumTypes = make([]protoimpl.EnumInfo, 2)
var file_numinance_ports_verifier_v1_verifier_proto_msgTypes = make([]protoimpl.MessageInfo, 15)
var file_numinance_ports_verifier_v1_verifier_proto_goTypes = []any{
	(SlotType)(0),             // 0: numinance.ports.verifier.v1.SlotType
	(OutputShape)(0),          // 1: numinance.ports.verifier.v1.OutputShape
	(*RunRequest)(nil),        // 2: numinance.ports.verifier.v1.RunRequest
	(*RunResponse)(nil),       // 3: numinance.ports.verifier.v1.RunResponse
	(*Finding)(nil),           // 4: numinance.ports.verifier.v1.Finding
	(*Location)(nil),          // 5: numinance.ports.verifier.v1.Location
	(*FindingsSummary)(nil),   // 6: numinance.ports.verifier.v1.FindingsSummary
	(*SeverityCount)(nil),     // 7: numinance.ports.verifier.v1.SeverityCount
	(*VerifierReport)(nil),    // 8: numinance.ports.verifier.v1.VerifierReport
	(*CommandConfig)(nil),     // 9: numinance.ports.verifier.v1.CommandConfig
	(*CommandTemplate)(nil),   // 10: numinance.ports.verifier.v1.CommandTemplate
	(*TemplateArgument)(nil),  // 11: numinance.ports.verifier.v1.TemplateArgument
	(*Slot)(nil),              // 12: numinance.ports.verifier.v1.Slot
	(*SlotValue)(nil),         // 13: numinance.ports.verifier.v1.SlotValue
	(*TestSelection)(nil),     // 14: numinance.ports.verifier.v1.TestSelection
	(*TestSelectionRule)(nil), // 15: numinance.ports.verifier.v1.TestSelectionRule
	(*RemoteTarget)(nil),      // 16: numinance.ports.verifier.v1.RemoteTarget
	(*v1.Reference)(nil),      // 17: numinance.types.v1.Reference
	(v1.FindingSeverity)(0),   // 18: numinance.types.v1.FindingSeverity
}
var file_numinance_ports_verifier_v1_verifier_proto_depIdxs = []int32{
	17, // 0: numinance.ports.verifier.v1.RunRequest.candidate_ref:type_name -> numinance.types.v1.Reference
	17, // 1: numinance.ports.verifier.v1.RunRequest.config_ref:type_name -> numinance.types.v1.Reference
	4,  // 2: numinance.ports.verifier.v1.RunResponse.items:type_name -> numinance.ports.verifier.v1.Finding
	6,  // 3: numinance.ports.verifier.v1.RunResponse.summary:type_name -> numinance.ports.verifier.v1.FindingsSummary
	18, // 4: numinance.ports.verifier.v1.Finding.severity:type_name -> numinance.types.v1.FindingSeverity
	5,  // 5: numinance.ports.verifier.v1.Finding.location:type_name -> numinance.ports.verifier.v1.Location
	7,  // 6: numinance.ports.verifier.v1.FindingsSummary.counts:type_name -> numinance.ports.verifier.v1.SeverityCount
	18, // 7: numinance.ports.verifier.v1.SeverityCount.severity:type_name -> numinance.types.v1.FindingSeverity
	17, // 8: numinance.ports.verifier.v1.VerifierReport.screenshots:type_name -> numinance.types.v1.Reference
	10, // 9: numinance.ports.verifier.v1.CommandConfig.template:type_name -> numinance.ports.verifier.v1.CommandTemplate
	13, // 10: numinance.ports.verifier.v1.CommandConfig.arguments:type_name -> numinance.ports.verifier.v1.SlotValue
	14, // 11: numinance.ports.verifier.v1.CommandConfig.test_selection:type_name -> numinance.ports.verifier.v1.TestSelection
	16, // 12: numinance.ports.verifier.v1.CommandConfig.remote:type_name -> numinance.ports.verifier.v1.RemoteTarget
	11, // 13: numinance.ports.verifier.v1.CommandTemplate.args:type_name -> numinance.ports.verifier.v1.TemplateArgument
	12, // 14: numinance.ports.verifier.v1.CommandTemplate.slots:type_name -> numinance.ports.verifier.v1.Slot
	1,  // 15: numinance.ports.verifier.v1.CommandTemplate.output:type_name -> numinance.ports.verifier.v1.OutputShape
	0,  // 16: numinance.ports.verifier.v1.Slot.type:type_name -> numinance.ports.verifier.v1.SlotType
	15, // 17: numinance.ports.verifier.v1.TestSelection.rules:type_name -> numinance.ports.verifier.v1.TestSelectionRule
	2,  // 18: numinance.ports.verifier.v1.VerifierService.Run:input_type -> numinance.ports.verifier.v1.RunRequest
	3,  // 19: numinance.ports.verifier.v1.VerifierService.Run:output_type -> numinance.ports.verifier.v1.RunResponse
	19, // [19:20] is the sub-list for method output_type
	18, // [18:19] is the sub-list for method input_type
	18, // [18:18] is the sub-list for extension type_name
	18, // [18:18] is the sub-list for extension extendee
	0,  // [0:18] is the sub-list for field type_name
}

func init() { file_numinance_ports_verifier_v1_verifier_proto_init() }
func file_numinance_ports_verifier_v1_verifier_proto_init() {
	if File_numinance_ports_verifier_v1_verifier_proto != nil {
		return
	}
	file_numinance_ports_verifier_v1_verifier_proto_msgTypes[6].OneofWrappers = []any{}
	file_numinance_ports_verifier_v1_verifier_proto_msgTypes[9].OneofWrappers = []any{
		(*TemplateArgument_Literal)(nil),
		(*TemplateArgument_Slot)(nil),
		(*TemplateArgument_OutputPath)(nil),
	}
	type x struct{}
	out := protoimpl.TypeBuilder{
		File: protoimpl.DescBuilder{
			GoPackagePath: reflect.TypeOf(x{}).PkgPath(),
			RawDescriptor: unsafe.Slice(unsafe.StringData(file_numinance_ports_verifier_v1_verifier_proto_rawDesc), len(file_numinance_ports_verifier_v1_verifier_proto_rawDesc)),
			NumEnums:      2,
			NumMessages:   15,
			NumExtensions: 0,
			NumServices:   1,
		},
		GoTypes:           file_numinance_ports_verifier_v1_verifier_proto_goTypes,
		DependencyIndexes: file_numinance_ports_verifier_v1_verifier_proto_depIdxs,
		EnumInfos:         file_numinance_ports_verifier_v1_verifier_proto_enumTypes,
		MessageInfos:      file_numinance_ports_verifier_v1_verifier_proto_msgTypes,
	}.Build()
	File_numinance_ports_verifier_v1_verifier_proto = out.File
	file_numinance_ports_verifier_v1_verifier_proto_goTypes = nil
	file_numinance_ports_verifier_v1_verifier_proto_depIdxs = nil
}
