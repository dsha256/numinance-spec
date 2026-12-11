package remote

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/numinance/numinance-spec/plugins/official/verifier-command/command"
)

// Fake is a remote machine in memory for replay mode (ADR 0015): it holds the lock, records each sync as the files of the tree,
// and answers each run from a recording the test supplies. It also stands in for every failure of a real machine, and counts the
// runs in flight so a test can see that two never overlap.
type Fake struct {
	// Answer returns the result of a run on the synced files; nil answers exit 0 with no output.
	Answer func(files map[string]string, j Job) (command.Result, error)
	// Fail, when set, is returned by the step it names ("lock", "sync" or "run") instead of doing it.
	Fail map[string]error
	// Held makes Lock report another process holding the machine.
	Held bool

	mu       sync.Mutex
	locked   bool
	synced   map[string]string
	syncs    int
	runs     int
	inFlight atomic.Int32
	overlap  atomic.Bool
}

var _ Transport = (*Fake)(nil)

// Lock implements Transport.
func (f *Fake) Lock(_ context.Context, _ Machine) error {
	if err := f.Fail["lock"]; err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.Held || f.locked {
		return ErrBusy
	}
	f.locked = true
	return nil
}

// Unlock implements Transport.
func (f *Fake) Unlock(context.Context, Machine) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.locked = false
	return nil
}

// Sync implements Transport: it reads the tree as the machine would receive it.
func (f *Fake) Sync(_ context.Context, _ Machine, tree string) error {
	if err := f.Fail["sync"]; err != nil {
		return err
	}
	files := map[string]string{}
	err := filepath.WalkDir(tree, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, rerr := os.ReadFile(p) //nolint:gosec // a file of the exported tree
		if rerr != nil {
			return rerr
		}
		rel, _ := filepath.Rel(tree, p)
		files[filepath.ToSlash(rel)] = string(b)
		return nil
	})
	if err != nil {
		return fmt.Errorf("%w: %w", ErrConnection, err)
	}
	f.mu.Lock()
	f.synced, f.syncs = files, f.syncs+1
	f.mu.Unlock()
	return nil
}

// Run implements Transport.
func (f *Fake) Run(_ context.Context, _ Machine, j Job) (command.Result, error) {
	if f.inFlight.Add(1) > 1 {
		f.overlap.Store(true)
	}
	defer f.inFlight.Add(-1)
	if err := f.Fail["run"]; err != nil {
		return command.Result{}, err
	}
	f.mu.Lock()
	files := f.synced
	f.runs++
	f.mu.Unlock()
	if f.Answer == nil {
		return command.Result{}, nil
	}
	return f.Answer(files, j)
}

// Synced returns the files of the last sync, sorted, and how many syncs and runs the machine saw.
func (f *Fake) Synced() (files []string, syncs, runs int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for k := range f.synced {
		files = append(files, k)
	}
	sort.Strings(files)
	return files, f.syncs, f.runs
}

// Overlapped reports whether two runs were ever in flight at once.
func (f *Fake) Overlapped() bool { return f.overlap.Load() }

// Locked reports whether the lock is held now.
func (f *Fake) Locked() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.locked
}

// FakeWorktree is a Worktree in memory: each worktree path holds a head commit, a dirty flag and files.
type FakeWorktree struct {
	Trees map[string]FakeTree
}

// FakeTree is one worktree of FakeWorktree.
type FakeTree struct {
	Head  string
	Dirty bool
	Files map[string]string
}

// Export implements Worktree.
func (w FakeWorktree) Export(_ context.Context, p Pointer, dir string) error {
	commit := p.Commit
	t, ok := w.Trees[p.Worktree]
	if !ok {
		return fmt.Errorf("%w: no such worktree", ErrDirty)
	}
	if t.Dirty || t.Head != commit {
		return fmt.Errorf("%w: dirty or not at the recorded commit", ErrDirty)
	}
	for name, body := range t.Files {
		if !command.CleanPath(name) {
			return fmt.Errorf("%w: %q is not a clean path", ErrDirty, strings.ToValidUTF8(name, "?"))
		}
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			return err
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			return err
		}
	}
	return nil
}

// Reset heals the machine and forgets what it saw.
func (f *Fake) Reset() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.Fail, f.Held, f.locked, f.synced, f.syncs, f.runs = nil, false, false, nil, 0, 0
	f.overlap.Store(false)
}
