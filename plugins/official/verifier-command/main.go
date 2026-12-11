// Command verifier-command is the command verifier: a capability provider of numinance.ports.verifier.v1 that runs one
// owner-approved command template on a candidate (verifier.proto, "Command verifiers since 1.4.0"). A plugin host launches it as
// a subprocess; run by hand it refuses, except with -template-digest, which prints the digest an owner approves a template by.
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"

	"google.golang.org/grpc"

	"github.com/numinance/numinance-spec/plugins/official/verifier-command/command"
	"github.com/numinance/numinance-spec/plugins/official/verifier-command/provider"
	"github.com/numinance/numinance-spec/sdk/go/plugin"
)

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "verifier-command:", err)
		os.Exit(1)
	}
}

type dirsFlag []string

func (d *dirsFlag) String() string { return fmt.Sprint([]string(*d)) }

func (d *dirsFlag) Set(v string) error {
	if !filepath.IsAbs(v) || filepath.Clean(v) != v {
		return fmt.Errorf("-tool-dir %q is not a clean absolute directory", v)
	}
	*d = append(*d, v)
	return nil
}

func run(args []string, stdout io.Writer) error {
	var dirs dirsFlag
	fs := flag.NewFlagSet("verifier-command", flag.ContinueOnError)
	fs.Var(&dirs, "tool-dir", "an absolute directory that holds the programs templates name (repeatable); a program is looked for there only")
	nested := fs.String("nested", "", "the absolute path of the launcher of the nested sandbox a template that runs candidate code runs in (run as `<nested> -- <command>`); without it such a template is UNAVAILABLE")
	approvedPath := fs.String("approved-templates", "", "the owner's file of approved template digests, one sha256:<hex> per line; required to serve")
	digestOf := fs.String("template-digest", "", "print the digest of the template of this CommandConfig file and exit")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *digestOf != "" {
		b, err := os.ReadFile(*digestOf)
		if err != nil {
			return err
		}
		cfg, err := command.Parse(b)
		if err != nil {
			return err
		}
		d, err := command.TemplateDigest(cfg.GetTemplate())
		if err != nil {
			return err
		}
		_, err = fmt.Fprintln(stdout, d)
		return err
	}
	if *nested != "" && (!filepath.IsAbs(*nested) || filepath.Clean(*nested) != *nested) {
		return fmt.Errorf("-nested %q is not a clean absolute path", *nested)
	}
	approved, err := readApproved(*approvedPath)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	digest, err := provider.ExecutableDigest()
	if err != nil {
		return err
	}
	return plugin.Serve(ctx, os.Getenv, stdout, func(s *grpc.Server, rt plugin.Runtime) {
		host, derr := provider.DialHost(rt.HostAddr)
		if derr != nil {
			fmt.Fprintln(os.Stderr, "verifier-command:", derr)
			rt.Stop()
			return
		}
		srv, nerr := provider.New(provider.Options{
			ID: provider.CommandPluginID, Digest: digest, Approved: approved, Env: os.LookupEnv,
			Local: provider.ExecRunner{Dirs: dirs, Nested: *nested}, Host: host, Stop: rt.Stop,
		})
		if nerr != nil {
			fmt.Fprintln(os.Stderr, "verifier-command:", nerr)
			rt.Stop()
			return
		}
		srv.Register(s)
	})
}

// readApproved reads the owner's approved template digests. The file is the operator's launch configuration, never the
// candidate's or a binding's.
func readApproved(path string) (command.Approved, error) {
	if path == "" || !filepath.IsAbs(path) {
		return nil, errors.New("-approved-templates is required and absolute: no template runs without the owner's approval")
	}
	f, err := os.Open(path) //nolint:gosec // the operator's launch configuration
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	out := command.Approved{}
	sc := bufio.NewScanner(io.LimitReader(f, 1<<20))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if len(line) != 71 || !strings.HasPrefix(line, "sha256:") {
			return nil, fmt.Errorf("-approved-templates: %q is not a sha256 digest", line)
		}
		out[line] = true
	}
	return out, sc.Err()
}
