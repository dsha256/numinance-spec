package remote

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha1" //nolint:gosec // git object ids of a SHA-1 repository, compared, never trusted as a signature
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/numinance/numinance-spec/plugins/official/verifier-command/command"
)

// Pointer is the candidate of a remote-command verifier: what the host writes for the work unit, never the author. It names the
// worktree, the git directory the host created for it and the commit recorded for it. The git directory comes from the pointer,
// never from the worktree's .git file, which the author can rewrite.
type Pointer struct {
	Version  int    `json:"version"`
	Worktree string `json:"worktree"`
	GitDir   string `json:"git_dir"`
	Commit   string `json:"commit"`
}

// MaxPointerBytes bounds the candidate pointer.
const MaxPointerBytes = 4 << 10

// ParsePointer decodes and validates a pointer: version 1, a clean absolute worktree and git directory under root, neither inside
// the other, and a full commit id.
func ParsePointer(b []byte, root string) (Pointer, error) {
	var p Pointer
	if len(b) > MaxPointerBytes {
		return p, fmt.Errorf("the pointer is over %d bytes", MaxPointerBytes)
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&p); err != nil {
		return p, fmt.Errorf("pointer: %w", err)
	}
	if dec.More() {
		return p, errors.New("pointer: a trailing document")
	}
	if p.Version != 1 || !commitRe.MatchString(p.Commit) || !absClean(p.Worktree) || !within(root, p.Worktree) {
		return p, fmt.Errorf("pointer: not version 1, not a full commit id, or a worktree outside %s", root)
	}
	// A git directory inside the worktree is one the author's tree supplies; one that holds the worktree is not a git directory.
	if !absClean(p.GitDir) || !within(root, p.GitDir) || p.GitDir == p.Worktree || within(p.Worktree, p.GitDir) || within(p.GitDir, p.Worktree) {
		return p, fmt.Errorf("pointer: the git directory is not under %s, or is inside the worktree", root)
	}
	return p, nil
}

func absClean(p string) bool {
	return p != "" && filepath.IsAbs(p) && filepath.Clean(p) == p && !strings.ContainsAny(p, "\x00\n\r'\"\\ ")
}

func within(root, p string) bool {
	if !absClean(root) {
		return false
	}
	rel, err := filepath.Rel(root, p)
	return err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, "../")
}

// Worktree checks a worktree and exports the tree of its commit.
type Worktree interface {
	// Export refuses a worktree with any change (tracked, staged or untracked) or whose head is not the pointer's commit, with
	// ErrDirty; otherwise it writes the tree of the commit into dir, which exists and is empty.
	Export(ctx context.Context, p Pointer, dir string) error
}

// Bounds of an export.
const (
	maxListBytes   = 64 << 20
	maxExportBytes = 1 << 30
	maxLinkBytes   = 4 << 10
)

// Git is the Worktree of the system git, run as an argument array with a fixed environment. It runs no code of the repository:
// it uses only plumbing that runs no filter, hook, fsmonitor or pager (rev-parse, ls-tree, ls-files, cat-file --batch), never
// status, diff or archive, whose clean and smudge filters a repository's config names; it decides cleanliness by hashing the
// worktree's files itself; and it reads objects with lazy fetching and every transport off. The repository's config is still read
// (git has no switch to skip it), so nothing it uses consults a config key that starts a program.
type Git struct {
	// Path is the absolute path of git.
	Path string
}

func (g Git) command(ctx context.Context, p Pointer, args ...string) *exec.Cmd {
	argv := make([]string, 0, 13+len(args))
	argv = append(argv,
		"--no-pager", "--git-dir="+p.GitDir, "--work-tree="+p.Worktree,
		"-c", "core.fsmonitor=false", "-c", "core.untrackedCache=false", "-c", "core.hooksPath="+os.DevNull,
		"-c", "protocol.allow=never", "-c", "core.quotePath=false",
	)
	cmd := exec.CommandContext(ctx, g.Path, append(argv, args...)...) //nolint:gosec // a fixed binary and an argument array
	cmd.Dir = p.Worktree
	cmd.Env = []string{
		"GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=" + os.DevNull, "GIT_ATTR_NOSYSTEM=1", "GIT_NO_LAZY_FETCH=1",
		"GIT_NO_REPLACE_OBJECTS=1", "GIT_OPTIONAL_LOCKS=0", "GIT_TERMINAL_PROMPT=0", "GIT_PAGER=cat", "PAGER=cat", "LANG=C",
	}
	return cmd
}

func (g Git) output(ctx context.Context, p Pointer, args ...string) ([]byte, error) {
	cmd := g.command(ctx, p, args...)
	out := &limitBuffer{max: maxListBytes}
	cmd.Stdout = out
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("git %s: %w", args[0], err)
	}
	if out.over {
		return nil, fmt.Errorf("git %s: the output is over the limit", args[0])
	}
	return out.buf.Bytes(), nil
}

// entry is one entry of a tree or of the index.
type entry struct {
	mode, oid, path string
}

// Export implements Worktree.
func (g Git) Export(ctx context.Context, p Pointer, dir string) error {
	head, err := g.output(ctx, p, "rev-parse", "--verify", "--end-of-options", "HEAD^{commit}")
	if err != nil {
		return fmt.Errorf("%w: %w", ErrDirty, err)
	}
	if strings.TrimSpace(string(head)) != p.Commit {
		return fmt.Errorf("%w: the head is not the recorded commit", ErrDirty)
	}
	tree, err := g.tree(ctx, p)
	if err != nil {
		return err
	}
	if err := g.indexMatches(ctx, p, tree); err != nil {
		return err
	}
	untracked, err := g.output(ctx, p, "ls-files", "-z", "--others", "--exclude-standard")
	if err != nil {
		return fmt.Errorf("%w: %w", ErrDirty, err)
	}
	if len(untracked) != 0 {
		return fmt.Errorf("%w: the worktree has untracked files", ErrDirty)
	}
	if err := worktreeMatches(p.Worktree, tree); err != nil {
		return err
	}
	return g.write(ctx, p, tree, dir)
}

// tree lists the recorded commit's tree, every path checked.
func (g Git) tree(ctx context.Context, p Pointer) ([]entry, error) {
	out, err := g.output(ctx, p, "ls-tree", "-r", "-z", "--full-tree", "--end-of-options", p.Commit)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrDirty, err)
	}
	var tree []entry
	for rec := range strings.SplitSeq(strings.TrimSuffix(string(out), "\x00"), "\x00") {
		if rec == "" {
			continue
		}
		meta, name, ok := strings.Cut(rec, "\t")
		f := strings.Fields(meta)
		if !ok || len(f) != 3 || !command.CleanPath(name) || name == ".git" || strings.HasPrefix(name, ".git/") {
			return nil, fmt.Errorf("export: the tree holds an entry that is not a clean path")
		}
		tree = append(tree, entry{mode: f[0], oid: f[2], path: name})
	}
	return tree, nil
}

// indexMatches refuses a staged change: the index must hold exactly the tree's entries, at stage 0.
func (g Git) indexMatches(ctx context.Context, p Pointer, tree []entry) error {
	out, err := g.output(ctx, p, "ls-files", "-z", "--stage")
	if err != nil {
		return fmt.Errorf("%w: %w", ErrDirty, err)
	}
	var index []entry
	for rec := range strings.SplitSeq(strings.TrimSuffix(string(out), "\x00"), "\x00") {
		if rec == "" {
			continue
		}
		meta, name, ok := strings.Cut(rec, "\t")
		f := strings.Fields(meta)
		if !ok || len(f) != 3 || f[2] != "0" {
			return fmt.Errorf("%w: the index has a staged or conflicted entry", ErrDirty)
		}
		index = append(index, entry{mode: f[0], oid: f[1], path: name})
	}
	want := make(map[entry]bool, len(tree))
	for _, e := range tree {
		want[e] = true
	}
	if len(index) != len(want) {
		return fmt.Errorf("%w: the index is not the recorded commit", ErrDirty)
	}
	for _, e := range index {
		if !want[e] {
			return fmt.Errorf("%w: the index is not the recorded commit", ErrDirty)
		}
	}
	return nil
}

// worktreeMatches hashes every tracked file of the worktree as git would store it, with no filter, and compares it with the tree.
// A file a filter or an end-of-line conversion changes on checkout reads as changed: the tree is refused, never passed.
func worktreeMatches(worktree string, tree []entry) error {
	root, err := os.OpenRoot(worktree)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrDirty, err)
	}
	defer func() { _ = root.Close() }()
	for _, e := range tree {
		if err := matches(root, e); err != nil {
			return fmt.Errorf("%w: %s: %w", ErrDirty, e.path, err)
		}
	}
	return nil
}

func matches(root *os.Root, e entry) error {
	fi, err := root.Lstat(e.path)
	if err != nil {
		return err
	}
	switch e.mode {
	case "160000":
		// A submodule: the export holds an empty directory, as git archive does; its content is not the commit's.
		if !fi.IsDir() {
			return errors.New("a submodule that is not a directory")
		}
		return nil
	case "120000":
		if fi.Mode()&fs.ModeSymlink == 0 {
			return errors.New("not a symbolic link")
		}
		target, err := root.Readlink(e.path)
		if err != nil {
			return err
		}
		return sameObject(e.oid, strings.NewReader(target), int64(len(target)))
	case "100644", "100755":
		if !fi.Mode().IsRegular() || (fi.Mode().Perm()&0o100 != 0) != (e.mode == "100755") {
			return errors.New("not a regular file of the recorded mode")
		}
		f, err := root.Open(e.path)
		if err != nil {
			return err
		}
		defer func() { _ = f.Close() }()
		return sameObject(e.oid, f, fi.Size())
	}
	return fmt.Errorf("an entry of mode %s", e.mode)
}

// sameObject reports whether the blob of size bytes read from r has the object id oid (SHA-1 or SHA-256 by its length).
func sameObject(oid string, r io.Reader, size int64) error {
	var h hash.Hash
	switch len(oid) {
	case 40:
		h = sha1.New() //nolint:gosec // a git object id
	case 64:
		h = sha256.New()
	default:
		return errors.New("an object id of an unknown format")
	}
	_, _ = fmt.Fprintf(h, "blob %d\x00", size)
	if n, err := io.Copy(h, io.LimitReader(r, size+1)); err != nil || n != size {
		return errors.New("the file changed while it was read")
	}
	if hex.EncodeToString(h.Sum(nil)) != oid {
		return errors.New("the content is not the recorded one")
	}
	return nil
}

// write streams the tree's blobs out of cat-file --batch, which applies no filter, into dir. Every write goes through an
// os.Root, so no entry lands outside dir.
func (g Git) write(ctx context.Context, p Pointer, tree []entry, dir string) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return fmt.Errorf("export: %w", err)
	}
	defer func() { _ = root.Close() }()
	var blobs []entry
	for _, e := range tree {
		if e.mode == "160000" {
			if err := root.MkdirAll(e.path, 0o700); err != nil {
				return fmt.Errorf("export: %w", err)
			}
			continue
		}
		blobs = append(blobs, e)
	}
	if len(blobs) == 0 {
		return nil
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	cmd := g.command(ctx, p, "cat-file", "--batch")
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return fmt.Errorf("export: %w", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("export: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("export: %w", err)
	}
	fed := make(chan struct{})
	go func() {
		defer close(fed)
		defer func() { _ = stdin.Close() }()
		w := bufio.NewWriter(stdin)
		for _, e := range blobs {
			if _, err := w.WriteString(e.oid + "\n"); err != nil {
				return
			}
		}
		_ = w.Flush()
	}()
	werr := writeBlobs(root, bufio.NewReader(stdout), blobs)
	if werr != nil {
		cancel()
	}
	<-fed
	if err := cmd.Wait(); werr == nil && err != nil {
		werr = err
	}
	if werr != nil {
		return fmt.Errorf("export: %w", werr)
	}
	return nil
}

func writeBlobs(root *os.Root, r *bufio.Reader, blobs []entry) error {
	var total int64
	for _, e := range blobs {
		header, err := r.ReadString('\n')
		if err != nil {
			return err
		}
		f := strings.Fields(header)
		if len(f) != 3 || f[0] != e.oid || f[1] != "blob" {
			return fmt.Errorf("cat-file answered %q for %s", strings.TrimSpace(header), e.oid)
		}
		size, err := strconv.ParseInt(f[2], 10, 64)
		if err != nil || size < 0 {
			return errors.New("cat-file answered a bad size")
		}
		if total += size; total > maxExportBytes {
			return errors.New("the tree is over the export limit")
		}
		if err := root.MkdirAll(path.Dir(e.path), 0o700); err != nil {
			return err
		}
		if err := writeBlob(root, r, e, size); err != nil {
			return err
		}
		if b, err := r.ReadByte(); err != nil || b != '\n' {
			return errors.New("cat-file output is out of step")
		}
	}
	return nil
}

func writeBlob(root *os.Root, r io.Reader, e entry, size int64) error {
	if e.mode == "120000" {
		if size > maxLinkBytes {
			return errors.New("a symbolic link target is over the limit")
		}
		target := make([]byte, size)
		if _, err := io.ReadFull(r, target); err != nil {
			return err
		}
		return root.Symlink(string(target), e.path)
	}
	perm := os.FileMode(0o600)
	if e.mode == "100755" {
		perm = 0o700
	}
	f, err := root.OpenFile(e.path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
	if err != nil {
		return err
	}
	if _, err := io.CopyN(f, r, size); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

type limitBuffer struct {
	buf  bytes.Buffer
	max  int
	over bool
}

func (w *limitBuffer) Write(p []byte) (int, error) {
	if w.buf.Len()+len(p) > w.max {
		w.over = true
		return 0, errors.New("output over the limit")
	}
	return w.buf.Write(p)
}
