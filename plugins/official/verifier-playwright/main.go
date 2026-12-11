// Command verifier-playwright is the verifier provider for UI verification: a capability provider of numinance.ports.verifier.v1
// that runs Playwright Test on a candidate. Playwright runs candidate code, so the provider runs it only through the nested sandbox
// launcher the operator names (-nested); without one every run is UNAVAILABLE. A plugin host launches it as a subprocess; run by
// hand it refuses and says so.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"

	"google.golang.org/grpc"

	"github.com/numinance/numinance-spec/plugins/official/verifier-playwright/provider"
	"github.com/numinance/numinance-spec/sdk/go/plugin"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "verifier-playwright:", err)
		os.Exit(1)
	}
}

// dirsFlag collects the repeated -tool-dir values: absolute directories that hold npx and node outside any PATH.
type dirsFlag []string

func (d *dirsFlag) String() string { return fmt.Sprint([]string(*d)) }

func (d *dirsFlag) Set(v string) error {
	if !filepath.IsAbs(v) || filepath.Clean(v) != v {
		return fmt.Errorf("-tool-dir %q is not a clean absolute directory", v)
	}
	*d = append(*d, v)
	return nil
}

func run() error {
	var dirs dirsFlag
	fs := flag.NewFlagSet("verifier-playwright", flag.ContinueOnError)
	fs.Var(&dirs, "tool-dir", "an absolute directory that holds npx and node (repeatable); a plugin host starts this provider with no PATH")
	nested := fs.String("nested", "", "the absolute path of the launcher of the nested sandbox candidate code runs in (run as `<nested> -- <command>`); without it every run is UNAVAILABLE")
	if err := fs.Parse(os.Args[1:]); err != nil {
		return err
	}
	if *nested != "" && (!filepath.IsAbs(*nested) || filepath.Clean(*nested) != *nested) {
		return fmt.Errorf("-nested %q is not a clean absolute path", *nested)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	digest, err := provider.ExecutableDigest()
	if err != nil {
		return err
	}
	return plugin.Serve(ctx, os.Getenv, os.Stdout, func(s *grpc.Server, rt plugin.Runtime) {
		host, derr := provider.DialHost(rt.HostAddr)
		if derr != nil {
			fmt.Fprintln(os.Stderr, "verifier-playwright:", derr)
			rt.Stop()
			return
		}
		provider.New(provider.PluginID, digest, provider.ExecRunner{Nested: *nested, Dirs: dirs}, host, rt.Stop).Register(s)
	})
}
