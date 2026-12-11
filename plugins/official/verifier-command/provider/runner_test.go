//go:build unix

package provider_test

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/numinance/numinance-spec/plugins/official/verifier-command/command"
	"github.com/numinance/numinance-spec/plugins/official/verifier-command/provider"
)

func tree(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for name, body := range files {
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o600, Size: int64(len(body)), Typeflag: tar.TypeReg}); err != nil {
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

func tool(t *testing.T, name, script string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+script), 0o700); err != nil { //nolint:gosec // a test tool
		t.Fatal(err)
	}
	return dir
}

func call(cmd command.Command, archive []byte) provider.Call {
	return provider.Call{
		Check: "lint", Command: cmd, Timeout: 10 * time.Second, Env: map[string]string{"TZ": "UTC", "SECRET_X": "canary-secret"},
		Fetch: func(context.Context) ([]byte, error) { return archive, nil },
	}
}

func TestExecRunner_RunsAnArgumentArrayWithTheAllowListOnly(t *testing.T) {
	t.Setenv("CANARY_TOKEN", "canary-secret")
	dir := tool(t, "lint", `printf '%s\n' "$@"; /usr/bin/env; pwd; exit 3`+"\n")
	r := provider.ExecRunner{Dirs: []string{dir}}
	cmd := command.Command{Program: "lint", Args: []string{"a b", "$(id)", ";rm"}, Env: []string{"TZ"}, WorkingDir: "src"}
	out, err := r.Run(t.Context(), call(cmd, tree(t, map[string]string{"src/x.go": "package x\n"})))
	if err != nil {
		t.Fatalf("Run() = %v", err)
	}
	got := string(out.Result.Stdout)
	if out.Result.ExitCode != 3 {
		t.Errorf("exit = %d, want 3", out.Result.ExitCode)
	}
	lines := strings.Split(got, "\n")
	if !slices.Equal(lines[:3], []string{"a b", "$(id)", ";rm"}) {
		t.Errorf("arguments = %q, want each element as one argument, uninterpreted", lines[:3])
	}
	if !strings.Contains(got, "TZ=UTC") || strings.Contains(got, "canary-secret") || strings.Contains(got, "SSH_AUTH_SOCK") {
		t.Errorf("environment %q, want TZ and no other variable of the launch environment", got)
	}
	if !strings.Contains(got, "/candidate/src\n") {
		t.Errorf("output %q, want the working directory inside the candidate", got)
	}
}

func TestExecRunner_CandidateCodeNeverRunsUnnested(t *testing.T) {
	dir := tool(t, "pytest", "exit 0\n")
	r := provider.ExecRunner{Dirs: []string{dir}}
	c := call(command.Command{Program: "pytest"}, tree(t, map[string]string{"a.py": ""}))
	c.RunsCandidateCode = true
	if _, err := r.Run(t.Context(), c); !errors.Is(err, provider.ErrUnavailable) {
		t.Errorf("Run(candidate code) = %v, want ErrUnavailable", err)
	}
}

func TestExecRunner_CandidateCodeRunsThroughTheNestedLauncher(t *testing.T) {
	dir := tool(t, "pytest", "echo ran-unnested; exit 0\n")
	launcher := filepath.Join(tool(t, "nested", `printf 'nested:%s\n' "$@"; exit 0`+"\n"), "nested")
	r := provider.ExecRunner{Dirs: []string{dir}, Nested: launcher}
	c := call(command.Command{Program: "pytest", Args: []string{"-q"}}, tree(t, map[string]string{"a.py": ""}))
	c.RunsCandidateCode = true
	out, err := r.Run(t.Context(), c)
	if err != nil {
		t.Fatalf("Run(candidate code, nested) = %v", err)
	}
	got := string(out.Result.Stdout)
	if strings.Contains(got, "ran-unnested") || !strings.Contains(got, "nested:--\nnested:"+filepath.Join(dir, "pytest")+"\nnested:-q\n") {
		t.Errorf("output %q, want the launcher started as `<nested> -- <program> <args>` and the program never started by the provider", got)
	}
}

func TestExecRunner_RefusesWhatItCannotRunSafely(t *testing.T) {
	dir := tool(t, "lint", "/usr/bin/yes | /usr/bin/head -c 9000000; exit 0\n")
	r := provider.ExecRunner{Dirs: []string{dir}}
	archive := tree(t, map[string]string{"a.go": ""})
	if _, err := r.Run(t.Context(), call(command.Command{Program: "absent"}, archive)); !errors.Is(err, provider.ErrUnavailable) {
		t.Errorf("Run(a program not in the tool directories) = %v, want ErrUnavailable", err)
	}
	if _, err := r.Run(t.Context(), call(command.Command{Program: "lint"}, archive)); !errors.Is(err, command.ErrTooLarge) {
		t.Errorf("Run(output over the limit) = %v, want ErrTooLarge", err)
	}
	if _, err := r.Run(t.Context(), call(command.Command{Program: "lint", WorkingDir: "missing"}, archive)); !errors.Is(err, provider.ErrCandidate) {
		t.Errorf("Run(a working dir the candidate lacks) = %v, want ErrCandidate", err)
	}
	slow := provider.ExecRunner{Dirs: []string{tool(t, "lint", "/bin/sleep 30\n")}}
	c := call(command.Command{Program: "lint"}, archive)
	c.Timeout = 200 * time.Millisecond
	if _, err := slow.Run(t.Context(), c); !errors.Is(err, command.ErrTimeout) {
		t.Errorf("Run(past its timeout) = %v, want ErrTimeout", err)
	}
}

func TestExecRunner_ReadsTheReportAtTheOutputPath(t *testing.T) {
	dir := tool(t, "pyt", `echo '<testsuite><testcase name="t"/></testsuite>' > "$2"`+"\n")
	r := provider.ExecRunner{Dirs: []string{dir}}
	cmd := command.Command{Program: "pyt", Args: []string{"--junitxml", command.OutputPlaceholder}, Output: []int{1}}
	out, err := r.Run(t.Context(), call(cmd, tree(t, map[string]string{"a.py": ""})))
	if err != nil || !strings.Contains(string(out.Result.Report), "testcase") {
		t.Errorf("Run() = %q, %v, want the report the tool wrote", out.Result.Report, err)
	}
}
