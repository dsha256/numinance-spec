package provider

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/numinance/numinance-spec/plugins/official/verifier-command/command"
	pyprovider "github.com/numinance/numinance-spec/plugins/official/verifier-python/provider"
)

// Errors a Runner returns that the Run handler maps to a status of the port.
var (
	// ErrUnavailable: the command cannot start (the program is not installed, or it runs candidate code and the nested sandbox
	// cannot be built). UNAVAILABLE.
	ErrUnavailable = errors.New("the command cannot start")
	// ErrCandidate: the candidate artifact is not an acceptable tree archive. INVALID_ARGUMENT.
	ErrCandidate = pyprovider.ErrCandidate
)

// maxCandidateBytes bounds the candidate archive, the host's own bound.
const maxCandidateBytes = 64 << 20

// Call is one local command run as the Run handler asks the Runner for it.
type Call struct {
	Check   string
	Command command.Command
	Timeout time.Duration
	// RunsCandidateCode is the template's flag: such a command runs only in the nested sandbox of the port.
	RunsCandidateCode bool
	// Env are the values of the allow-list from the provider's launch environment.
	Env map[string]string
	// CandidateDigest is the digest of the candidate the host verified.
	CandidateDigest string
	// Fetch returns the candidate archive; a replaying Runner never calls it.
	Fetch func(context.Context) ([]byte, error)
}

// Output is what a run produced.
type Output struct {
	Result   command.Result
	Replayed bool
}

// Runner runs a command on a candidate.
type Runner interface {
	Run(ctx context.Context, c Call) (Output, error)
}

// ExecRunner runs the command on the host, from the operator's tool directories, in a private directory it creates and
// removes, with an environment of PATH, a private HOME, LANG and the template's allow-list only, a timeout and a bounded output,
// in its own process group that is killed whole at the deadline. It starts the program with an argument array: there is no
// shell. It does not build the nested sandbox of the port itself: a template that runs candidate code runs only through the
// launcher the operator names (Nested, run as `Nested -- <program> <args>`), and without one it is UNAVAILABLE, so candidate code
// never runs unnested.
type ExecRunner struct {
	// Dirs are the absolute directories the operator named at launch (-tool-dir); the program is looked for there only.
	Dirs []string
	// Nested is the absolute path of the operator's launcher of the nested sandbox (a separate uid and namespaces, no inherited
	// descriptor, no write access to the provider). Empty: a template that runs candidate code is UNAVAILABLE.
	Nested string
}

// Run implements Runner.
func (r ExecRunner) Run(ctx context.Context, c Call) (Output, error) {
	if c.RunsCandidateCode && (r.Nested == "" || !filepath.IsAbs(r.Nested)) {
		return Output{}, fmt.Errorf("%w: no nested sandbox launcher: candidate code never runs unnested", ErrUnavailable)
	}
	program, err := r.lookPath(c.Command.Program)
	if err != nil {
		return Output{}, err
	}
	work, err := os.MkdirTemp("", "verifier-command")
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
	data, err := c.Fetch(ctx)
	if err != nil {
		return Output{}, err
	}
	if err := pyprovider.Extract(data, tree); err != nil {
		return Output{}, err
	}
	dir := filepath.Join(tree, filepath.FromSlash(c.Command.WorkingDir))
	if fi, err := os.Lstat(dir); err != nil || !fi.IsDir() {
		return Output{}, fmt.Errorf("%w: the working directory is not a directory of the candidate", ErrCandidate)
	}
	report := filepath.Join(out, "report.xml")
	ctx, cancel := context.WithTimeout(ctx, c.Timeout)
	defer cancel()
	argv := c.Command.Argv(program, report)
	if c.RunsCandidateCode {
		argv = append([]string{r.Nested, "--"}, argv...)
	}
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...) //nolint:gosec // a program found in the operator's tool directories, an argument array
	cmd.Dir = dir
	cmd.Env = []string{"PATH=" + joinDirs(r.Dirs), "HOME=" + home, "LANG=C.UTF-8"}
	for _, name := range c.Command.Env {
		if v, ok := c.Env[name]; ok {
			cmd.Env = append(cmd.Env, name+"="+v)
		}
	}
	isolate(cmd)
	stdout := &limitWriter{max: command.MaxOutputBytes}
	cmd.Stdout = stdout
	runErr := cmd.Run()
	if stdout.over {
		return Output{}, command.ErrTooLarge
	}
	if ctx.Err() != nil {
		return Output{}, fmt.Errorf("%w: %w", command.ErrTimeout, ctx.Err())
	}
	res := command.Result{Stdout: stdout.buf.Bytes()}
	var ee *exec.ExitError
	switch {
	case errors.As(runErr, &ee):
		res.ExitCode = ee.ExitCode()
	case runErr != nil:
		return Output{}, fmt.Errorf("%w: %w", command.ErrOutput, runErr)
	}
	if len(c.Command.Output) > 0 {
		b, err := readBounded(report)
		if err != nil {
			return Output{}, err
		}
		res.Report = b
	}
	return Output{Result: res}, nil
}

func readBounded(p string) ([]byte, error) {
	fi, err := os.Lstat(p)
	if err != nil || !fi.Mode().IsRegular() {
		return nil, fmt.Errorf("%w: the command wrote no report", command.ErrOutput)
	}
	if fi.Size() > command.MaxOutputBytes {
		return nil, command.ErrTooLarge
	}
	return os.ReadFile(p) //nolint:gosec // the report path of the private output directory
}

func (r ExecRunner) lookPath(name string) (string, error) {
	for _, d := range r.Dirs {
		if !filepath.IsAbs(d) {
			continue
		}
		p := filepath.Join(d, name)
		if fi, err := os.Stat(p); err == nil && fi.Mode().IsRegular() && fi.Mode().Perm()&0o111 != 0 {
			return p, nil
		}
	}
	return "", fmt.Errorf("%w: %s is not in the tool directories", ErrUnavailable, name)
}

func joinDirs(dirs []string) string {
	out := ""
	for _, d := range dirs {
		if !filepath.IsAbs(d) {
			continue
		}
		if out != "" {
			out += string(os.PathListSeparator)
		}
		out += d
	}
	return out
}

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
