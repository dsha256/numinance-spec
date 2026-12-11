// Command ticketing-github-replay is the replaying build of the ticketing-github provider: the same provider over the stand-in of
// package replay. It never opens a connection and holds no credential; a host launches it in a host-level test, where CI has no
// network and no token. Its manifest declares no network destination and no credential intent, and the dev environment only.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"

	"google.golang.org/grpc"

	"github.com/numinance/numinance-spec/plugins/official/internal/ghprovider"
	"github.com/numinance/numinance-spec/plugins/official/ticketing-github/provider"
	"github.com/numinance/numinance-spec/plugins/official/ticketing-github/replay"
	"github.com/numinance/numinance-spec/sdk/go/plugin"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "ticketing-github-replay:", err)
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	digest, err := ghprovider.ExecutableDigest()
	if err != nil {
		return err
	}
	return plugin.Serve(ctx, os.Getenv, os.Stdout, func(s *grpc.Server, rt plugin.Runtime) {
		host, derr := ghprovider.DialHost(rt.HostAddr)
		if derr != nil {
			fmt.Fprintln(os.Stderr, "ticketing-github-replay:", derr)
			rt.Stop()
			return
		}
		provider.New(replay.ReplayPluginID, digest, replay.Transport(), host, rt.Stop).Register(s)
	})
}
