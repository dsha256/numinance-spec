// Package remote is the transport of the remote-command verifier (verifier.proto, "Remote-command verifier since 1.4.0"): it
// checks the work unit's worktree, exports the tree of the recorded commit, and drives one machine through a Transport: take
// the machine's lock, sync the tree into the directory reserved for Numinance, run the fixed command there and fetch its report.
// The machine's address and key reach it only as an Endpoint the provider resolved from a broker-issued handle.
package remote

import (
	"context"
	"errors"
	"fmt"
	"path"
	"regexp"

	"github.com/numinance/numinance-spec/plugins/official/verifier-command/command"
)

// Errors a Run maps to a status of the port. Each one ends the call FAILED: none of them is ever a pass.
var (
	// ErrDirty: the worktree has changes, or its head is not the recorded commit. CONFLICT.
	ErrDirty = errors.New("the worktree is not clean at the recorded commit")
	// ErrBusy: another run holds the machine. CONFLICT.
	ErrBusy = errors.New("the remote machine is running another job")
	// ErrConnection: the machine could not be reached, or a sync did not complete. UNAVAILABLE: inconclusive, never a pass.
	ErrConnection = errors.New("the remote machine could not be reached or synced")
	// ErrSignIn: the machine asked for an interactive sign-in. PERMISSION_DENIED, which the verification context escalates.
	ErrSignIn = errors.New("the remote machine requires an interactive sign-in")
)

var (
	commitRe = regexp.MustCompile(`^[0-9a-f]{40}([0-9a-f]{24})?$`)
	hostRe   = regexp.MustCompile(`^[a-z0-9]([a-z0-9.-]{0,251}[a-z0-9])?$`)
	userRe   = regexp.MustCompile(`^[a-z_][a-z0-9_-]{0,31}$`)
	idRe     = regexp.MustCompile(`^[a-z][a-z0-9-]{0,62}$`)
	// reservedRe is the last segment of the directory reserved for Numinance on a machine: it names Numinance, so a launch
	// configuration can never point the sync's delete or the output reset at a directory of something else.
	reservedRe = regexp.MustCompile(`^numinance([._-][a-z0-9._-]{0,63})?$`)
)

// Endpoint is how to reach one machine: what the broker's handle resolves to. It is held by the provider process only, for one
// call, and is never logged, recorded or passed to the command.
type Endpoint struct {
	Host string
	Port uint32
	User string
	// IdentityFile and KnownHostsFile are absolute paths of files the broker materialised for the handle; they are removed when
	// the release function of Endpoints.Resolve runs.
	IdentityFile, KnownHostsFile string
}

// Validate checks an endpoint before any process sees it.
func (e Endpoint) Validate() error {
	if !hostRe.MatchString(e.Host) || e.Port < 1 || e.Port > 65535 || !userRe.MatchString(e.User) || !absClean(e.IdentityFile) || !absClean(e.KnownHostsFile) {
		return fmt.Errorf("%w: the endpoint the handle resolved to is not acceptable", ErrConnection)
	}
	return nil
}

// Endpoints resolves a credential handle of the intent verifier.remote.<machine> to the endpoint of the machine. The broker issues
// the handle to the reviewer-identity run only; the release function removes what was materialised.
type Endpoints interface {
	Resolve(ctx context.Context, handle string) (Endpoint, func(), error)
}

// Machine is the remote test machine the provider was launched for, from the operator's launch configuration.
type Machine struct {
	// ID is the machine id of RemoteTarget; the credential intent is verifier.remote.<ID>.
	ID string
	// Host and Port are what the manifest declares as the one network intent; the endpoint a handle resolves to must equal them.
	Host string
	Port uint32
	// Dir is the absolute directory reserved for Numinance on the machine: the tree is synced to Dir/tree, the report is written
	// under Dir/out, and Dir/lock is the machine's lock.
	Dir string
}

// Validate checks a machine of the launch configuration before anything reaches it: the directory is where the sync deletes and
// the output directory is reset, so it must be absolute, clean, not the root and end in a segment that names Numinance.
func (m Machine) Validate() error {
	switch {
	case !idRe.MatchString(m.ID):
		return errors.New("machine: the id is not a machine id")
	case !hostRe.MatchString(m.Host) || m.Port < 1 || m.Port > 65535:
		return errors.New("machine: the host or port is not acceptable")
	case !absClean(m.Dir) || m.Dir == "/" || !reservedRe.MatchString(path.Base(m.Dir)):
		return errors.New("machine: the directory is not a clean absolute directory reserved for Numinance (its last segment is numinance)")
	}
	return nil
}

// Intent is the credential intent of the machine.
func (m Machine) Intent() string { return "verifier.remote." + m.ID }

// Job is one run on the machine.
type Job struct {
	// Tree is the local directory holding the exported tree of the commit.
	Tree    string
	Command command.Command
	// Env are the values of the template's environment allow-list, from the provider's launch environment.
	Env     map[string]string
	Timeout int
}

// Transport reaches one machine. Lock is exclusive across every provider process that shares the machine; Unlock is called once
// for every successful Lock. A lock left behind by a provider that crashed while holding it keeps the machine busy (CONFLICT)
// until an operator removes it: it is never broken automatically, since a lock that only looks stale may belong to a run.
type Transport interface {
	Lock(ctx context.Context, m Machine) error
	Sync(ctx context.Context, m Machine, tree string) error
	Run(ctx context.Context, m Machine, j Job) (command.Result, error)
	Unlock(ctx context.Context, m Machine) error
}

// Runner runs jobs on one machine, one at a time: an in-process lock orders the calls of this provider and the Transport's lock
// excludes every other process.
type Runner struct {
	Machine Machine
	slot    chan struct{}
}

// NewRunner returns the runner of one machine; a machine that fails Validate has none.
func NewRunner(m Machine) (*Runner, error) {
	if err := m.Validate(); err != nil {
		return nil, err
	}
	return &Runner{Machine: m, slot: make(chan struct{}, 1)}, nil
}

// Run locks the machine, syncs the tree, runs the job and unlocks. A lock held by another process is ErrBusy and nothing is
// synced; a failed sync never runs the command.
func (r *Runner) Run(ctx context.Context, t Transport, j Job) (command.Result, error) {
	select {
	case r.slot <- struct{}{}:
	case <-ctx.Done():
		return command.Result{}, ctx.Err()
	}
	defer func() { <-r.slot }()
	if err := t.Lock(ctx, r.Machine); err != nil {
		return command.Result{}, err
	}
	// The unlock outlives a cancelled call: a lock left behind would block the machine for every later run.
	defer func() { _ = t.Unlock(context.WithoutCancel(ctx), r.Machine) }()
	if err := t.Sync(ctx, r.Machine, j.Tree); err != nil {
		return command.Result{}, err
	}
	return t.Run(ctx, r.Machine, j)
}
