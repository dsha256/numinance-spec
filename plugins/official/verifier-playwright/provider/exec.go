package provider

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing/fstest"

	pyprovider "github.com/numinance/numinance-spec/plugins/official/verifier-python/provider"
)

// configName is the name the provider writes the binding's Playwright configuration under, at the root of the extracted tree. A
// candidate file of that name is replaced, so the only configuration Playwright reads is the binding's.
const configName = "numinance.playwright.config.mjs"

// Placeholders of the private paths in the command the digest is taken over.
const (
	placeholderConfig = "<config>"
	placeholderOutput = "<output>"
)

// command is the command the provider runs, with the private paths as placeholders: the installed Playwright of the candidate
// (npx never downloads), the binding's configuration, the JSON report on stdout, test.only refused, attachments in the
// provider's output directory.
func command(npx, config, output string) []string {
	return []string{npx, "--no-install", "playwright", "test", "--config", config, "--reporter=json", "--forbid-only", "--output", output}
}

// CommandDigest is the command_sha256 of the receipt: the sha256 of the command with "npx" for the executable and the private
// paths as placeholders, each argument followed by U+0000. A replay states the digest of the command it stands in for.
func CommandDigest() string {
	h := sha256.New()
	for _, a := range command("npx", placeholderConfig, placeholderOutput) {
		_, _ = h.Write([]byte(a))
		_, _ = h.Write([]byte{0})
	}
	return "sha256:" + hex.EncodeToString(h.Sum(nil))
}

// ExecRunner runs Playwright Test on the candidate. Playwright runs candidate code (the tests, the application they start), which
// the port allows only in a nested sandbox: a separate uid and its own namespaces, no access to the plugin or host channel or any
// inherited descriptor, no write access to the provider's files. The provider does not build that sandbox itself; the operator
// names a launcher that does (Nested), and the provider runs the command through it. Without one the check is UNAVAILABLE and
// candidate code never runs unnested.
//
// The run is bounded: a private temporary directory the provider creates and removes, no environment but PATH, a private HOME
// and CI=1, the config's timeout (default 5 minutes, at most 10), the whole process group killed at the deadline, and at most
// 8 MiB of report (more ends the call FAILED, never truncated).
type ExecRunner struct {
	// Nested is the absolute path of the operator's launcher of the nested sandbox. It is run as `Nested -- <command>`, in the
	// candidate tree, and must run the command under its own uid and namespaces. Empty: every run is UNAVAILABLE.
	Nested string
	// Dirs are the absolute directories that hold npx and node (a plugin host starts a provider with no PATH); they are the PATH of
	// the run.
	Dirs []string
}

// Run implements Runner.
func (r ExecRunner) Run(ctx context.Context, c Call) (Output, error) {
	if r.Nested == "" || !filepath.IsAbs(r.Nested) {
		return Output{}, fmt.Errorf("%w: no nested sandbox launcher: Playwright runs candidate code, which never runs unnested", ErrUnavailable)
	}
	npx, err := r.lookPath("npx")
	if err != nil {
		return Output{}, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	work, err := os.MkdirTemp("", "verifier-playwright")
	if err != nil {
		return Output{}, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	defer func() { _ = os.RemoveAll(work) }() // a private temporary directory
	tree, out, home := filepath.Join(work, "candidate"), filepath.Join(work, "output"), filepath.Join(work, "home")
	for _, d := range []string{tree, out, home} {
		if err := os.Mkdir(d, 0o700); err != nil {
			return Output{}, fmt.Errorf("%w: %w", ErrUnavailable, err)
		}
	}
	if resolved, err := filepath.EvalSymlinks(work); err == nil {
		tree, out, home = filepath.Join(resolved, "candidate"), filepath.Join(resolved, "output"), filepath.Join(resolved, "home")
	}
	data, err := c.Fetch(ctx)
	if err != nil {
		return Output{}, err
	}
	if err := pyprovider.Extract(data, tree); err != nil {
		return Output{}, fmt.Errorf("%w: %w", ErrCandidate, err)
	}
	cfg := filepath.Join(tree, configName)
	_ = os.Remove(cfg) // a candidate file of that name is replaced; Extract wrote regular files only
	if err := os.WriteFile(cfg, []byte(c.Config.Settings), 0o600); err != nil {
		return Output{}, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	ctx, cancel := context.WithTimeout(ctx, c.Config.Timeout())
	defer cancel()
	argv := append([]string{"--"}, command(npx, cfg, out)...)
	cmd := exec.CommandContext(ctx, r.Nested, argv...) //nolint:gosec // the operator's launcher, an absolute path named at start
	cmd.Dir = tree
	cmd.Env = []string{"PATH=" + strings.Join(r.absDirs(), string(os.PathListSeparator)), "HOME=" + home, "CI=1", "LANG=C.UTF-8"}
	isolate(cmd)
	var stdout limitWriter
	stdout.max = maxOutputBytes
	cmd.Stdout = &stdout
	runErr := cmd.Run()
	if stdout.over {
		return Output{}, ErrTooLarge
	}
	if ctx.Err() != nil {
		return Output{}, fmt.Errorf("%w: %w", ErrCrashed, ctx.Err())
	}
	code := 0
	var ee *exec.ExitError
	switch {
	case errors.As(runErr, &ee):
		code = ee.ExitCode()
	case runErr != nil:
		return Output{}, fmt.Errorf("%w: %w", ErrCrashed, runErr)
	}
	// The screenshots are read while the work directory exists: parseReport runs before Run's caller returns, so the output
	// directory is copied out as an in-memory file system of the images the report names.
	files, err := snapshot(out)
	if err != nil {
		return Output{}, err
	}
	return Output{Stdout: stdout.buf.Bytes(), ExitCode: code, Root: tree, OutputDir: out, Files: files}, nil
}

// limitWriter buffers up to max bytes and records that more was written; it never truncates silently.
type limitWriter struct {
	buf  bytes.Buffer
	max  int
	over bool
}

func (w *limitWriter) Write(p []byte) (int, error) {
	if w.buf.Len()+len(p) > w.max {
		w.over = true
		return 0, errors.New("output over the limit")
	}
	return w.buf.Write(p)
}

// lookPath finds name in the absolute Dirs, then on the PATH of this process; only a regular file with an execute bit counts.
func (r ExecRunner) lookPath(name string) (string, error) {
	for _, d := range r.absDirs() {
		p := filepath.Join(d, name)
		if fi, err := os.Stat(p); err == nil && fi.Mode().IsRegular() && fi.Mode().Perm()&0o111 != 0 {
			return p, nil
		}
	}
	if p, err := exec.LookPath(name); err == nil && filepath.IsAbs(p) {
		return p, nil
	}
	return "", fmt.Errorf("%s is not in the tool directories or on PATH", name)
}

func (r ExecRunner) absDirs() []string {
	var out []string
	for _, d := range r.Dirs {
		if filepath.IsAbs(d) {
			out = append(out, d)
		}
	}
	return out
}

// maxSnapshotBytes bounds the images copied out of the output directory in all.
const maxSnapshotBytes = 64 << 20

// snapshot copies the PNG images the tool wrote under dir into memory, so the parser can digest the ones the report names after
// the work directory is gone. Only regular files count (a link is never followed); more than 2*maxScreenshots images or more than
// maxSnapshotBytes in all is ErrTooLarge, and a file over maxScreenshotBytes is copied one byte over the bound so the parser
// refuses it.
func snapshot(dir string) (fstest.MapFS, error) {
	files := fstest.MapFS{}
	var total int64
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() || !strings.HasSuffix(p, ".png") {
			return err
		}
		if len(files) == 2*maxScreenshots {
			return fmt.Errorf("%w: more than %d images", ErrTooLarge, 2*maxScreenshots)
		}
		f, err := os.Open(p) //nolint:gosec // a file under the provider's own output directory, found by walking it
		if err != nil {
			return err
		}
		defer func() { _ = f.Close() }()
		b, err := io.ReadAll(io.LimitReader(f, maxScreenshotBytes+1))
		if err != nil {
			return err
		}
		if total += int64(len(b)); total > maxSnapshotBytes {
			return fmt.Errorf("%w: the images are over %d bytes in all", ErrTooLarge, maxSnapshotBytes)
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		files[filepath.ToSlash(rel)] = &fstest.MapFile{Data: b, Mode: 0o600}
		return nil
	})
	if err != nil {
		if errors.Is(err, ErrTooLarge) {
			return nil, err
		}
		return nil, fmt.Errorf("%w: %w", ErrCrashed, err)
	}
	return files, nil
}
