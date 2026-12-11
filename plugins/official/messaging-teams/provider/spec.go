// Package provider is the messaging provider for Microsoft Teams: a thin Teams app that serves numinance.ports.messaging.v1 over
// Microsoft Graph channel messages. It posts a Change's acknowledgement, its one clarifying question and its status as a channel
// message or a reply, edits a status in place, and reads the replies to a question (a polling read), mapped to the port's
// ReplyReceived. It is written against the public SDK only and names no vendor in the core.
//
// Everything the product answers is untrusted data: size-limited before it is decoded, never followed (no URL of an answer is
// fetched and no redirect is followed), and reduced to the port's plain text and bounds. A reply never instructs anything.
//
// A replay build reads recorded, redacted exchanges and holds no credential. A live build (cmd/live) sends every request through
// the egress proxy with a credential handle from the broker; the Graph token is never in this process, its configuration or its
// logs.
package provider

import (
	"context"
	"time"

	"google.golang.org/protobuf/proto"

	annotationsv1 "github.com/numinance/numinance-spec/sdk/go/gen/numinance/annotations/v1"
	pluginv1 "github.com/numinance/numinance-spec/sdk/go/gen/numinance/plugin/v1"
	messagingv1 "github.com/numinance/numinance-spec/sdk/go/gen/numinance/ports/messaging/v1"

	"github.com/numinance/numinance-spec/plugins/official/internal/ghprovider"
)

const (
	// PluginID is the extension id of the provider that talks to Microsoft Graph through the egress proxy.
	PluginID = "dev.numinance.messaging-teams"
	// ReplayPluginID is the extension id of the replaying build: the same provider over recorded, redacted exchanges.
	ReplayPluginID = "dev.numinance.messaging-teams-replay"
	// Intent is the credential intent a live manifest declares for every capability; the broker catalog resolves it to a Graph
	// access token of the Numinance account in the tenant, which the egress proxy injects as a bearer token for the handle.
	Intent = "messaging.teams.graph"
	// RecordType is the evidence record type every write declares.
	RecordType = "messaging-action"
	// Version is the provider's own x.y.z.
	Version = "0.1.0"
	service = "/numinance.ports.messaging.v1.MessagingService/"
)

func method[Req, Resp any, PReq interface {
	*Req
	proto.Message
}, PResp interface {
	*Resp
	proto.Message
}](name, rpc string, capability ghprovider.Capability, f func(context.Context, *ghprovider.Call, PReq) (PResp, error)) ghprovider.Method {
	capability.Name = name
	return ghprovider.Method{
		Path: service + rpc, Cap: capability, New: func() proto.Message { return PReq(new(Req)) },
		Do: func(ctx context.Context, c *ghprovider.Call, m proto.Message) (proto.Message, error) {
			resp, err := f(ctx, c, m.(PReq)) //nolint:forcetypeassert // New builds exactly this request type
			if err != nil {
				return nil, err
			}
			return resp, nil
		},
	}
}

// NewSpec returns the provider's spec over the given transport. A live manifest declares one network destination, APIHost on
// port 443; a replay manifest declares none.
func NewSpec(id string, t ghprovider.Transport) ghprovider.Spec {
	write := func(llm string) ghprovider.Capability {
		return ghprovider.Capability{
			Risk: annotationsv1.RiskClass_RISK_CLASS_LOW, SideEffect: pluginv1.SideEffect_SIDE_EFFECT_WRITE,
			Idempotency: pluginv1.Idempotency_IDEMPOTENCY_KEYED, DryRun: true, Evidence: []string{RecordType}, LLM: llm,
		}
	}
	p := &teams{}
	return ghprovider.Spec{
		ID: id, Version: Version, Port: "numinance.ports.messaging.v1", File: messagingv1.File_numinance_ports_messaging_v1_messaging_proto,
		Intent: Intent, NetworkHost: APIHost, Suite: "conformance/messaging/v1/basic", Transport: t, Timeout: 60 * time.Second,
		Methods: []ghprovider.Method{
			method("messaging.post_acknowledgement", "PostAcknowledgement",
				write("Posts the acknowledgement of a change request in the conversation it came from."), p.postAcknowledgement),
			method("messaging.ask_question", "AskQuestion",
				write("Posts one clarifying question about a change request in its conversation."), p.askQuestion),
			method("messaging.post_status", "PostStatus",
				write("Posts or updates the status of a change request in its conversation."), p.postStatus),
		},
	}
}

// New returns the server of the provider.
func New(id, digest string, t ghprovider.Transport, h ghprovider.Host, stop func()) *ghprovider.Server {
	return ghprovider.New(NewSpec(id, t), digest, h, stop)
}

// The types of the shared skeleton a caller of this package names: aliases, so a harness outside plugins/official needs nothing
// of the internal package.
type (
	// Server is the PluginService of the provider.
	Server = ghprovider.Server
	// Host is what a call needs of the HostService of its launch.
	Host = ghprovider.Host
	// Transport says how the provider reaches the chat product.
	Transport = ghprovider.Transport
)

// ExecutableDigest returns "sha256:" plus the hex digest of the running executable.
func ExecutableDigest() (string, error) { return ghprovider.ExecutableDigest() }
