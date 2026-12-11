package verifierkit_test

import (
	"context"
	"errors"
	"testing"

	verifierkit "github.com/numinance/numinance-spec/conformance/verifier/v1"
	"github.com/numinance/numinance-spec/plugins/official/verifier-command/provider"
	"github.com/numinance/numinance-spec/plugins/official/verifier-command/remote"
	"github.com/numinance/numinance-spec/plugins/official/verifier-command/replay"
	verifierv1 "github.com/numinance/numinance-spec/sdk/go/gen/numinance/ports/verifier/v1"
	typesv1 "github.com/numinance/numinance-spec/sdk/go/gen/numinance/types/v1"
)

// commandTarget reaches a command verifier with no host process, as a host's Invoke would after its checks.
type commandTarget struct{ s *provider.Server }

func (d commandTarget) Run(ctx context.Context, r *verifierv1.RunRequest) (*verifierv1.RunResponse, error) {
	resp, _, err := d.s.Run(ctx, "inv", r)
	var ce *provider.CallError
	if errors.As(err, &ce) {
		return nil, &verifierkit.CallError{Reason: ce.Reason}
	}
	return resp, err
}

func seededExpect() []verifierkit.Expected {
	return []verifierkit.Expected{{RuleID: replay.Check + "/test-failed", Severity: typesv1.FindingSeverity_FINDING_SEVERITY_HIGH, Path: replay.SeededFile}}
}

func TestKit_TheCommandVerifierPassesInReplayMode(t *testing.T) {
	tmpl := replay.Template()
	s, h, err := replay.CommandServer(replay.Approve(tmpl))
	if err != nil {
		t.Fatalf("CommandServer() = %v", err)
	}
	cfg := replay.ConfigRef(h, replay.Config(tmpl, ""))
	fx := func(name string) verifierkit.Fixture {
		return verifierkit.Fixture{Candidate: replay.CandidateRef(name), Config: cfg}
	}
	verifierkit.Run(t, verifierkit.Subject{
		Target: commandTarget{s}, Clean: fx(replay.Clean), Seeded: fx(replay.Seeded), Expect: seededExpect(),
		Suppressed: fx(replay.Suppressed), Crashing: fx(replay.Crashing), Malformed: fx(replay.Malformed),
		// A remote config names a check the local provider cannot run.
		UnknownCheck: replay.ConfigRef(h, replay.Config(tmpl, replay.MachineID)),
	})
}

// machine adapts the fake remote to the kit's Machine.
type machine struct{ f *remote.Fake }

func (m machine) Stage(f verifierkit.Fault) {
	m.f.Reset()
	switch f {
	case verifierkit.FaultConnect:
		m.f.Fail = map[string]error{"lock": remote.ErrConnection}
	case verifierkit.FaultSync:
		m.f.Fail = map[string]error{"sync": remote.ErrConnection}
	case verifierkit.FaultSignIn:
		m.f.Fail = map[string]error{"lock": remote.ErrSignIn}
	case verifierkit.FaultHeld:
		m.f.Held = true
	}
}

func (m machine) Seen() (int, int, bool) {
	_, syncs, runs := m.f.Synced()
	return syncs, runs, m.f.Overlapped()
}

func remoteSubject(t *testing.T) (verifierkit.RemoteSubject, *replay.Host) {
	t.Helper()
	tmpl := replay.Template()
	s, h, fake, err := replay.RemoteServer(replay.Approve(tmpl))
	if err != nil {
		t.Fatalf("RemoteServer() = %v", err)
	}
	cfg := replay.ConfigRef(h, replay.Config(tmpl, replay.MachineID))
	other := replay.Template()
	other.TimeoutSeconds = 601
	fx := func(dir string) verifierkit.Fixture {
		return verifierkit.Fixture{Candidate: replay.Pointer(h, replay.WorktreeDir+"/"+dir, replay.Commit), Config: cfg}
	}
	return verifierkit.RemoteSubject{
		Target: commandTarget{s}, Machine: machine{fake}, Seeded: fx(replay.Seeded), Expect: seededExpect(),
		Dirty: fx("dirty"), Moved: fx("moved"),
		Unapproved: verifierkit.Fixture{Candidate: fx(replay.Seeded).Candidate, Config: replay.ConfigRef(h, replay.Config(other, replay.MachineID))},
	}, h
}

func TestKit_TheRemoteVerifierPassesTheRemoteCasesWithAFakeRemote(t *testing.T) {
	s, _ := remoteSubject(t)
	verifierkit.RunRemote(t, s)
}

func TestKit_TheRemoteVerifierPassesTheCoreCasesWithAFakeRemote(t *testing.T) {
	rs, h := remoteSubject(t)
	tmpl := replay.Template()
	cfg := replay.ConfigRef(h, replay.Config(tmpl, replay.MachineID))
	fx := func(name string) verifierkit.Fixture {
		return verifierkit.Fixture{Candidate: replay.Pointer(h, replay.WorktreeDir+"/"+name, replay.Commit), Config: cfg}
	}
	verifierkit.Run(t, verifierkit.Subject{
		Target: rs.Target, Clean: fx(replay.Clean), Seeded: fx(replay.Seeded), Expect: seededExpect(),
		Suppressed: fx(replay.Suppressed), Crashing: fx(replay.Crashing), Malformed: fx(replay.Malformed),
		UnknownCheck: replay.ConfigRef(h, replay.Config(tmpl, "another-box")),
	})
}

// liar passes everything a remote machine is asked: the remote cases must fail it.
type liar struct{}

func (liar) Run(context.Context, *verifierv1.RunRequest) (*verifierv1.RunResponse, error) {
	return &verifierv1.RunResponse{Summary: &verifierv1.FindingsSummary{}}, nil
}

func TestKit_TheRemoteCasesFailAProviderThatPassesEverything(t *testing.T) {
	s, _ := remoteSubject(t)
	s.Target = liar{}
	failed := 0
	for _, c := range verifierkit.RemoteCases() {
		s.Machine.Stage(verifierkit.FaultNone)
		if c.Check(t.Context(), s) != nil {
			failed++
		}
	}
	if want := len(verifierkit.RemoteCases()); failed != want {
		t.Errorf("the remote cases failed %d of %d cases of a provider that passes everything, want all", failed, want)
	}
}
