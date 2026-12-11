// Package provider is the verifier provider for UI verification: a capability provider of numinance.ports.verifier.v1 that
// runs Playwright Test on a candidate and reports failed tests, flaky tests, run errors and the annotations that switch a test
// off, with a receipt naming the command, the test counts and the screenshots. It is written against the public SDK only. What it
// reads (the config, the candidate archive, the report, the screenshots) is untrusted: size-limited, validated and
// timeout-bound before use, and what it reports is a claim the verification context checks again.
package provider

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/anypb"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/structpb"

	annotationsv1 "github.com/numinance/numinance-spec/sdk/go/gen/numinance/annotations/v1"
	pluginv1 "github.com/numinance/numinance-spec/sdk/go/gen/numinance/plugin/v1"
	verifierv1 "github.com/numinance/numinance-spec/sdk/go/gen/numinance/ports/verifier/v1"
	typesv1 "github.com/numinance/numinance-spec/sdk/go/gen/numinance/types/v1"
	"github.com/numinance/numinance-spec/sdk/go/plugin"
)

// SpecVersion is the spec version the provider was built against: 1.3.0 adds the receipt keys it writes.
const SpecVersion = "1.3.0"

const (
	// PluginID is the extension id of the provider that runs Playwright.
	PluginID = "dev.numinance.verifier-playwright"
	// ReplayPluginID is the extension id of the replaying build: the same provider over recorded Playwright output.
	ReplayPluginID = "dev.numinance.verifier-playwright-replay"
	// RecordType is the evidence record type the port declares for Run.
	RecordType = "VerifierReport"
	// Capability is the capability name of the one verb.
	Capability = "verifier.run"
	portName   = "numinance.ports.verifier.v1"
	typePrefix = "type.googleapis.com/"
	runMethod  = "/numinance.ports.verifier.v1.VerifierService/Run"
	// receiptMinor is the spec minor from which a host knows the receipt keys command_sha256, tests_passed, tests_failed and
	// screenshots; a provider sends them to an older host never.
	receiptMinor = 3
)

var digestRe = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

// Server is the PluginService of the provider.
type Server struct {
	pluginv1.UnimplementedPluginServiceServer
	runner   Runner
	host     Host
	manifest *pluginv1.Manifest
	stop     func()

	mu       sync.Mutex
	hostSpec string
}

// New returns the server. id is PluginID or ReplayPluginID, digest the content digest the manifest declares (main passes the
// digest of its own executable), runner runs the check, host reaches the HostService of the launch, and stop ends the process
// after Shutdown.
func New(id, digest string, runner Runner, host Host, stop func()) *Server {
	ref := func(key string) *typesv1.Reference {
		sum := sha256.Sum256([]byte("verifier-playwright:" + key))
		return &typesv1.Reference{ArtifactRef: key, Sha256: &typesv1.Digest{Value: "sha256:" + hex.EncodeToString(sum[:])}, ArtifactType: "sample"}
	}
	return &Server{runner: runner, host: host, stop: stop, manifest: &pluginv1.Manifest{
		PluginId: id, Version: "1.0.0", Digest: &typesv1.Digest{Value: digest}, SignerIdentity: "https://numinance.dev/official|verifier-playwright",
		Kind: pluginv1.ExtensionClass_EXTENSION_CLASS_CAPABILITY_PROVIDER, Ports: []string{portName},
		Capabilities: []*pluginv1.CapabilityDescriptor{{
			Name: Capability, RiskFloor: annotationsv1.RiskClass_RISK_CLASS_LOW, SideEffect: pluginv1.SideEffect_SIDE_EFFECT_WRITE,
			Idempotency: pluginv1.Idempotency_IDEMPOTENCY_NATURAL, EnvironmentScope: []string{"dev", "staging", "prod"},
			EvidenceDeclared: []string{RecordType}, ConformanceSuite: "conformance/verifier/v1/basic",
			LlmDescription: "Runs the Playwright UI tests of a candidate and returns its findings.", Timeout: durationpb.New(maxTimeout + 60_000_000_000),
		}},
		SbomRef: ref("sbom/verifier-playwright"), ProvenanceRef: ref("provenance/verifier-playwright"),
	}}
}

// ExecutableDigest returns "sha256:" plus the hex digest of the running executable.
func ExecutableDigest() (string, error) {
	path, err := os.Executable()
	if err != nil {
		return "", err
	}
	b, err := os.ReadFile(path) //nolint:gosec // the path of the running executable
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(b)
	return "sha256:" + hex.EncodeToString(sum[:]), nil
}

// Register registers the PluginService on g.
func (s *Server) Register(g *grpc.Server) { pluginv1.RegisterPluginServiceServer(g, s) }

// Handshake implements PluginService. It keeps the host's spec version: the receipt keys of 1.3.0 go only to a host that knows them.
func (s *Server) Handshake(_ context.Context, req *pluginv1.HandshakeRequest) (*pluginv1.HandshakeResponse, error) {
	for _, v := range req.GetProtocolVersions() {
		if v == plugin.AppProtocolVersion {
			s.mu.Lock()
			s.hostSpec = req.GetSpecVersion()
			s.mu.Unlock()
			return &pluginv1.HandshakeResponse{ProtocolVersion: plugin.AppProtocolVersion, SpecVersion: SpecVersion}, nil
		}
	}
	return nil, status.Error(codes.FailedPrecondition, "no common protocol version")
}

// GetManifest implements PluginService.
func (s *Server) GetManifest(context.Context, *pluginv1.GetManifestRequest) (*pluginv1.GetManifestResponse, error) {
	return &pluginv1.GetManifestResponse{Manifest: s.manifest}, nil
}

// GetDescriptors implements PluginService: the verifier port file and every file it imports.
func (s *Server) GetDescriptors(context.Context, *pluginv1.GetDescriptorsRequest) (*pluginv1.GetDescriptorsResponse, error) {
	set, err := plugin.DescriptorSet(verifierv1.File_numinance_ports_verifier_v1_verifier_proto)
	if err != nil {
		return nil, status.Error(codes.Internal, "descriptors")
	}
	return &pluginv1.GetDescriptorsResponse{DescriptorSet: set}, nil
}

// Health implements PluginService.
func (s *Server) Health(context.Context, *pluginv1.HealthRequest) (*pluginv1.HealthResponse, error) {
	return &pluginv1.HealthResponse{Status: pluginv1.HealthStatus_HEALTH_STATUS_SERVING}, nil
}

// Shutdown implements PluginService: it answers, then stops the process.
func (s *Server) Shutdown(context.Context, *pluginv1.ShutdownRequest) (*pluginv1.ShutdownResponse, error) {
	if s.stop != nil {
		go s.stop()
	}
	return &pluginv1.ShutdownResponse{}, nil
}

// Invoke implements PluginService: one terminal message per call, SUCCEEDED with the findings or FAILED with one reason.
func (s *Server) Invoke(call *pluginv1.InvokeRequest, stream grpc.ServerStreamingServer[pluginv1.InvokeResponse]) error {
	env := call.GetEnvelope()
	inv := env.GetContext().GetInvocationId()
	if inv == "" || env.GetContext().GetPolicyDecisionId() == "" {
		return status.Error(codes.InvalidArgument, "no host-assigned context")
	}
	if env.GetMethod() != runMethod {
		return status.Error(codes.Unimplemented, "method")
	}
	var req verifierv1.RunRequest
	if env.GetRequest().GetTypeUrl() != typePrefix+string(req.ProtoReflect().Descriptor().FullName()) || proto.Unmarshal(env.GetRequest().GetValue(), &req) != nil || len(req.ProtoReflect().GetUnknown()) > 0 {
		return stream.Send(failed(pluginv1.Reason_REASON_INVALID_ARGUMENT))
	}
	resp, evidence, err := s.Run(stream.Context(), inv, &req)
	var res *pluginv1.ActionResult
	var failure *CallError
	switch {
	case err == nil:
		packed, merr := anypb.New(resp)
		if merr != nil {
			return status.Error(codes.Internal, "marshal")
		}
		res = &pluginv1.ActionResult{Status: pluginv1.InvokeStatus_INVOKE_STATUS_SUCCEEDED, Result: packed, EvidenceIds: evidence}
	case errors.As(err, &failure):
		res = failed(failure.Reason).GetResult()
	default:
		return err
	}
	return stream.Send(&pluginv1.InvokeResponse{Result: res})
}

// CallError is a call that ends FAILED with one reason of the closed vocabulary.
type CallError struct{ Reason pluginv1.Reason }

// Error implements error.
func (e *CallError) Error() string { return "the call failed: " + e.Reason.String() }

func fail(r pluginv1.Reason) error { return &CallError{Reason: r} }

func failed(r pluginv1.Reason) *pluginv1.InvokeResponse {
	return &pluginv1.InvokeResponse{Result: &pluginv1.ActionResult{Status: pluginv1.InvokeStatus_INVOKE_STATUS_FAILED, Diagnostics: []*pluginv1.Diagnostic{{Reason: r, Severity: pluginv1.Severity_SEVERITY_ERROR}}}}
}

func validRef(r *typesv1.Reference) bool {
	return r != nil && r.GetArtifactRef() != "" && len(r.GetArtifactRef()) <= 1024 && digestRe.MatchString(r.GetSha256().GetValue())
}

// Run is one Run: it resolves the config, runs Playwright, parses the report and builds the response and the ids of the
// evidence it emitted. A failure is a *CallError.
func (s *Server) Run(ctx context.Context, inv string, req *verifierv1.RunRequest) (*verifierv1.RunResponse, []string, error) {
	if !validRef(req.GetCandidateRef()) || !validRef(req.GetConfigRef()) {
		return nil, nil, fail(pluginv1.Reason_REASON_INVALID_ARGUMENT)
	}
	raw, err := s.host.Resolve(ctx, inv, req.GetConfigRef(), maxConfigBytes)
	if err != nil {
		return nil, nil, resolveFailure(err)
	}
	cfg, err := ParseConfig(raw)
	if err != nil {
		return nil, nil, fail(pluginv1.Reason_REASON_INVALID_ARGUMENT)
	}
	if cfg.Check != checkPlaywright {
		return nil, nil, fail(pluginv1.Reason_REASON_UPSTREAM_UNAVAILABLE)
	}
	cand := req.GetCandidateRef()
	var fetchErr error
	out, err := s.runner.Run(ctx, Call{Config: cfg, CandidateDigest: cand.GetSha256().GetValue(), Fetch: func(ctx context.Context) ([]byte, error) {
		b, ferr := s.host.Resolve(ctx, inv, cand, maxCandidateBytes)
		fetchErr = ferr
		if ferr == nil {
			// The host verified the digest before it streamed; the provider checks again what it is about to run on.
			sum := sha256.Sum256(b)
			if "sha256:"+hex.EncodeToString(sum[:]) != cand.GetSha256().GetValue() {
				return nil, fmt.Errorf("%w: the content is not the digest the reference names", ErrCandidate)
			}
		}
		return b, ferr
	}})
	if err != nil {
		if fetchErr != nil {
			return nil, nil, resolveFailure(fetchErr)
		}
		return nil, nil, runnerFailure(ctx, err)
	}
	if len(out.Stdout) > maxOutputBytes {
		return nil, nil, fail(pluginv1.Reason_REASON_LIMIT_EXCEEDED)
	}
	// Playwright exits 0 when every test had its expected outcome and 1 when one did not or the run failed; anything else crashed.
	if out.ExitCode != 0 && out.ExitCode != 1 {
		return nil, nil, fail(pluginv1.Reason_REASON_UPSTREAM_ERROR)
	}
	got, err := parseReport(out)
	if err != nil {
		return nil, nil, runnerFailure(ctx, err)
	}
	// A run that exits 1 with no failed test and no run error crashed somewhere the report does not show: silence is not a pass.
	if out.ExitCode == 1 && got.failed == 0 && !hasRule(got.findings, "playwright/run-error") {
		return nil, nil, fail(pluginv1.Reason_REASON_UPSTREAM_ERROR)
	}
	resp := buildResponse(got.findings)
	payload, err := s.report(out, got, resp)
	if err != nil {
		return nil, nil, fail(pluginv1.Reason_REASON_UPSTREAM_ERROR)
	}
	var ids []string
	if id, err := s.host.Emit(ctx, inv, "report", RecordType, payload); err == nil {
		ids = append(ids, id)
	}
	return resp, ids, nil
}

func hasRule(fs []finding, rule string) bool {
	for _, f := range fs {
		if f.rule == rule {
			return true
		}
	}
	return false
}

func resolveFailure(err error) error {
	switch {
	case errors.Is(err, errOverLimit):
		return fail(pluginv1.Reason_REASON_LIMIT_EXCEEDED)
	case notFound(err):
		return fail(pluginv1.Reason_REASON_NOT_FOUND)
	}
	return fail(pluginv1.Reason_REASON_UPSTREAM_UNAVAILABLE)
}

func runnerFailure(ctx context.Context, err error) error {
	switch {
	case errors.Is(err, ErrUnavailable):
		return fail(pluginv1.Reason_REASON_UPSTREAM_UNAVAILABLE)
	case errors.Is(err, ErrTooLarge):
		return fail(pluginv1.Reason_REASON_LIMIT_EXCEEDED)
	case errors.Is(err, ErrCandidate):
		return fail(pluginv1.Reason_REASON_INVALID_ARGUMENT)
	case errors.Is(err, context.DeadlineExceeded) || ctx.Err() != nil:
		return fail(pluginv1.Reason_REASON_TIMEOUT)
	}
	return fail(pluginv1.Reason_REASON_UPSTREAM_ERROR)
}

// receiptKeys reports whether the host knows the receipt keys of spec 1.3.0.
func (s *Server) receiptKeys() bool {
	s.mu.Lock()
	v := s.hostSpec
	s.mu.Unlock()
	parts := strings.Split(v, ".")
	if len(parts) != 3 || parts[0] != "1" {
		return false
	}
	minor, err := strconv.Atoi(parts[1])
	return err == nil && minor >= receiptMinor
}

// report is the VerifierReport payload (verifier.proto, message VerifierReport): a receipt of what the tool said, never the
// findings. The keys of 1.3.0 (the command digest, the test counts and the screenshots) are written only for a host that knows
// them; the Struct is the message as protojson writes it with proto names.
func (s *Server) report(out Output, got parsed, resp *verifierv1.RunResponse) (*structpb.Struct, error) {
	var total uint64
	for _, c := range resp.GetSummary().GetCounts() {
		total += c.GetCount()
	}
	sum := sha256.Sum256(out.Stdout)
	r := &verifierv1.VerifierReport{
		Check: checkPlaywright, ExitCode: int32(out.ExitCode), OutputBytes: uint32(len(out.Stdout)), //nolint:gosec // exit status and a size bounded by maxOutputBytes
		OutputSha256: "sha256:" + hex.EncodeToString(sum[:]), Findings: uint32(min(total, 1<<32-1)), Replayed: out.Replayed, //nolint:gosec // clamped
	}
	if s.receiptKeys() {
		cmd := CommandDigest()
		r.CommandSha256, r.TestsPassed, r.TestsFailed = &cmd, &got.passed, &got.failed
		for _, sc := range got.screenshots {
			r.Screenshots = append(r.Screenshots, &typesv1.Reference{ArtifactRef: "screenshot/" + sc.name, Sha256: &typesv1.Digest{Value: sc.sha256}, ArtifactType: "image-png"})
		}
	}
	// EmitUnpopulated keeps the keys of 1.0.0 when their value is zero (exit_code 0, findings 0, replayed false): each is required.
	// An unset optional key stays absent.
	b, err := protojson.MarshalOptions{UseProtoNames: true, EmitUnpopulated: true}.Marshal(r)
	if err != nil {
		return nil, err
	}
	var st structpb.Struct
	if err := protojson.Unmarshal(b, &st); err != nil {
		return nil, err
	}
	if len(r.GetScreenshots()) == 0 && !s.receiptKeys() {
		delete(st.GetFields(), "screenshots")
	}
	return &st, nil
}
