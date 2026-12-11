//go:build unix

package provider

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func tarOf(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for name, body := range files {
		if err := tw.WriteHeader(&tar.Header{Name: name, Typeflag: tar.TypeReg, Mode: 0o644, Size: int64(len(body))}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestExecRunner_WithoutANestedSandboxCandidateCodeNeverRuns(t *testing.T) {
	fetched := false
	_, err := ExecRunner{}.Run(t.Context(), Call{Config: Config{Check: checkPlaywright}, Fetch: func(context.Context) ([]byte, error) {
		fetched = true
		return nil, nil
	}})
	if !errors.Is(err, ErrUnavailable) || fetched {
		t.Errorf("Run(no launcher) = %v, fetched %v, want ErrUnavailable before the candidate is fetched", err, fetched)
	}
}

// TestExecRunner_RunsTheBoundCommandThroughTheLauncher stands a shell script in for the operator's launcher: it records what it
// was given and answers as Playwright would, so the test needs no Node and no browser.
func TestExecRunner_RunsTheBoundCommandThroughTheLauncher(t *testing.T) {
	dir := t.TempDir()
	logDir := filepath.Join(dir, "log")
	tools := filepath.Join(dir, "tools")
	for _, d := range []string{logDir, tools} {
		if err := os.Mkdir(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(tools, "npx"), []byte("#!/bin/sh\nexit 99\n"), 0o700); err != nil { //nolint:gosec // a test executable
		t.Fatal(err)
	}
	launcher := filepath.Join(dir, "nested")
	script := `#!/bin/sh
log=` + logDir + `
printf '%s\n' "$@" > "$log/args"
env > "$log/env"
pwd -P > "$log/pwd"
cat numinance.playwright.config.mjs > "$log/config"
out=$(printf '%s\n' "$@" | sed -n '/^--output$/{n;p;}')
mkdir -p "$out/t" && printf 'png' > "$out/t/shot.png"
printf '{"config":{"rootDir":"%s/tests"},"suites":[{"title":"a","file":"a.spec.ts","specs":[{"title":"t","file":"a.spec.ts","line":2,"tests":[{"projectName":"","status":"unexpected","annotations":[],"results":[{"status":"failed","errors":[{"message":"boom"}],"attachments":[{"name":"screenshot","contentType":"image/png","path":"%s/t/shot.png"}]}]}]}]}],"errors":[],"stats":{"expected":0,"unexpected":1,"flaky":0,"skipped":0}}' "$(pwd -P)" "$out"
exit 1
`
	if err := os.WriteFile(launcher, []byte(script), 0o700); err != nil { //nolint:gosec // a test executable
		t.Fatal(err)
	}
	t.Setenv("NUMINANCE_CANARY", "canary-value-never-in-the-sandbox")
	cand := tarOf(t, map[string]string{"tests/a.spec.ts": "test()", "numinance.playwright.config.mjs": "the candidate's own config"})
	r := ExecRunner{Nested: launcher, Dirs: []string{tools, "/usr/bin", "/bin"}}
	out, err := r.Run(t.Context(), Call{Config: Config{Check: checkPlaywright, Settings: "the binding's config"}, Fetch: func(context.Context) ([]byte, error) { return cand, nil }})
	if err != nil {
		t.Fatalf("Run error = %v, want the launcher's report", err)
	}
	read := func(name string) string {
		b, err := os.ReadFile(filepath.Join(logDir, name)) //nolint:gosec // the test's own directory
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	args := strings.Split(strings.TrimSpace(read("args")), "\n")
	if len(args) != 11 || args[0] != "--" || args[1] != filepath.Join(tools, "npx") || strings.Join(args[2:6], " ") != "--no-install playwright test --config" ||
		strings.Join(args[7:9], " ") != "--reporter=json --forbid-only" || args[9] != "--output" {
		t.Errorf("launcher args = %q, want -- npx --no-install playwright test --config <config> --reporter=json --forbid-only --output <output>", args)
	}
	if got := read("config"); got != "the binding's config" {
		t.Errorf("config Playwright read = %q, want the binding's, never the candidate's", got)
	}
	if env := read("env"); strings.Contains(env, "canary-value") || !strings.Contains(env, "CI=1") {
		t.Errorf("launcher env = %q, want CI=1 and nothing of the provider's environment", env)
	}
	if out.ExitCode != 1 || out.Root != strings.TrimSpace(read("pwd")) {
		t.Errorf("Run = exit %d root %q, want exit 1 in the extracted tree", out.ExitCode, out.Root)
	}
	if _, err := os.Stat(out.Root); !os.IsNotExist(err) {
		t.Errorf("the work directory %s outlives the run: %v", out.Root, err)
	}
	got, err := parseReport(out)
	if err != nil || got.failed != 1 || len(got.screenshots) != 1 || got.findings[0].path != "tests/a.spec.ts" {
		t.Errorf("parseReport(the launcher's report) = %+v, %v, want one failed test at tests/a.spec.ts and its screenshot", got, err)
	}
}

func TestExecRunner_AReportOverTheLimitFailsTheCall(t *testing.T) {
	dir := t.TempDir()
	launcher := filepath.Join(dir, "nested")
	if err := os.WriteFile(launcher, []byte("#!/bin/sh\nhead -c 9000000 /dev/zero\n"), 0o700); err != nil { //nolint:gosec // a test executable
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "npx"), []byte("#!/bin/sh\n"), 0o700); err != nil { //nolint:gosec // a test executable
		t.Fatal(err)
	}
	cand := tarOf(t, map[string]string{"a.spec.ts": "x"})
	_, err := ExecRunner{Nested: launcher, Dirs: []string{dir, "/usr/bin", "/bin"}}.Run(t.Context(), Call{Config: Config{Check: checkPlaywright}, Fetch: func(context.Context) ([]byte, error) { return cand, nil }})
	if !errors.Is(err, ErrTooLarge) {
		t.Errorf("Run(9 MB of output) error = %v, want ErrTooLarge: output over the limit is never truncated", err)
	}
}
