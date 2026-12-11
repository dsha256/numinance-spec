// Command messaging-slack is the live build of the messaging-slack provider: a capability provider of
// numinance.ports.messaging.v1 for one Slack workspace, the one the bot token of the broker belongs to. A plugin host launches it
// as a subprocess; run by hand it refuses and says so. It asks the host for a credential handle and sends every request through
// the egress proxy with that handle, so no bot token or Authorization header is ever in this process.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"

	"google.golang.org/grpc"

	"github.com/numinance/numinance-spec/plugins/official/internal/ghprovider"
	"github.com/numinance/numinance-spec/plugins/official/messaging-slack/provider"
	"github.com/numinance/numinance-spec/sdk/go/plugin"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "messaging-slack:", err)
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	digest, err := provider.ExecutableDigest()
	if err != nil {
		return err
	}
	return plugin.Serve(ctx, os.Getenv, os.Stdout, func(s *grpc.Server, rt plugin.Runtime) {
		host, derr := ghprovider.DialHost(rt.HostAddr)
		if derr != nil {
			fmt.Fprintln(os.Stderr, "messaging-slack:", derr)
			rt.Stop()
			return
		}
		transport := provider.Transport{RT: provider.NewLive(host.Routes())}
		provider.New(provider.PluginID, digest, transport, host, rt.Stop).Register(s)
	})
}
