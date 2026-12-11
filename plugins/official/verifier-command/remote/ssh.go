package remote

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/numinance/numinance-spec/plugins/official/verifier-command/command"
)

// SSH is the Transport over the system ssh and rsync binaries, each started as an argument array with an environment built from
// nothing: no agent socket, no user configuration, no forwarding, no prompt. The endpoint comes from Endpoint, which the
// provider resolved from the broker's handle for this call; nothing of the candidate, the config or the author's harness names
// the address or the key.
type SSH struct {
	// SSHPath and RsyncPath are absolute paths of the binaries, from the launch configuration.
	SSHPath, RsyncPath string
	Endpoint           Endpoint
	// Exec runs one process; nil is the real one. Tests replace it.
	Exec func(ctx context.Context, argv []string, stdout, stderr *bytes.Buffer) (int, error)
}

// sshOptions are the options of every ssh call: the user's configuration file is not read, only the materialised key is
// offered, the host key must be in the materialised known_hosts file, a prompt is never shown (an interactive sign-in fails and
// is reported), and nothing is forwarded.
func (s SSH) sshOptions() []string {
	e := s.Endpoint
	return []string{
		"-F", os.DevNull, "-T", "-a", "-x", "-p", strconv.FormatUint(uint64(e.Port), 10),
		"-i", e.IdentityFile, "-l", e.User,
		"-o", "BatchMode=yes", "-o", "IdentitiesOnly=yes", "-o", "IdentityAgent=none", "-o", "StrictHostKeyChecking=yes",
		"-o", "UserKnownHostsFile=" + e.KnownHostsFile, "-o", "GlobalKnownHostsFile=" + os.DevNull, "-o", "UpdateHostKeys=no",
		"-o", "ClearAllForwardings=yes", "-o", "PermitLocalCommand=no", "-o", "ProxyCommand=none", "-o", "ProxyJump=none",
		"-o", "ControlMaster=no", "-o", "ControlPath=none", "-o", "PasswordAuthentication=no",
		"-o", "KbdInteractiveAuthentication=no", "-o", "ConnectTimeout=20", "-o", "ServerAliveInterval=15",
	}
}

// Quote is the POSIX shell quoting of one argument: ssh hands its command to the remote user's shell as one string, so every
// element is quoted and no element is ever interpreted.
func Quote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

func (s SSH) remote(ctx context.Context, words []string) (int, []byte, []byte, error) {
	quoted := make([]string, len(words))
	for i, w := range words {
		quoted[i] = Quote(w)
	}
	argv := append(append([]string{s.SSHPath}, s.sshOptions()...), "--", s.Endpoint.Host, strings.Join(quoted, " "))
	var out, errb bytes.Buffer
	code, err := s.exec(ctx, argv, &out, &errb)
	return code, out.Bytes(), errb.Bytes(), err
}

func (s SSH) exec(ctx context.Context, argv []string, stdout, stderr *bytes.Buffer) (int, error) {
	if s.Exec != nil {
		return s.Exec(ctx, argv, stdout, stderr)
	}
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...) //nolint:gosec // absolute binaries from the launch configuration, argument arrays
	cmd.Env = []string{"PATH=/usr/bin:/bin", "LANG=C", "HOME=" + os.TempDir()}
	so := &limitWriter{buf: stdout, max: command.MaxOutputBytes}
	cmd.Stdout = so
	cmd.Stderr = &limitWriter{buf: stderr, max: 64 << 10}
	cmd.WaitDelay = 5 * time.Second
	err := cmd.Run()
	if so.over {
		return 0, command.ErrTooLarge
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return ee.ExitCode(), nil
	}
	return 0, err
}

// classify turns an ssh exit into an error: 255 is ssh's own failure, an interactive sign-in when the server offered only a
// method BatchMode refuses, else a connection failure.
func classify(code int, stderr []byte, err error) error {
	if errors.Is(err, command.ErrTooLarge) {
		return err
	}
	if err != nil {
		return fmt.Errorf("%w: %w", ErrConnection, err)
	}
	if code != 255 {
		return nil
	}
	e := strings.ToLower(string(stderr))
	if strings.Contains(e, "permission denied") || strings.Contains(e, "keyboard-interactive") || strings.Contains(e, "password") || strings.Contains(e, "verification code") {
		return ErrSignIn
	}
	return ErrConnection
}

// Lock implements Transport: mkdir is atomic on the machine, so one process holds Dir/lock. A lock a crashed provider left is
// removed by an operator (rmdir Dir/lock on the machine), never by a provider.
func (s SSH) Lock(ctx context.Context, m Machine) error {
	code, _, stderr, err := s.remote(ctx, []string{"mkdir", "-p", "--", m.Dir})
	if cerr := classify(code, stderr, err); cerr != nil {
		return cerr
	}
	if code != 0 {
		return fmt.Errorf("%w: the reserved directory could not be made", ErrConnection)
	}
	code, _, stderr, err = s.remote(ctx, []string{"mkdir", "--", path.Join(m.Dir, "lock")})
	if cerr := classify(code, stderr, err); cerr != nil {
		return cerr
	}
	if code != 0 {
		return ErrBusy
	}
	return nil
}

// Unlock implements Transport.
func (s SSH) Unlock(ctx context.Context, m Machine) error {
	code, _, stderr, err := s.remote(ctx, []string{"rmdir", "--", path.Join(m.Dir, "lock")})
	if cerr := classify(code, stderr, err); cerr != nil {
		return cerr
	}
	if code != 0 {
		return fmt.Errorf("%w: the lock could not be removed", ErrConnection)
	}
	return nil
}

// Sync implements Transport: rsync of the exported tree into Dir/tree, deleting what the tree does not hold, over ssh with the
// same options. rsync splits -e at spaces, so every element of that command is checked to hold none.
func (s SSH) Sync(ctx context.Context, m Machine, tree string) error {
	rsh := append([]string{s.SSHPath}, s.sshOptions()...)
	if slices.ContainsFunc(rsh, func(w string) bool { return strings.ContainsAny(w, " \t'\"\\") }) {
		return fmt.Errorf("%w: a path of the transport holds a space or a quote", ErrConnection)
	}
	argv := []string{s.RsyncPath, "--recursive", "--links", "--times", "--delete", "--checksum", "--protect-args", "--no-owner", "--no-group",
		"-e", strings.Join(rsh, " "), "--", strings.TrimSuffix(tree, "/") + "/", s.Endpoint.Host + ":" + path.Join(m.Dir, "tree") + "/"}
	var out, errb bytes.Buffer
	code, err := s.exec(ctx, argv, &out, &errb)
	if cerr := classify(code, errb.Bytes(), err); cerr != nil {
		return cerr
	}
	if code != 0 {
		return fmt.Errorf("%w: rsync exited %d", ErrConnection, code)
	}
	return nil
}

// Run implements Transport: in Dir/tree/<working dir>, with an environment of PATH, HOME, LANG and the allow-list only, the
// command runs under timeout; the report, when the template names one, is then read from Dir/out/report.xml.
func (s SSH) Run(ctx context.Context, m Machine, j Job) (command.Result, error) {
	work := path.Join(m.Dir, "tree", j.Command.WorkingDir)
	outDir := path.Join(m.Dir, "out")
	report := path.Join(outDir, "report.xml")
	if code, _, stderr, err := s.remote(ctx, []string{"rm", "-rf", "--", outDir}); classify(code, stderr, err) != nil || code != 0 {
		return command.Result{}, fmt.Errorf("%w: the output directory could not be reset", ErrConnection)
	}
	if code, _, stderr, err := s.remote(ctx, []string{"mkdir", "--", outDir}); classify(code, stderr, err) != nil || code != 0 {
		return command.Result{}, fmt.Errorf("%w: the output directory could not be made", ErrConnection)
	}
	env := []string{"env", "-i", "PATH=/usr/local/bin:/usr/bin:/bin", "HOME=" + m.Dir, "LANG=C.UTF-8"}
	for _, name := range j.Command.Env {
		if v, ok := j.Env[name]; ok {
			env = append(env, name+"="+v)
		}
	}
	words := append(slices.Clone(env), "timeout", "-s", "KILL", strconv.Itoa(j.Timeout)+"s")
	words = append(words, j.Command.Argv(j.Command.Program, report)...)
	// cd is the one shell word: the directory is quoted, and the command after it is quoted word by word.
	quoted := make([]string, len(words))
	for i, w := range words {
		quoted[i] = Quote(w)
	}
	line := "cd " + Quote(work) + " && exec " + strings.Join(quoted, " ")
	argv := append(append([]string{s.SSHPath}, s.sshOptions()...), "--", s.Endpoint.Host, line)
	var out, errb bytes.Buffer
	code, err := s.exec(ctx, argv, &out, &errb)
	if cerr := classify(code, errb.Bytes(), err); cerr != nil {
		return command.Result{}, cerr
	}
	// timeout -s KILL exits 128+9 when it killed the command at its bound (124 for a timeout that ended it otherwise).
	if code == 137 || code == 124 {
		return command.Result{}, fmt.Errorf("%w: after %ds on the remote machine", command.ErrTimeout, j.Timeout)
	}
	res := command.Result{ExitCode: code, Stdout: out.Bytes()}
	if len(j.Command.Output) > 0 {
		c, rep, stderr, err := s.remote(ctx, []string{"cat", "--", report})
		if cerr := classify(c, stderr, err); cerr != nil {
			return command.Result{}, cerr
		}
		if c != 0 {
			return command.Result{}, fmt.Errorf("%w: the report could not be read", command.ErrOutput)
		}
		res.Report = rep
	}
	return res, nil
}

type limitWriter struct {
	buf  *bytes.Buffer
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
