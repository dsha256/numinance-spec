package provider_test

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/types/known/structpb"

	verifierkit "github.com/numinance/numinance-spec/conformance/verifier/v1"
	"github.com/numinance/numinance-spec/plugins/official/verifier-playwright/catalog"
	"github.com/numinance/numinance-spec/plugins/official/verifier-playwright/provider"
	"github.com/numinance/numinance-spec/plugins/official/verifier-playwright/replay"
	pluginv1 "github.com/numinance/numinance-spec/sdk/go/gen/numinance/plugin/v1"
	verifierv1 "github.com/numinance/numinance-spec/sdk/go/gen/numinance/ports/verifier/v1"
	typesv1 "github.com/numinance/numinance-spec/sdk/go/gen/numinance/types/v1"
	"github.com/numinance/numinance-spec/sdk/go/plugin"
)

// fakeHost resolves config references from a table and records what the provider emitted.
type fakeHost struct {
	configs map[string][]byte
	emitted []*structpb.Struct
}

func (h *fakeHost) Resolve(_ context.Context, _ string, ref *typesv1.Reference, _ int) ([]byte, error) {
	b, ok := h.configs[ref.GetSha256().GetValue()]
	if !ok {
		return nil, errors.New("not found")
	}
	return b, nil
}

func (h *fakeHost) Emit(_ context.Context, _, _, _ string, p *structpb.Struct) (string, error) {
	h.emitted = append(h.emitted, p)
	return "ev_test", nil
}

func configRef(h *fakeHost, raw []byte) *typesv1.Reference {
	sum := sha256.Sum256(raw)
	ref := &typesv1.Reference{ArtifactRef: "config/ui", Sha256: &typesv1.Digest{Value: "sha256:" + hex.EncodeToString(sum[:])}, ArtifactType: "config"}
	h.configs[ref.GetSha256().GetValue()] = raw
	return ref
}

func playwrightConfig(t *testing.T, h *fakeHost) *typesv1.Reference {
	t.Helper()
	b, err := json.Marshal(provider.Config{Check: "playwright", Settings: "export default {}"})
	if err != nil {
		t.Fatal(err)
	}
	return configRef(h, b)
}

// newTarget is the replaying provider after a handshake with a host of spec hostSpec.
func newTarget(t *testing.T, hostSpec string) (*fakeHost, *provider.Server) {
	t.Helper()
	h := &fakeHost{configs: map[string][]byte{}}
	s := provider.New(provider.ReplayPluginID, "sha256:"+strings.Repeat("0", 64), replay.Runner{}, h, nil)
	if _, err := s.Handshake(t.Context(), &pluginv1.HandshakeRequest{SpecVersion: hostSpec, ProtocolVersions: []uint32{plugin.AppProtocolVersion}}); err != nil {
		t.Fatal(err)
	}
	return h, s
}

func run(t *testing.T, s *provider.Server, cand string, cfg *typesv1.Reference) (*verifierv1.RunResponse, error) {
	t.Helper()
	resp, _, err := s.Run(t.Context(), "inv", &verifierv1.RunRequest{CandidateRef: replay.CandidateRef(cand), ConfigRef: cfg})
	return resp, err
}

func reason(err error) pluginv1.Reason {
	var ce *provider.CallError
	if errors.As(err, &ce) {
		return ce.Reason
	}
	return pluginv1.Reason_REASON_UNSPECIFIED
}

// receipt decodes the one VerifierReport the provider emitted into the message the port names its keys with.
func receipt(t *testing.T, h *fakeHost) *verifierv1.VerifierReport {
	t.Helper()
	if len(h.emitted) != 1 {
		t.Fatalf("emitted %d VerifierReport records, want exactly one", len(h.emitted))
	}
	b, err := protojson.Marshal(h.emitted[0])
	if err != nil {
		t.Fatal(err)
	}
	var r verifierv1.VerifierReport
	if err := protojson.Unmarshal(b, &r); err != nil {
		t.Fatalf("the payload %s is not a VerifierReport: %v", b, err)
	}
	return &r
}

func TestServer_Run_TheSeededUIDefectIsCaughtWithItsScreenshot(t *testing.T) {
	h, s := newTarget(t, "1.3.0")
	resp, err := run(t, s, replay.Seeded, playwrightConfig(t, h))
	if err != nil {
		t.Fatalf("Run(seeded) error = %v, want findings", err)
	}
	if err := verifierkit.ValidateResponse(resp); err != nil {
		t.Errorf("Run(seeded) response breaks the port: %v", err)
	}
	if len(resp.GetItems()) != 1 {
		t.Fatalf("Run(seeded) items = %v, want the one failed test", resp.GetItems())
	}
	f := resp.GetItems()[0]
	if f.GetRuleId() != catalog.RuleTestFailed || f.GetSeverity() != typesv1.FindingSeverity_FINDING_SEVERITY_HIGH ||
		f.GetLocation().GetPath() != "tests/checkout.spec.mjs" || f.GetLocation().GetStartLine() != 4 {
		t.Errorf("Run(seeded) finding = %v, want a high playwright/test-failed at tests/checkout.spec.mjs:4", f)
	}
	if !strings.Contains(f.GetMessage(), "the pay button is visible") || strings.ContainsRune(f.GetMessage(), 0x1b) {
		t.Errorf("Run(seeded) message = %q, want the test title and no escape sequence", f.GetMessage())
	}
	r := receipt(t, h)
	// The recording holds the image as base64 text: neutral roots carry no binary file.
	b64, err := os.ReadFile("../replay/recordings/4d97a5aef72fae195ac94456493726718c1e9d9f8414352ee50ebf4bbec56399/output/checkout-the-pay-button-is-visible/test-failed-1.png.b64")
	if err != nil {
		t.Fatal(err)
	}
	png, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(b64)))
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(png)
	if r.GetCheck() != "playwright" || r.GetExitCode() != 1 || r.GetFindings() != 1 || !r.GetReplayed() || r.GetCommandSha256() != provider.CommandDigest() ||
		r.TestsPassed == nil || r.GetTestsPassed() != 1 || r.TestsFailed == nil || r.GetTestsFailed() != 1 {
		t.Errorf("receipt = %v, want check, exit 1, one finding, replayed, the command digest, 1 passed and 1 failed", r)
	}
	if len(r.GetScreenshots()) != 1 || r.GetScreenshots()[0].GetArtifactRef() != "screenshot/checkout-the-pay-button-is-visible/test-failed-1.png" ||
		r.GetScreenshots()[0].GetSha256().GetValue() != "sha256:"+hex.EncodeToString(sum[:]) || r.GetScreenshots()[0].GetArtifactType() != "image-png" {
		t.Errorf("receipt screenshots = %v, want the failure screenshot by digest", r.GetScreenshots())
	}
}

func TestServer_Run_ACleanCandidatePassesWithItsTestCounts(t *testing.T) {
	h, s := newTarget(t, "1.3.0")
	resp, err := run(t, s, replay.Clean, playwrightConfig(t, h))
	if err != nil || len(resp.GetItems()) != 0 || len(resp.GetSummary().GetCounts()) != 0 {
		t.Fatalf("Run(clean) = %v, %v, want no findings", resp, err)
	}
	r := receipt(t, h)
	if r.GetTestsPassed() != 2 || r.TestsFailed == nil || r.GetTestsFailed() != 0 || len(r.GetScreenshots()) != 0 {
		t.Errorf("receipt = %v, want 2 passed, 0 failed and no screenshot", r)
	}
	for _, k := range []string{"check", "exit_code", "output_bytes", "output_sha256", "findings", "replayed"} {
		if _, ok := h.emitted[0].GetFields()[k]; !ok {
			t.Errorf("receipt lacks the key %q, which is required even when zero", k)
		}
	}
}

func TestServer_Run_ASkippedTestIsADirectiveFinding(t *testing.T) {
	h, s := newTarget(t, "1.3.0")
	resp, err := run(t, s, replay.Skipped, playwrightConfig(t, h))
	if err != nil || len(resp.GetItems()) != 1 {
		t.Fatalf("Run(skipped) = %v, %v, want one finding", resp, err)
	}
	f := resp.GetItems()[0]
	if f.GetRuleId() != "numinance.directive/playwright-skip" || f.GetSeverity() != typesv1.FindingSeverity_FINDING_SEVERITY_MEDIUM || f.GetLocation().GetStartLine() != 8 {
		t.Errorf("Run(skipped) finding = %v, want a medium directive finding at line 8: an author cannot switch a UI test off", f)
	}
}

func TestServer_Run_AnOlderHostGetsNoReceiptKeysItDoesNotKnow(t *testing.T) {
	h, s := newTarget(t, "1.2.0")
	if _, err := run(t, s, replay.Seeded, playwrightConfig(t, h)); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"command_sha256", "tests_passed", "tests_failed", "screenshots"} {
		if _, ok := h.emitted[0].GetFields()[k]; ok {
			t.Errorf("receipt for a 1.2.0 host carries %q, a key of 1.3.0", k)
		}
	}
	if _, ok := h.emitted[0].GetFields()["output_sha256"]; !ok {
		t.Error("receipt for a 1.2.0 host lacks output_sha256")
	}
}

func TestServer_Run_OutputThatIsNotAReportFailsAndIsNeverAPass(t *testing.T) {
	tests := []struct {
		cand string
		want pluginv1.Reason
	}{
		{cand: replay.Crashing, want: pluginv1.Reason_REASON_UPSTREAM_ERROR},
		// The malformed report lists a failed test and claims in its stats that every test passed.
		{cand: replay.Malformed, want: pluginv1.Reason_REASON_UPSTREAM_ERROR},
		{cand: "never-recorded", want: pluginv1.Reason_REASON_UPSTREAM_UNAVAILABLE},
	}
	for _, tt := range tests {
		h, s := newTarget(t, "1.3.0")
		resp, err := run(t, s, tt.cand, playwrightConfig(t, h))
		if reason(err) != tt.want || resp != nil {
			t.Errorf("Run(%s) = %v, %v, want FAILED with %v", tt.cand, resp, err, tt.want)
		}
		if len(h.emitted) != 0 {
			t.Errorf("Run(%s) emitted a receipt for a call that failed", tt.cand)
		}
	}
}

func TestServer_Run_TheConfigIsStrict(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want pluginv1.Reason
	}{
		{name: "another check", raw: `{"check":"ruff","settings":""}`, want: pluginv1.Reason_REASON_UPSTREAM_UNAVAILABLE},
		{name: "an unknown key", raw: `{"check":"playwright","settings":"","grep":"x"}`, want: pluginv1.Reason_REASON_INVALID_ARGUMENT},
		{name: "a timeout over ten minutes", raw: `{"check":"playwright","settings":"","timeout_seconds":601}`, want: pluginv1.Reason_REASON_INVALID_ARGUMENT},
		{name: "trailing data", raw: `{"check":"playwright","settings":""}{}`, want: pluginv1.Reason_REASON_INVALID_ARGUMENT},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, s := newTarget(t, "1.3.0")
			if _, err := run(t, s, replay.Clean, configRef(h, []byte(tt.raw))); reason(err) != tt.want {
				t.Errorf("Run(config %s) error = %v, want %v", tt.raw, err, tt.want)
			}
		})
	}
}
