package remote_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/numinance/numinance-spec/plugins/official/verifier-command/command"
	"github.com/numinance/numinance-spec/plugins/official/verifier-command/remote"
)

func TestParsePointer_RefusesWhatTheHostWouldNeverWrite(t *testing.T) {
	const c = "0123456789abcdef0123456789abcdef01234567"
	ptr := func(worktree, gitDir, commit string) string {
		return `{"version":1,"worktree":"` + worktree + `","git_dir":"` + gitDir + `","commit":"` + commit + `"}`
	}
	if _, err := remote.ParsePointer([]byte(ptr("/work/wu", "/work/.git-dirs/wu", c)), "/work"); err != nil {
		t.Fatalf("ParsePointer(good) = %v", err)
	}
	for name, b := range map[string]string{
		"outside the root":                     ptr("/home/x", "/work/.git-dirs/wu", c),
		"the root itself":                      ptr("/work", "/work/.git-dirs/wu", c),
		"climbing out":                         ptr("/work/../etc", "/work/.git-dirs/wu", c),
		"a short commit":                       ptr("/work/wu", "/work/.git-dirs/wu", "0123abc"),
		"a branch name":                        ptr("/work/wu", "/work/.git-dirs/wu", "main"),
		"no git directory":                     `{"version":1,"worktree":"/work/wu","commit":"` + c + `"}`,
		"a git directory inside the worktree":  ptr("/work/wu", "/work/wu/.git", c),
		"a git directory outside the root":     ptr("/work/wu", "/home/x/.git", c),
		"a git directory holding the worktree": ptr("/work/g/wu", "/work/g", c),
		"a git directory that is the worktree": ptr("/work/wu", "/work/wu", c),
		"an unknown key":                       `{"version":1,"worktree":"/work/wu","git_dir":"/work/g","commit":"` + c + `","host":"x"}`,
		"another version":                      `{"version":2,"worktree":"/work/wu","git_dir":"/work/g","commit":"` + c + `"}`,
		"a trailing document":                  ptr("/work/wu", "/work/g", c) + `{}`,
		"a quote in the path":                  ptr("/work/w'u", "/work/g", c),
	} {
		if _, err := remote.ParsePointer([]byte(b), "/work"); err == nil {
			t.Errorf("ParsePointer(%s) = nil, want an error", name)
		}
	}
}

// repo is a work unit's repository as the host lays it out: a git directory the host created, outside the worktree, whose .git
// file points at it.
type repo struct {
	git, worktree, gitDir string
	first, head           string
}

func (r repo) run(t *testing.T, args ...string) string {
	t.Helper()
	argv := make([]string, 0, 8+len(args))
	argv = append(argv, "--git-dir="+r.gitDir, "--work-tree="+r.worktree, "-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false")
	cmd := exec.CommandContext(t.Context(), r.git, append(argv, args...)...) //nolint:gosec // test git
	cmd.Dir = r.worktree
	cmd.Env = []string{"GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=" + os.DevNull, "HOME=" + r.worktree}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func (r repo) pointer() remote.Pointer {
	return remote.Pointer{Version: 1, Worktree: r.worktree, GitDir: r.gitDir, Commit: r.head}
}

func write(t *testing.T, p, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func newRepo(t *testing.T) repo {
	t.Helper()
	gitPath, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git is not installed")
	}
	root := t.TempDir()
	r := repo{git: gitPath, worktree: filepath.Join(root, "wu"), gitDir: filepath.Join(root, "gitdirs", "wu")}
	for _, d := range []string{r.worktree, filepath.Dir(r.gitDir)} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.CommandContext(t.Context(), gitPath, "init", "-q", "--separate-git-dir="+r.gitDir, r.worktree) //nolint:gosec // test git
	cmd.Env = []string{"GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=" + os.DevNull, "HOME=" + root}
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git init: %v %s", err, out)
	}
	write(t, filepath.Join(r.worktree, "a.txt"), "one\n")
	r.run(t, "add", "a.txt")
	r.run(t, "commit", "-q", "-m", "one")
	r.first = r.run(t, "rev-parse", "HEAD")
	write(t, filepath.Join(r.worktree, "a.txt"), "two\n")
	write(t, filepath.Join(r.worktree, "sub", "b.sh"), "echo b\n")
	if err := os.Chmod(filepath.Join(r.worktree, "sub", "b.sh"), 0o700); err != nil { //nolint:gosec // an executable file of the fixture
		t.Fatal(err)
	}
	if err := os.Symlink("../a.txt", filepath.Join(r.worktree, "sub", "link")); err != nil {
		t.Fatal(err)
	}
	r.run(t, "add", "-A")
	r.run(t, "commit", "-q", "-m", "two")
	r.head = r.run(t, "rev-parse", "HEAD")
	return r
}

// V1-AO: the system git refuses a dirty tree and one whose head is not the recorded commit, and exports exactly the commit.
func TestV1AO_GitRefusesADirtyTreeAndExportsTheRecordedCommit(t *testing.T) {
	r := newRepo(t)
	g := remote.Git{Path: r.git}
	out := t.TempDir()
	if err := g.Export(t.Context(), r.pointer(), out); err != nil {
		t.Fatalf("Export(clean, head) = %v", err)
	}
	if b, err := os.ReadFile(filepath.Join(out, "a.txt")); err != nil || string(b) != "two\n" { //nolint:gosec // a test directory
		t.Errorf("exported a.txt = %q, %v, want the recorded commit's content", b, err)
	}
	if fi, err := os.Stat(filepath.Join(out, "sub", "b.sh")); err != nil || fi.Mode().Perm()&0o100 == 0 {
		t.Errorf("exported sub/b.sh = %v, %v, want an executable file", fi, err)
	}
	if target, err := os.Readlink(filepath.Join(out, "sub", "link")); err != nil || target != "../a.txt" {
		t.Errorf("exported sub/link = %q, %v, want the recorded link", target, err)
	}
	older := r.pointer()
	older.Commit = r.first
	if err := g.Export(t.Context(), older, t.TempDir()); !errors.Is(err, remote.ErrDirty) {
		t.Errorf("Export(an older commit than the head) = %v, want ErrDirty", err)
	}
	a := filepath.Join(r.worktree, "a.txt")
	for _, tc := range []struct {
		name         string
		mutate, undo func()
	}{
		{"a modified file", func() { write(t, a, "three\n") }, func() { write(t, a, "two\n") }},
		{"an untracked file", func() { write(t, filepath.Join(r.worktree, "new.txt"), "x") }, func() { _ = os.Remove(filepath.Join(r.worktree, "new.txt")) }},
		{"a staged change", func() { write(t, a, "three\n"); r.run(t, "add", "a.txt"); write(t, a, "two\n") }, func() { r.run(t, "reset", "-q") }},
		{"a mode change", func() { _ = os.Chmod(a, 0o700) }, func() { _ = os.Chmod(a, 0o600) }}, //nolint:gosec // the mode change under test
		{"a deleted file", func() { _ = os.Remove(a) }, func() { write(t, a, "two\n") }},
	} {
		tc.mutate()
		if err := g.Export(t.Context(), r.pointer(), t.TempDir()); !errors.Is(err, remote.ErrDirty) {
			t.Errorf("Export(%s) = %v, want ErrDirty", tc.name, err)
		}
		tc.undo()
		if err := g.Export(t.Context(), r.pointer(), t.TempDir()); err != nil {
			t.Fatalf("Export(after undoing %s) = %v, want a clean export", tc.name, err)
		}
	}
}

// marker returns a path that a hostile command would create, and a check that it was never created.
func marker(t *testing.T) (string, func()) {
	t.Helper()
	p := filepath.Join(t.TempDir(), "ran")
	return p, func() {
		t.Helper()
		if _, err := os.Stat(p); err == nil {
			t.Error("a command of the repository ran in the provider")
		}
	}
}

// V1-AO: the export runs no code of the author's repository. A filter the repository's config names for a committed
// .gitattributes (smudge on export, clean on the cleanliness check), the same set through include.path along with fsmonitor
// and a pager, and a .git file the author redirected to a repository of their own each run nothing, and the export is still
// exactly the recorded commit.
func TestV1AO_GitExportRunsNoCodeOfTheRepository(t *testing.T) {
	hostile := func(t *testing.T, mark string) string {
		t.Helper()
		return "[filter \"x\"]\n\tsmudge = touch " + mark + "\n\tclean = touch " + mark + "\n\trequired = true\n" +
			"[core]\n\tfsmonitor = touch " + mark + "\n\tpager = touch " + mark + "\n\thooksPath = /nonexistent\n" +
			"[diff \"x\"]\n\ttextconv = touch " + mark + "\n"
	}
	withAttributes := func(t *testing.T) repo {
		t.Helper()
		r := newRepo(t)
		write(t, filepath.Join(r.worktree, ".gitattributes"), "* filter=x diff=x\n")
		r.run(t, "add", ".gitattributes")
		r.run(t, "commit", "-q", "-m", "attributes")
		r.head = r.run(t, "rev-parse", "HEAD")
		return r
	}
	exported := func(t *testing.T, r repo) {
		t.Helper()
		out := t.TempDir()
		if err := (remote.Git{Path: r.git}).Export(t.Context(), r.pointer(), out); err != nil {
			t.Fatalf("Export() = %v, want the clean tree exported", err)
		}
		if b, err := os.ReadFile(filepath.Join(out, "a.txt")); err != nil || string(b) != "two\n" { //nolint:gosec // a test directory
			t.Errorf("exported a.txt = %q, %v, want the recorded content, unfiltered", b, err)
		}
	}

	// armed proves the fixture is live: the porcelain the old export used (archive, status) does run the repository's command.
	armed := func(t *testing.T, r repo, mark string, args ...string) {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), r.git, append([]string{"-C", r.worktree}, args...)...) //nolint:gosec // test git
		cmd.Env = []string{"GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=" + os.DevNull, "HOME=" + r.worktree}
		_ = cmd.Run() // a required filter that touches a file and prints nothing fails; what matters is that it ran
		if _, err := os.Stat(mark); err != nil {
			t.Fatalf("git %v ran no command of the repository: the fixture is not armed", args)
		}
	}

	t.Run("a filter in the repository's config", func(t *testing.T) {
		r := withAttributes(t)
		mark, never := marker(t)
		f, err := os.OpenFile(filepath.Join(r.gitDir, "config"), os.O_APPEND|os.O_WRONLY, 0) //nolint:gosec // a test repository
		if err != nil {
			t.Fatal(err)
		}
		_, _ = f.WriteString(hostile(t, mark))
		_ = f.Close()
		exported(t, r)
		never()
		armed(t, r, mark, "archive", "-o", filepath.Join(t.TempDir(), "a.tar"), "HEAD")
	})
	t.Run("a filter, fsmonitor and pager through include.path", func(t *testing.T) {
		r := withAttributes(t)
		mark, never := marker(t)
		inc := filepath.Join(t.TempDir(), "included")
		write(t, inc, hostile(t, mark))
		r.run(t, "config", "include.path", inc)
		exported(t, r)
		never()
		armed(t, r, mark, "archive", "-o", filepath.Join(t.TempDir(), "a.tar"), "HEAD")
	})
	t.Run("a .git file redirected to the author's repository", func(t *testing.T) {
		r := withAttributes(t)
		mark, never := marker(t)
		evil := filepath.Join(t.TempDir(), "evil")
		cmd := exec.CommandContext(t.Context(), r.git, "init", "-q", "--bare", evil) //nolint:gosec // test git
		cmd.Env = []string{"GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=" + os.DevNull}
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git init: %v %s", err, out)
		}
		write(t, filepath.Join(evil, "config"), "[core]\n\tbare = false\n"+hostile(t, mark))
		write(t, filepath.Join(r.worktree, ".git"), "gitdir: "+evil+"\n")
		exported(t, r)
		never()
		armed(t, r, mark, "status", "--porcelain")
	})
}

func endpoint() remote.Endpoint {
	return remote.Endpoint{Host: "box.example.com", Port: 2222, User: "numinance", IdentityFile: "/run/broker/h1/key", KnownHostsFile: "/run/broker/h1/known_hosts"}
}

type recorder struct {
	argvs [][]string
	reply func(argv []string) (int, string, string)
}

func (r *recorder) exec(_ context.Context, argv []string, stdout, stderr *bytes.Buffer) (int, error) {
	r.argvs = append(r.argvs, argv)
	code, out, errs := 0, "", ""
	if r.reply != nil {
		code, out, errs = r.reply(argv)
	}
	stdout.WriteString(out)
	stderr.WriteString(errs)
	return code, nil
}

// V1-AO: every ssh and rsync call is an argument array that reads no user configuration, offers only the handle's key, uses
// no agent, forwards nothing and never prompts; the remote command is quoted word by word.
func TestV1AO_SSHIsAnArgumentArrayWithNoAgentNoUserConfigAndNoPrompt(t *testing.T) {
	rec := &recorder{reply: func(argv []string) (int, string, string) {
		if slices.Contains(argv, "'cat'") || strings.Contains(argv[len(argv)-1], "'cat'") {
			return 0, `<testsuite><testcase name="t"/></testsuite>`, ""
		}
		return 0, "", ""
	}}
	s := remote.SSH{SSHPath: "/usr/bin/ssh", RsyncPath: "/usr/bin/rsync", Endpoint: endpoint(), Exec: rec.exec}
	m := remote.Machine{ID: "box", Host: "box.example.com", Port: 2222, Dir: "/srv/numinance"}
	cmd := command.Command{Program: "pytest", Args: []string{"--junitxml", command.OutputPlaceholder, "tests/x.py::t[a b];rm -rf ~"}, Output: []int{1}, Env: []string{"TZ"}}
	r := mustRunner(t, m)
	res, err := r.Run(t.Context(), s, remote.Job{Tree: "/tmp/tree", Command: cmd, Env: map[string]string{"TZ": "UTC"}, Timeout: 60})
	if err != nil {
		t.Fatalf("Run() = %v", err)
	}
	if len(res.Report) == 0 {
		t.Error("the report was not read back")
	}
	for _, argv := range rec.argvs {
		joined := strings.Join(argv, "\x00")
		for _, want := range []string{"-F\x00" + os.DevNull, "BatchMode=yes", "IdentitiesOnly=yes", "IdentityAgent=none", "StrictHostKeyChecking=yes", "ClearAllForwardings=yes", "-i\x00/run/broker/h1/key", "UserKnownHostsFile=/run/broker/h1/known_hosts", "PasswordAuthentication=no", "KbdInteractiveAuthentication=no"} {
			if argv[0] == "/usr/bin/ssh" && !strings.Contains(joined, want) {
				t.Errorf("ssh argv %q lacks %q", argv, want)
			}
		}
		if argv[0] == "/usr/bin/rsync" && !strings.Contains(joined, "BatchMode=yes") {
			t.Errorf("rsync's ssh command %q lacks BatchMode", argv)
		}
	}
	var line string
	for _, argv := range rec.argvs {
		if strings.Contains(argv[len(argv)-1], "'pytest'") {
			line = argv[len(argv)-1]
		}
	}
	for _, want := range []string{"cd '/srv/numinance/tree' && exec 'env' '-i'", "'TZ=UTC'", "'timeout' '-s' 'KILL' '60s' 'pytest' '--junitxml' '/srv/numinance/out/report.xml'", `'tests/x.py::t[a b];rm -rf ~'`} {
		if !strings.Contains(line, want) {
			t.Errorf("remote command %q lacks %q", line, want)
		}
	}
	if got := rec.argvs[len(rec.argvs)-1]; !strings.Contains(got[len(got)-1], "'rmdir'") {
		t.Errorf("the last call is %q, want the unlock", got)
	}
}

func TestQuote_RoundTripsThroughAShell(t *testing.T) {
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("no sh")
	}
	for _, s := range []string{"a b", "it's", "$(id)", "`id`", "a;b", "\"q\"", "~", "*"} {
		out, err := exec.CommandContext(t.Context(), sh, "-c", "printf %s "+remote.Quote(s)).Output() //nolint:gosec // the quoting under test
		if err != nil || string(out) != s {
			t.Errorf("sh printf %s = %q, %v, want %q", remote.Quote(s), out, err, s)
		}
	}
}

// V1-AO: ssh's own failure is a connection failure or, when the server wanted a password or a code, a sign-in; neither is a
// pass, and the lock is released on every path after it was taken.
func TestV1AO_SSHFailuresAreInconclusiveOrAnEscalation(t *testing.T) {
	m := remote.Machine{ID: "box", Host: "box.example.com", Port: 2222, Dir: "/srv/numinance"}
	job := remote.Job{Tree: "/tmp/tree", Command: command.Command{Program: "make", Args: []string{"test"}}, Timeout: 60}
	tests := []struct {
		name   string
		reply  func([]string) (int, string, string)
		want   error
		unlock bool
	}{
		{"unreachable", func([]string) (int, string, string) {
			return 255, "", "ssh: connect to host box port 2222: Connection refused"
		}, remote.ErrConnection, false},
		{"a password prompt", func([]string) (int, string, string) {
			return 255, "", "numinance@box: Permission denied (publickey,keyboard-interactive)."
		}, remote.ErrSignIn, false},
		{"the lock is held", func(a []string) (int, string, string) {
			if strings.Contains(a[len(a)-1], "/lock") {
				return 1, "", "mkdir: File exists"
			}
			return 0, "", ""
		}, remote.ErrBusy, false},
		{"rsync fails", func(a []string) (int, string, string) {
			if a[0] == "/usr/bin/rsync" {
				return 12, "", "rsync error"
			}
			return 0, "", ""
		}, remote.ErrConnection, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rec := &recorder{reply: tc.reply}
			s := remote.SSH{SSHPath: "/usr/bin/ssh", RsyncPath: "/usr/bin/rsync", Endpoint: endpoint(), Exec: rec.exec}
			_, err := mustRunner(t, m).Run(t.Context(), s, job)
			if !errors.Is(err, tc.want) {
				t.Errorf("Run() = %v, want %v", err, tc.want)
			}
			last := rec.argvs[len(rec.argvs)-1]
			if unlocked := strings.Contains(last[len(last)-1], "'rmdir'"); unlocked != tc.unlock {
				t.Errorf("unlocked = %v, want %v", unlocked, tc.unlock)
			}
			for _, argv := range rec.argvs {
				if strings.Contains(strings.Join(argv, " "), "'make'") {
					t.Error("the command ran although the machine failed before it")
				}
			}
		})
	}
}

func TestEndpoint_Validate(t *testing.T) {
	if err := endpoint().Validate(); err != nil {
		t.Fatalf("Validate(good) = %v", err)
	}
	for name, mutate := range map[string]func(*remote.Endpoint){
		"an option as host":     func(e *remote.Endpoint) { e.Host = "-oProxyCommand=x" },
		"no port":               func(e *remote.Endpoint) { e.Port = 0 },
		"a relative key":        func(e *remote.Endpoint) { e.IdentityFile = "key" },
		"a key path with space": func(e *remote.Endpoint) { e.IdentityFile = "/a b/key" },
		"a user with a space":   func(e *remote.Endpoint) { e.User = "a b" },
	} {
		e := endpoint()
		mutate(&e)
		if err := e.Validate(); err == nil {
			t.Errorf("Validate(%s) = nil, want an error", name)
		}
	}
}

// A command killed at its bound by timeout -s KILL (exit 137, or 124) is a timeout, never an exit status a parser reads.
func TestSSH_Run_KilledAtTheBoundIsATimeout(t *testing.T) {
	m := remote.Machine{ID: "box", Host: "box.example.com", Port: 2222, Dir: "/srv/numinance"}
	for _, code := range []int{124, 137} {
		rec := &recorder{reply: func(a []string) (int, string, string) {
			if strings.Contains(a[len(a)-1], "'make'") {
				return code, "", ""
			}
			return 0, "", ""
		}}
		s := remote.SSH{SSHPath: "/usr/bin/ssh", RsyncPath: "/usr/bin/rsync", Endpoint: endpoint(), Exec: rec.exec}
		job := remote.Job{Tree: "/tmp/tree", Command: command.Command{Program: "make", Args: []string{"test"}}, Timeout: 60}
		if _, err := mustRunner(t, m).Run(t.Context(), s, job); !errors.Is(err, command.ErrTimeout) {
			t.Errorf("Run(exit %d) = %v, want ErrTimeout", code, err)
		}
	}
}

func mustRunner(t *testing.T, m remote.Machine) *remote.Runner {
	t.Helper()
	r, err := remote.NewRunner(m)
	if err != nil {
		t.Fatalf("NewRunner(%+v) = %v", m, err)
	}
	return r
}

// The directory reserved for Numinance is where the sync deletes and the output is reset: a machine whose directory is empty,
// relative, the root, unclean or not named for Numinance has no runner, and neither has a bad id, host or port.
func TestMachine_ValidateRefusesADirectoryThatIsNotReserved(t *testing.T) {
	good := remote.Machine{ID: "box", Host: "box.example.com", Port: 2222, Dir: "/srv/numinance"}
	if _, err := remote.NewRunner(good); err != nil {
		t.Fatalf("NewRunner(good) = %v", err)
	}
	for name, mutate := range map[string]func(*remote.Machine){
		"an empty directory":         func(m *remote.Machine) { m.Dir = "" },
		"a relative directory":       func(m *remote.Machine) { m.Dir = "srv/numinance" },
		"the root":                   func(m *remote.Machine) { m.Dir = "/" },
		"an unclean directory":       func(m *remote.Machine) { m.Dir = "/srv/numinance/../home" },
		"a directory of another use": func(m *remote.Machine) { m.Dir = "/home/ci" },
		"a space in the directory":   func(m *remote.Machine) { m.Dir = "/srv/a b/numinance" },
		"a bad id":                   func(m *remote.Machine) { m.ID = "Box;rm" },
		"an option as host":          func(m *remote.Machine) { m.Host = "-oProxyCommand=x" },
		"no port":                    func(m *remote.Machine) { m.Port = 0 },
	} {
		m := good
		mutate(&m)
		if _, err := remote.NewRunner(m); err == nil {
			t.Errorf("NewRunner(%s) = nil error, want refused", name)
		}
	}
	if _, err := remote.NewRunner(remote.Machine{ID: "box", Host: "box.example.com", Port: 22, Dir: "/srv/numinance-ci"}); err != nil {
		t.Errorf("NewRunner(/srv/numinance-ci) = %v, want accepted", err)
	}
}

// A reserved directory that cannot be made is a connection failure, not a lock taken.
func TestSSH_Lock_AReservedDirectoryThatCannotBeMadeIsUnavailable(t *testing.T) {
	rec := &recorder{reply: func(a []string) (int, string, string) {
		if strings.Contains(a[len(a)-1], "'-p'") {
			return 1, "", "mkdir: Permission denied"
		}
		return 0, "", ""
	}}
	s := remote.SSH{SSHPath: "/usr/bin/ssh", RsyncPath: "/usr/bin/rsync", Endpoint: endpoint(), Exec: rec.exec}
	m := remote.Machine{ID: "box", Host: "box.example.com", Port: 2222, Dir: "/srv/numinance"}
	if err := s.Lock(t.Context(), m); !errors.Is(err, remote.ErrConnection) {
		t.Errorf("Lock() = %v, want ErrConnection", err)
	}
	if len(rec.argvs) != 1 {
		t.Errorf("%d calls, want the lock never attempted after the directory failed", len(rec.argvs))
	}
}
