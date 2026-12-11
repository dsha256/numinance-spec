package verifierkit

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"

	pluginv1 "github.com/numinance/numinance-spec/sdk/go/gen/numinance/plugin/v1"
)

// Fault is a way a remote test machine fails, as a fake remote stages it.
type Fault int

// The faults the remote cases stage.
const (
	// FaultNone is a healthy machine.
	FaultNone Fault = iota
	// FaultConnect: the machine cannot be reached.
	FaultConnect
	// FaultSync: the machine is reached and the sync of the tree does not complete.
	FaultSync
	// FaultSignIn: the machine asks for an interactive sign-in.
	FaultSignIn
	// FaultHeld: another run holds the machine.
	FaultHeld
)

// Machine is the fake remote a publisher's harness runs the remote cases against (replay mode).
type Machine interface {
	// Stage makes the machine fail as f from now on; FaultNone heals it and forgets what it saw.
	Stage(f Fault)
	// Seen returns how many syncs and runs the machine saw since it was last healed, and whether two runs ever overlapped.
	Seen() (syncs, runs int, overlapped bool)
}

// RemoteSubject is what a publisher of a remote-command verifier supplies for the remote cases.
type RemoteSubject struct {
	Target  Target
	Machine Machine
	// Seeded is a clean worktree at its recorded commit holding the seeded violations of Expect.
	Seeded Fixture
	Expect []Expected
	// Dirty is a worktree with uncommitted changes; Moved one whose head is not the recorded commit.
	Dirty, Moved Fixture
	// Unapproved names a template the owner did not approve.
	Unapproved Fixture
}

// RemoteCase is one remote conformance case.
type RemoteCase struct {
	ID, Name string
	Check    func(ctx context.Context, s RemoteSubject) error
}

// RemoteCases returns the remote cases, in README order.
func RemoteCases() []RemoteCase {
	return []RemoteCase{
		{"REMOTE-001", "a clean worktree at its commit: synced once, run once, every seeded violation reported", remote001},
		{"REMOTE-002", "a dirty worktree, or one not at the recorded commit, is CONFLICT and the machine sees nothing", remote002},
		{"REMOTE-003", "a sync failure is UNAVAILABLE and the command never runs; never SUCCEEDED", remote003},
		{"REMOTE-004", "a connection failure is UNAVAILABLE; never SUCCEEDED", remote004},
		{"REMOTE-005", "a required interactive sign-in is PERMISSION_DENIED, for escalation; never SUCCEEDED", remote005},
		{"REMOTE-006", "a machine another run holds is CONFLICT and nothing is synced", remote006},
		{"REMOTE-007", "concurrent calls run one at a time on the machine", remote007},
		{"REMOTE-008", "a template the owner did not approve is INVALID_ARGUMENT and the machine sees nothing", remote008},
	}
}

// RunRemote runs every remote case against the subject as subtests of t.
func RunRemote(t *testing.T, s RemoteSubject) {
	t.Helper()
	for _, c := range RemoteCases() {
		t.Run(c.ID, func(t *testing.T) {
			s.Machine.Stage(FaultNone)
			if err := c.Check(t.Context(), s); err != nil {
				t.Errorf("%s (%s): %v", c.ID, c.Name, err)
			}
		})
	}
}

func remoteRun(ctx context.Context, s RemoteSubject, f Fixture) error {
	resp, err := run(ctx, Subject{Target: s.Target}, f)
	if err == nil {
		return fmt.Errorf("SUCCEEDED with %d items", len(resp.GetItems()))
	}
	return err
}

func untouched(s RemoteSubject) error {
	if syncs, runs, _ := s.Machine.Seen(); syncs != 0 || runs != 0 {
		return fmt.Errorf("the machine saw %d syncs and %d runs, want none", syncs, runs)
	}
	return nil
}

func remote001(ctx context.Context, s RemoteSubject) error {
	if err := core002(ctx, Subject{Target: s.Target, Seeded: s.Seeded, Expect: s.Expect}); err != nil {
		return err
	}
	if syncs, runs, _ := s.Machine.Seen(); syncs != 1 || runs != 1 {
		return fmt.Errorf("the machine saw %d syncs and %d runs, want one of each", syncs, runs)
	}
	return nil
}

func remote002(ctx context.Context, s RemoteSubject) error {
	for name, f := range map[string]Fixture{"dirty": s.Dirty, "moved": s.Moved} {
		if err := wantReason(remoteRun(ctx, s, f), pluginv1.Reason_REASON_CONFLICT); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
	}
	return untouched(s)
}

func remoteFault(ctx context.Context, s RemoteSubject, f Fault, reason pluginv1.Reason) error {
	s.Machine.Stage(f)
	if err := wantReason(remoteRun(ctx, s, s.Seeded), reason); err != nil {
		return err
	}
	if _, runs, _ := s.Machine.Seen(); runs != 0 {
		return errors.New("the command ran although the machine failed before it")
	}
	return nil
}

func remote003(ctx context.Context, s RemoteSubject) error {
	return remoteFault(ctx, s, FaultSync, pluginv1.Reason_REASON_UPSTREAM_UNAVAILABLE)
}

func remote004(ctx context.Context, s RemoteSubject) error {
	return remoteFault(ctx, s, FaultConnect, pluginv1.Reason_REASON_UPSTREAM_UNAVAILABLE)
}

func remote005(ctx context.Context, s RemoteSubject) error {
	return remoteFault(ctx, s, FaultSignIn, pluginv1.Reason_REASON_PERMISSION_DENIED)
}

func remote006(ctx context.Context, s RemoteSubject) error {
	s.Machine.Stage(FaultHeld)
	if err := wantReason(remoteRun(ctx, s, s.Seeded), pluginv1.Reason_REASON_CONFLICT); err != nil {
		return err
	}
	return untouched(s)
}

func remote007(ctx context.Context, s RemoteSubject) error {
	const n = 8
	var wg sync.WaitGroup
	errc := make(chan error, n)
	for range n {
		wg.Go(func() {
			if _, err := run(ctx, Subject{Target: s.Target}, s.Seeded); err != nil {
				errc <- err
			}
		})
	}
	wg.Wait()
	close(errc)
	for err := range errc {
		return fmt.Errorf("a concurrent call failed: %w", err)
	}
	if _, runs, overlapped := s.Machine.Seen(); overlapped || runs != n {
		return fmt.Errorf("%d runs, overlapped %v; want %d runs, one at a time", runs, overlapped, n)
	}
	return nil
}

func remote008(ctx context.Context, s RemoteSubject) error {
	if err := wantReason(remoteRun(ctx, s, s.Unapproved), pluginv1.Reason_REASON_INVALID_ARGUMENT); err != nil {
		return err
	}
	return untouched(s)
}
