package provider_test

import (
	"errors"
	"sync"
	"testing"

	"github.com/numinance/numinance-spec/plugins/official/verifier-command/command"

	"github.com/numinance/numinance-spec/plugins/official/verifier-command/provider"
	"github.com/numinance/numinance-spec/plugins/official/verifier-command/remote"
	"github.com/numinance/numinance-spec/plugins/official/verifier-command/replay"
	pluginv1 "github.com/numinance/numinance-spec/sdk/go/gen/numinance/plugin/v1"
	verifierv1 "github.com/numinance/numinance-spec/sdk/go/gen/numinance/ports/verifier/v1"
	typesv1 "github.com/numinance/numinance-spec/sdk/go/gen/numinance/types/v1"
	"github.com/numinance/numinance-spec/sdk/go/plugin"
)

func reason(err error) pluginv1.Reason {
	var ce *provider.CallError
	if errors.As(err, &ce) {
		return ce.Reason
	}
	return pluginv1.Reason_REASON_UNSPECIFIED
}

type remoteCase struct {
	s    *provider.Server
	h    *replay.Host
	fake *remote.Fake
	cfg  *typesv1.Reference
}

func newRemote(t *testing.T) remoteCase {
	t.Helper()
	tmpl := replay.Template()
	s, h, fake, err := replay.RemoteServer(replay.Approve(tmpl))
	if err != nil {
		t.Fatalf("RemoteServer() = %v", err)
	}
	if _, err := s.Handshake(t.Context(), &pluginv1.HandshakeRequest{ProtocolVersions: []uint32{plugin.AppProtocolVersion}, SpecVersion: "1.4.0"}); err != nil {
		t.Fatalf("Handshake() = %v", err)
	}
	return remoteCase{s: s, h: h, fake: fake, cfg: replay.ConfigRef(h, replay.Config(tmpl, replay.MachineID))}
}

func (c remoteCase) run(t *testing.T, worktree, commit string) (*verifierv1.RunResponse, error) {
	t.Helper()
	resp, _, err := c.s.Run(t.Context(), "inv", &verifierv1.RunRequest{CandidateRef: replay.Pointer(c.h, replay.WorktreeDir+"/"+worktree, commit), ConfigRef: c.cfg})
	return resp, err
}

func (c remoteCase) untouched(t *testing.T) {
	t.Helper()
	if _, syncs, runs := c.fake.Synced(); syncs != 0 || runs != 0 {
		t.Errorf("the machine saw %d syncs and %d runs, want none", syncs, runs)
	}
}

// V1-AO: the harness cannot reach the remote test machine or read its key. The address and key reach the provider only as the
// handle of the one credential intent its manifest declares; the port is never a tool; a handle that leads anywhere but the
// declared machine, or no handle at all, runs nothing.
func TestV1AO_TheHarnessHasNoRouteOrKeyToTheRemoteMachine(t *testing.T) {
	c := newRemote(t)
	m := c.s.Manifest()
	if len(m.GetCapabilities()) != 1 {
		t.Fatalf("capabilities = %d, want the one verb", len(m.GetCapabilities()))
	}
	capd := m.GetCapabilities()[0]
	if capd.GetName() != provider.Capability || capd.GetExposeTo() != pluginv1.ToolExposure_TOOL_EXPOSURE_UNSPECIFIED {
		t.Errorf("capability %s exposed to %v, want verifier.run and never a tool the harness is offered", capd.GetName(), capd.GetExposeTo())
	}
	ni := capd.GetNetworkIntents()
	if len(ni) != 1 || ni[0].GetHost() != replay.MachineHost || ni[0].GetPort() != 22 {
		t.Errorf("network intents = %v, want only the machine", ni)
	}
	if ci := capd.GetCredentialIntents(); len(ci) != 1 || ci[0] != "verifier.remote."+replay.MachineID {
		t.Errorf("credential intents = %v, want only verifier.remote.%s", ci, replay.MachineID)
	}
	local, _, err := replay.CommandServer(replay.Approve(replay.Template()))
	if err != nil {
		t.Fatalf("CommandServer() = %v", err)
	}
	if lc := local.Manifest().GetCapabilities()[0]; len(lc.GetNetworkIntents()) != 0 || len(lc.GetCredentialIntents()) != 0 {
		t.Errorf("the command verifier declares %v and %v, want no destination and no credential", lc.GetNetworkIntents(), lc.GetCredentialIntents())
	}

	t.Run("no handle, nothing runs", func(t *testing.T) {
		c := newRemote(t)
		delete(c.h.Handles, "verifier.remote."+replay.MachineID)
		_, err := c.run(t, replay.Seeded, replay.Commit)
		if reason(err) != pluginv1.Reason_REASON_UPSTREAM_UNAVAILABLE {
			t.Errorf("Run() without a handle = %v, want UNAVAILABLE", err)
		}
		c.untouched(t)
	})
	t.Run("a handle that leads elsewhere runs nothing", func(t *testing.T) {
		tmpl := replay.Template()
		h := replay.NewHost()
		h.Handles["verifier.remote."+replay.MachineID] = "handle-" + replay.MachineID
		fake := replay.FakeRemote()
		other := remote.Endpoint{Host: "attacker.example.com", Port: 22, User: "numinance", IdentityFile: "/run/broker/key", KnownHostsFile: "/run/broker/known_hosts"}
		s, err := provider.New(provider.Options{ID: provider.RemotePluginID, Digest: "sha256:0", Approved: replay.Approve(tmpl), Host: h, Remote: &provider.Remote{
			Machine: replay.Machine(), Root: replay.WorktreeDir, Worktree: replay.Worktrees(), Endpoints: replay.Endpoints{Endpoint: &other},
			Transport: func(remote.Endpoint) remote.Transport { return fake },
		}})
		if err != nil {
			t.Fatalf("New() = %v", err)
		}
		_, _, err = s.Run(t.Context(), "inv", &verifierv1.RunRequest{CandidateRef: replay.Pointer(h, replay.WorktreeDir+"/"+replay.Seeded, replay.Commit), ConfigRef: replay.ConfigRef(h, replay.Config(tmpl, replay.MachineID))})
		if reason(err) != pluginv1.Reason_REASON_UPSTREAM_UNAVAILABLE {
			t.Errorf("Run() over a handle to another host = %v, want UNAVAILABLE", err)
		}
		if _, syncs, runs := fake.Synced(); syncs != 0 || runs != 0 {
			t.Errorf("the machine saw %d syncs and %d runs, want none", syncs, runs)
		}
	})
	t.Run("a worktree outside the root is refused", func(t *testing.T) {
		c := newRemote(t)
		resp, _, err := c.s.Run(t.Context(), "inv", &verifierv1.RunRequest{CandidateRef: replay.Pointer(c.h, "/home/author/.ssh", replay.Commit), ConfigRef: c.cfg})
		if reason(err) != pluginv1.Reason_REASON_INVALID_ARGUMENT || resp != nil {
			t.Errorf("Run() on a worktree outside the root = %v, want INVALID_ARGUMENT", err)
		}
		c.untouched(t)
	})
}

// V1-AO: templates come only from signed or owner-approved configuration.
func TestV1AO_OnlyAnOwnerApprovedTemplateRuns(t *testing.T) {
	c := newRemote(t)
	changed := replay.Template()
	changed.Args = append(changed.Args, &verifierv1.TemplateArgument{Kind: &verifierv1.TemplateArgument_Literal{Literal: "--co"}})
	cfg := replay.ConfigRef(c.h, replay.Config(changed, replay.MachineID))
	_, _, err := c.s.Run(t.Context(), "inv", &verifierv1.RunRequest{CandidateRef: replay.Pointer(c.h, replay.WorktreeDir+"/"+replay.Seeded, replay.Commit), ConfigRef: cfg})
	if reason(err) != pluginv1.Reason_REASON_INVALID_ARGUMENT {
		t.Errorf("Run() with a template the owner did not approve = %v, want INVALID_ARGUMENT", err)
	}
	c.untouched(t)
	// Per-run arguments are not part of the approval: another selection of the same template runs.
	cfg2 := replay.Config(replay.Template(), replay.MachineID)
	cfg2.TestSelection.ChangedPaths = []string{"shop/other.py"}
	if _, _, err := c.s.Run(t.Context(), "inv", &verifierv1.RunRequest{CandidateRef: replay.Pointer(c.h, replay.WorktreeDir+"/"+replay.Clean, replay.Commit), ConfigRef: replay.ConfigRef(c.h, cfg2)}); err != nil {
		t.Errorf("Run() of the approved template with other arguments = %v, want it to run", err)
	}
}

// V1-AO: a dirty tree, or one not at the recorded commit, is refused before the machine is touched.
func TestV1AO_ADirtyTreeIsRefused(t *testing.T) {
	for _, tc := range []struct{ name, worktree, commit string }{
		{"uncommitted changes", "dirty", replay.Commit},
		{"the head moved past the recorded commit", "moved", replay.Commit},
		{"the recorded commit is not the head", replay.Seeded, replay.OtherCommit},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := newRemote(t)
			if _, err := c.run(t, tc.worktree, tc.commit); reason(err) != pluginv1.Reason_REASON_CONFLICT {
				t.Errorf("Run(%s) = %v, want CONFLICT", tc.worktree, err)
			}
			c.untouched(t)
		})
	}
}

// V1-AO: a sync or connection failure is inconclusive, never a pass; a required interactive sign-in is an escalation.
func TestV1AO_ASyncOrConnectionFailureIsInconclusiveNeverAPass(t *testing.T) {
	for _, tc := range []struct {
		name string
		step string
		err  error
		want pluginv1.Reason
	}{
		{"the connection fails", "lock", remote.ErrConnection, pluginv1.Reason_REASON_UPSTREAM_UNAVAILABLE},
		{"the sync fails", "sync", remote.ErrConnection, pluginv1.Reason_REASON_UPSTREAM_UNAVAILABLE},
		{"the connection drops during the run", "run", remote.ErrConnection, pluginv1.Reason_REASON_UPSTREAM_UNAVAILABLE},
		{"the machine asks for an interactive sign-in", "lock", remote.ErrSignIn, pluginv1.Reason_REASON_PERMISSION_DENIED},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := newRemote(t)
			c.fake.Fail = map[string]error{tc.step: tc.err}
			resp, err := c.run(t, replay.Clean, replay.Commit)
			if resp != nil || reason(err) != tc.want {
				t.Errorf("Run() = %v, %v, want FAILED %s and never a response", resp, err, tc.want)
			}
			if len(c.h.Emitted) != 0 {
				t.Errorf("a failed call emitted %d reports, want none", len(c.h.Emitted))
			}
			if c.fake.Locked() {
				t.Error("the machine's lock was left behind")
			}
		})
	}
}

// V1-AO: one run at a time on a machine, and a machine another process holds is refused.
func TestV1AO_OneRunAtATimePerMachine(t *testing.T) {
	c := newRemote(t)
	var wg sync.WaitGroup
	errs := make([]error, 12)
	for i := range errs {
		wg.Go(func() { _, errs[i] = c.run(t, replay.Seeded, replay.Commit) })
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Errorf("call %d = %v, want it to wait its turn and run", i, err)
		}
	}
	if _, _, runs := c.fake.Synced(); runs != len(errs) || c.fake.Overlapped() {
		t.Errorf("%d runs, overlapped %v; want %d one at a time", runs, c.fake.Overlapped(), len(errs))
	}
	held := newRemote(t)
	held.fake.Held = true
	if _, err := held.run(t, replay.Seeded, replay.Commit); reason(err) != pluginv1.Reason_REASON_CONFLICT {
		t.Errorf("Run() on a machine another process holds = %v, want CONFLICT", err)
	}
	held.untouched(t)
}

// V1-AO: the remote run returns findings and a receipt stating where and what ran, and the residual risk.
func TestV1AO_TheRemoteRunReturnsFindingsAndAReceipt(t *testing.T) {
	c := newRemote(t)
	resp, err := c.run(t, replay.Seeded, replay.Commit)
	if err != nil {
		t.Fatalf("Run() = %v", err)
	}
	if len(resp.GetItems()) != 1 || resp.GetItems()[0].GetLocation().GetPath() != replay.SeededFile {
		t.Errorf("items = %v, want the seeded failure", resp.GetItems())
	}
	if len(c.h.Emitted) != 1 {
		t.Fatalf("reports = %d, want exactly one", len(c.h.Emitted))
	}
	f := c.h.Emitted[0].GetFields()
	for key, want := range map[string]string{"remote_machine": replay.MachineID, "synced_commit": replay.Commit, "residual_risk": provider.ResidualRisk, "check": replay.Check} {
		if got := f[key].GetStringValue(); got != want {
			t.Errorf("report[%s] = %q, want %q", key, got, want)
		}
	}
	if f["tests_failed"].GetNumberValue() != 1 || f["command_sha256"].GetStringValue() == "" || f["findings"].GetNumberValue() != 1 {
		t.Errorf("report = %v, want tests_failed 1, findings 1 and the command digest", f)
	}
	files, _, _ := c.fake.Synced()
	if len(files) != len(replay.Tree(replay.Seeded)) {
		t.Errorf("synced %v, want the tree of the recorded commit", files)
	}
}

// V1-AO: the test selection maps changed files to tests; an unmapped change runs the full suite.
func TestV1AO_TheTestSelectionFillsItsSlotAndNeverSkipsAnUnmappedChange(t *testing.T) {
	var got [][]string
	c := newRemote(t)
	answer := c.fake.Answer
	c.fake.Answer = func(files map[string]string, j remote.Job) (command.Result, error) {
		got = append(got, j.Command.Args)
		return answer(files, j)
	}
	for _, changed := range [][]string{{"shop/pricing.py"}, {"shop/pricing.py", "README.md"}} {
		cfg := replay.Config(replay.Template(), replay.MachineID)
		cfg.TestSelection.ChangedPaths = changed
		if _, _, err := c.s.Run(t.Context(), "inv", &verifierv1.RunRequest{CandidateRef: replay.Pointer(c.h, replay.WorktreeDir+"/"+replay.Clean, replay.Commit), ConfigRef: replay.ConfigRef(c.h, cfg)}); err != nil {
			t.Fatalf("Run(%v) = %v", changed, err)
		}
	}
	last := func(a []string) string { return a[len(a)-1] }
	if len(got) != 2 || last(got[0]) != replay.SeededFile || last(got[1]) == replay.SeededFile {
		t.Errorf("argument arrays = %q, want the mapped test once and the full suite when a change maps to no rule", got)
	}
}

// The machine and the worktree root come from the launch configuration and decide where the sync deletes and which worktrees a
// pointer may name: a remote-command verifier with a directory that is not reserved for Numinance, or a root that is not a clean
// absolute directory, is never built.
func TestNew_RefusesAMachineOrRootThatIsNotAcceptable(t *testing.T) {
	for name, mutate := range map[string]func(*provider.Remote){
		"the root as the machine's directory":  func(r *provider.Remote) { r.Machine.Dir = "/" },
		"an empty machine directory":           func(r *provider.Remote) { r.Machine.Dir = "" },
		"a relative machine directory":         func(r *provider.Remote) { r.Machine.Dir = "tmp/numinance" },
		"a directory not named for Numinance":  func(r *provider.Remote) { r.Machine.Dir = "/home/ci" },
		"a relative worktree root":             func(r *provider.Remote) { r.Root = "work" },
		"the filesystem root as worktree root": func(r *provider.Remote) { r.Root = "/" },
	} {
		rem := &provider.Remote{Machine: replay.Machine(), Root: replay.WorktreeDir, Worktree: replay.Worktrees(), Endpoints: replay.Endpoints{}}
		mutate(rem)
		if s, err := provider.New(provider.Options{ID: provider.RemotePluginID, Digest: "sha256:0", Host: replay.NewHost(), Remote: rem}); err == nil || s != nil {
			t.Errorf("New(%s) = %v, %v, want no server", name, s, err)
		}
	}
}
