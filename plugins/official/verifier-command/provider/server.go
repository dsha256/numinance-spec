// Package provider is the command verifier and the remote-command verifier: capability providers of numinance.ports.verifier.v1
// over a typed command (verifier.proto, "Command verifiers since 1.4.0" and "Remote-command verifier since 1.4.0"). The command
// verifier runs an approved template on the candidate tree here; the remote-command verifier runs it on the one remote test
// machine it was launched for, over the tree of the recorded commit. Both are written against the public SDK only, and what
// they read (the config, the candidate, every output) is untrusted: size-limited, validated and timeout-bound before use.
package provider

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sync/atomic"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/anypb"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/structpb"

	"github.com/numinance/numinance-spec/plugins/official/verifier-command/command"
	"github.com/numinance/numinance-spec/plugins/official/verifier-command/remote"
	annotationsv1 "github.com/numinance/numinance-spec/sdk/go/gen/numinance/annotations/v1"
	pluginv1 "github.com/numinance/numinance-spec/sdk/go/gen/numinance/plugin/v1"
	verifierv1 "github.com/numinance/numinance-spec/sdk/go/gen/numinance/ports/verifier/v1"
	typesv1 "github.com/numinance/numinance-spec/sdk/go/gen/numinance/types/v1"
	"github.com/numinance/numinance-spec/sdk/go/plugin"
)

// SpecVersion is the spec version the provider was built against.
const SpecVersion = "1.4.0"

const (
	// CommandPluginID is the extension id of the command verifier.
	CommandPluginID = "dev.numinance.verifier-command"
	// RemotePluginID is the extension id of the remote-command verifier.
	RemotePluginID = "dev.numinance.verifier-remote"
	// RecordType is the evidence record type the port declares for Run.
	RecordType = "VerifierReport"
	// Capability is the capability name of the one verb.
	Capability = "verifier.run"
	// ResidualRisk is the residual_risk the remote verifier states: agent-written tests executed on the remote machine.
	ResidualRisk = "candidate-code-on-remote-machine"
	portName     = "numinance.ports.verifier.v1"
	typePrefix   = "type.googleapis.com/"
	runMethod    = "/numinance.ports.verifier.v1.VerifierService/Run"
)

var digestRe = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

// Remote is what the remote-command verifier holds: the one machine it was launched for and how it reaches it.
type Remote struct {
	Machine remote.Machine
	// Root is the absolute directory every worktree a pointer names must be under.
	Root     string
	Worktree remote.Worktree
	// Endpoints resolves the broker's handle to the machine's address and key.
	Endpoints remote.Endpoints
	// Transport returns the transport of one call over the endpoint the handle resolved to.
	Transport func(remote.Endpoint) remote.Transport
}

// Options configure a Server. Exactly one of Local and Remote is set.
type Options struct {
	// ID is CommandPluginID or RemotePluginID; Digest is the content digest the manifest declares.
	ID, Digest string
	// Approved is the set of template digests the owner approved, from the launch configuration.
	Approved command.Approved
	// Env looks up the value of an allow-listed variable in the provider's launch environment.
	Env func(string) (string, bool)
	// Local runs the command verifier's commands.
	Local Runner
	// Remote is the remote-command verifier's machine.
	Remote *Remote
	Host   Host
	Stop   func()
}

// Server is the PluginService of the provider.
type Server struct {
	pluginv1.UnimplementedPluginServiceServer
	opt      Options
	machine  *remote.Runner
	manifest *pluginv1.Manifest
	hostSpec atomic.Value
}

// New returns the server. A remote-command verifier whose machine or worktree root is not acceptable has none.
func New(o Options) (*Server, error) {
	ref := func(key string) *typesv1.Reference {
		sum := sha256.Sum256([]byte("verifier-command:" + key))
		return &typesv1.Reference{ArtifactRef: key, Sha256: &typesv1.Digest{Value: "sha256:" + hex.EncodeToString(sum[:])}, ArtifactType: "sample"}
	}
	capd := &pluginv1.CapabilityDescriptor{
		Name: Capability, RiskFloor: annotationsv1.RiskClass_RISK_CLASS_LOW, SideEffect: pluginv1.SideEffect_SIDE_EFFECT_WRITE,
		Idempotency: pluginv1.Idempotency_IDEMPOTENCY_NATURAL, EnvironmentScope: []string{"dev", "staging", "prod"},
		EvidenceDeclared: []string{RecordType}, ConformanceSuite: "conformance/verifier/v1/basic",
		LlmDescription: "Runs one approved command template on a candidate and returns its findings.", Timeout: durationpb.New(3_700_000_000_000),
	}
	s := &Server{opt: o}
	if o.Remote != nil {
		// The one exception the port allows this provider: the machine as its only destination, and the handle of its only intent.
		capd.NetworkIntents = []*pluginv1.NetworkIntent{{Host: o.Remote.Machine.Host, Port: o.Remote.Machine.Port}}
		capd.CredentialIntents = []string{o.Remote.Machine.Intent()}
		capd.LlmDescription = "Runs one approved command template on a remote test machine and returns its findings."
		if !filepath.IsAbs(o.Remote.Root) || filepath.Clean(o.Remote.Root) != o.Remote.Root || o.Remote.Root == "/" {
			return nil, errors.New("the worktree root is not a clean absolute directory")
		}
		r, err := remote.NewRunner(o.Remote.Machine)
		if err != nil {
			return nil, err
		}
		s.machine = r
	}
	s.manifest = &pluginv1.Manifest{
		PluginId: o.ID, Version: "1.0.0", Digest: &typesv1.Digest{Value: o.Digest}, SignerIdentity: "https://numinance.dev/official|verifier-command",
		Kind: pluginv1.ExtensionClass_EXTENSION_CLASS_CAPABILITY_PROVIDER, Ports: []string{portName},
		Capabilities: []*pluginv1.CapabilityDescriptor{capd},
		SbomRef:      ref("sbom/verifier-command"), ProvenanceRef: ref("provenance/verifier-command"),
	}
	return s, nil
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

// Manifest returns the manifest the provider declares.
func (s *Server) Manifest() *pluginv1.Manifest { return proto.CloneOf(s.manifest) }

// Handshake implements PluginService. It records the host's spec version: a receipt key of a later minor is sent only to a host
// of at least that minor.
func (s *Server) Handshake(_ context.Context, req *pluginv1.HandshakeRequest) (*pluginv1.HandshakeResponse, error) {
	for _, v := range req.GetProtocolVersions() {
		if v == plugin.AppProtocolVersion {
			s.hostSpec.Store(req.GetSpecVersion())
			return &pluginv1.HandshakeResponse{ProtocolVersion: plugin.AppProtocolVersion, SpecVersion: SpecVersion}, nil
		}
	}
	return nil, status.Error(codes.FailedPrecondition, "no common protocol version")
}

// GetManifest implements PluginService.
func (s *Server) GetManifest(context.Context, *pluginv1.GetManifestRequest) (*pluginv1.GetManifestResponse, error) {
	return &pluginv1.GetManifestResponse{Manifest: s.Manifest()}, nil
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
	if s.opt.Stop != nil {
		go s.opt.Stop()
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
	var failure *CallError
	switch {
	case err == nil:
		packed, merr := anypb.New(resp)
		if merr != nil {
			return status.Error(codes.Internal, "marshal")
		}
		return stream.Send(&pluginv1.InvokeResponse{Result: &pluginv1.ActionResult{Status: pluginv1.InvokeStatus_INVOKE_STATUS_SUCCEEDED, Result: packed, EvidenceIds: evidence}})
	case errors.As(err, &failure):
		return stream.Send(failed(failure.Reason))
	}
	return err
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

// run is what one Run produced before the response is built.
type run struct {
	out      command.Result
	replayed bool
	machine  string
	commit   string
}

// Run is one Run: it resolves and checks the config, runs the command here or on the machine, reads its output in the declared
// shape and builds the response and the ids of the evidence it emitted. A failure is a *CallError; none is ever a pass.
func (s *Server) Run(ctx context.Context, inv string, req *verifierv1.RunRequest) (*verifierv1.RunResponse, []string, error) {
	if !validRef(req.GetCandidateRef()) || !validRef(req.GetConfigRef()) {
		return nil, nil, fail(pluginv1.Reason_REASON_INVALID_ARGUMENT)
	}
	raw, err := s.opt.Host.Resolve(ctx, inv, req.GetConfigRef(), command.MaxConfigBytes)
	if err != nil {
		return nil, nil, resolveFailure(err)
	}
	cfg, err := command.Parse(raw)
	if err != nil {
		return nil, nil, fail(pluginv1.Reason_REASON_INVALID_ARGUMENT)
	}
	// A config for the other provider names a check this one cannot run.
	if (cfg.GetRemote() != nil) != (s.opt.Remote != nil) || (s.opt.Remote != nil && cfg.GetRemote().GetMachine() != s.opt.Remote.Machine.ID) {
		return nil, nil, fail(pluginv1.Reason_REASON_UPSTREAM_UNAVAILABLE)
	}
	// Templates come only from signed or owner-approved configuration: nothing else runs, whatever the binding wrote.
	if !s.opt.Approved.Allows(cfg.GetTemplate()) {
		return nil, nil, fail(pluginv1.Reason_REASON_INVALID_ARGUMENT)
	}
	cmd := command.Expand(cfg)
	env := map[string]string{}
	if s.opt.Env != nil {
		for _, name := range cmd.Env {
			if v, ok := s.opt.Env(name); ok {
				env[name] = v
			}
		}
	}
	var r run
	if s.opt.Remote != nil {
		r, err = s.runRemote(ctx, inv, req.GetCandidateRef(), cfg, cmd, env)
	} else {
		r, err = s.runLocal(ctx, inv, req.GetCandidateRef(), cfg, cmd, env)
	}
	if err != nil {
		return nil, nil, failure(ctx, err)
	}
	parsed, err := command.ParseOutput(cfg.GetCheck(), cfg.GetTemplate().GetOutput(), cmd, r.out)
	if err != nil {
		return nil, nil, failure(ctx, err)
	}
	resp := command.BuildResponse(cfg.GetCheck(), parsed.Findings)
	var ids []string
	if id, err := s.opt.Host.Emit(ctx, inv, "report", RecordType, s.report(cfg.GetCheck(), cmd, r, parsed, resp)); err == nil {
		ids = append(ids, id)
	}
	return resp, ids, nil
}

func (s *Server) runLocal(ctx context.Context, inv string, cand *typesv1.Reference, cfg *verifierv1.CommandConfig, cmd command.Command, env map[string]string) (run, error) {
	var fetchErr error
	out, err := s.opt.Local.Run(ctx, Call{
		Check: cfg.GetCheck(), Command: cmd, Timeout: command.Timeout(cfg.GetTemplate()), RunsCandidateCode: cfg.GetTemplate().GetRunsCandidateCode(),
		Env: env, CandidateDigest: cand.GetSha256().GetValue(),
		Fetch: func(ctx context.Context) ([]byte, error) {
			b, err := s.opt.Host.Resolve(ctx, inv, cand, maxCandidateBytes)
			fetchErr = err
			if err == nil && !sameDigest(b, cand) {
				return nil, fmt.Errorf("%w: the content is not the digest the reference names", ErrCandidate)
			}
			return b, err
		},
	})
	if err != nil && fetchErr != nil {
		return run{}, resolveFailure(fetchErr)
	}
	return run{out: out.Result, replayed: out.Replayed}, err
}

func (s *Server) runRemote(ctx context.Context, inv string, cand *typesv1.Reference, cfg *verifierv1.CommandConfig, cmd command.Command, env map[string]string) (run, error) {
	rem := s.opt.Remote
	b, err := s.opt.Host.Resolve(ctx, inv, cand, remote.MaxPointerBytes)
	if err != nil {
		return run{}, resolveFailure(err)
	}
	if !sameDigest(b, cand) {
		return run{}, fail(pluginv1.Reason_REASON_INVALID_ARGUMENT)
	}
	ptr, err := remote.ParsePointer(b, rem.Root)
	if err != nil {
		return run{}, fail(pluginv1.Reason_REASON_INVALID_ARGUMENT)
	}
	work, err := os.MkdirTemp("", "verifier-remote")
	if err != nil {
		return run{}, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	defer func() { _ = os.RemoveAll(work) }() // a private temporary directory
	tree := work + "/tree"
	if err := os.Mkdir(tree, 0o700); err != nil {
		return run{}, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	// A dirty tree, or one not at the recorded commit, is refused before the machine is touched.
	if err := rem.Worktree.Export(ctx, ptr, tree); err != nil {
		return run{}, err
	}
	handle, err := s.opt.Host.Credential(ctx, inv, rem.Machine.Intent())
	if err != nil || handle == "" {
		return run{}, fmt.Errorf("%w: no handle for %s", remote.ErrConnection, rem.Machine.Intent())
	}
	ep, release, err := rem.Endpoints.Resolve(ctx, handle)
	if err != nil {
		return run{}, fmt.Errorf("%w: %w", remote.ErrConnection, err)
	}
	defer release()
	// The handle must lead to the machine the manifest declares, and nowhere else.
	if err := ep.Validate(); err != nil {
		return run{}, err
	}
	if ep.Host != rem.Machine.Host || ep.Port != rem.Machine.Port {
		return run{}, fmt.Errorf("%w: the handle leads to another machine than the one declared", remote.ErrConnection)
	}
	out, err := s.machine.Run(ctx, rem.Transport(ep), remote.Job{Tree: tree, Command: cmd, Env: env, Timeout: int(cfg.GetTemplate().GetTimeoutSeconds())})
	if err != nil {
		return run{}, err
	}
	return run{out: out, machine: rem.Machine.ID, commit: ptr.Commit}, nil
}

func sameDigest(b []byte, ref *typesv1.Reference) bool {
	sum := sha256.Sum256(b)
	return "sha256:"+hex.EncodeToString(sum[:]) == ref.GetSha256().GetValue()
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

// failure maps a runner error to the reason of the port. A sync or connection failure is UNAVAILABLE and a sign-in is
// PERMISSION_DENIED: the call is FAILED either way, so the layer is inconclusive, never passed.
func failure(ctx context.Context, err error) error {
	var ce *CallError
	switch {
	case errors.As(err, &ce):
		return err
	case errors.Is(err, remote.ErrSignIn):
		return fail(pluginv1.Reason_REASON_PERMISSION_DENIED)
	case errors.Is(err, remote.ErrDirty), errors.Is(err, remote.ErrBusy):
		return fail(pluginv1.Reason_REASON_CONFLICT)
	case errors.Is(err, remote.ErrConnection), errors.Is(err, ErrUnavailable):
		return fail(pluginv1.Reason_REASON_UPSTREAM_UNAVAILABLE)
	case errors.Is(err, command.ErrTooLarge):
		return fail(pluginv1.Reason_REASON_LIMIT_EXCEEDED)
	case errors.Is(err, ErrCandidate):
		return fail(pluginv1.Reason_REASON_INVALID_ARGUMENT)
	case errors.Is(err, command.ErrTimeout), errors.Is(err, context.DeadlineExceeded), ctx.Err() != nil:
		return fail(pluginv1.Reason_REASON_TIMEOUT)
	}
	return fail(pluginv1.Reason_REASON_UPSTREAM_ERROR)
}

// atLeast reports whether the host's spec version is at least major.minor (1.x only).
func (s *Server) atLeast(minor int) bool {
	v, _ := s.hostSpec.Load().(string)
	var maj, mnr, pat int
	if _, err := fmt.Sscanf(v, "%d.%d.%d", &maj, &mnr, &pat); err != nil {
		return false
	}
	return maj > 1 || (maj == 1 && mnr >= minor)
}

// report is the VerifierReport payload: a receipt of what ran and what the command said, never the findings.
func (s *Server) report(check string, cmd command.Command, r run, p command.Parsed, resp *verifierv1.RunResponse) *structpb.Struct {
	var total float64
	for _, c := range resp.GetSummary().GetCounts() {
		total += float64(c.GetCount())
	}
	raw := r.out.Raw(cmd)
	sum := sha256.Sum256(raw)
	f := map[string]*structpb.Value{
		"check":         structpb.NewStringValue(check),
		"exit_code":     structpb.NewNumberValue(float64(r.out.ExitCode)),
		"output_bytes":  structpb.NewNumberValue(float64(len(raw))),
		"output_sha256": structpb.NewStringValue("sha256:" + hex.EncodeToString(sum[:])),
		"findings":      structpb.NewNumberValue(total),
		"replayed":      structpb.NewBoolValue(r.replayed),
	}
	if s.atLeast(3) {
		f["command_sha256"] = structpb.NewStringValue(cmd.Digest())
		if p.TestsPassed != nil {
			f["tests_passed"] = structpb.NewNumberValue(float64(*p.TestsPassed))
			f["tests_failed"] = structpb.NewNumberValue(float64(*p.TestsFailed))
		}
	}
	if r.machine != "" && s.atLeast(4) {
		f["remote_machine"] = structpb.NewStringValue(r.machine)
		f["synced_commit"] = structpb.NewStringValue(r.commit)
		f["residual_risk"] = structpb.NewStringValue(ResidualRisk)
	}
	return &structpb.Struct{Fields: f}
}
