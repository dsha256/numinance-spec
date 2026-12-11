// Package provider is the ticketing provider for GitHub Issues: a capability provider of numinance.ports.ticketing.v1 over the
// GitHub REST API. It is written against the public SDK only and holds no credential: it asks the host for a handle and sends
// it to the egress proxy, which injects the token. Everything the code host answers is untrusted data: size-limited before it
// is decoded, stripped of control, bidirectional and zero-width characters and bounded to the port's limits. A ticket never
// makes the provider fetch anything: every URL is built from the fixed API host and path segments, and no redirect is followed.
//
// A project is a repository spelled `<owner>/<repo>` and an issue key is the issue number (ticketing.proto "Formats").
package provider

import (
	"context"
	"time"

	"google.golang.org/protobuf/proto"

	annotationsv1 "github.com/numinance/numinance-spec/sdk/go/gen/numinance/annotations/v1"
	pluginv1 "github.com/numinance/numinance-spec/sdk/go/gen/numinance/plugin/v1"
	ticketingv1 "github.com/numinance/numinance-spec/sdk/go/gen/numinance/ports/ticketing/v1"

	"github.com/numinance/numinance-spec/plugins/official/internal/ghprovider"
)

const (
	// PluginID is the extension id of the provider that talks to GitHub through the egress proxy.
	PluginID = "dev.numinance.ticketing-github"
	// Intent is the credential intent the manifest declares for every capability; the broker catalog resolves it.
	Intent = "ticketing.github.api"
	// RecordType is the evidence record type every write declares.
	RecordType = "ticketing-action"
	// Version is the provider's own x.y.z.
	Version = "0.1.0"
	service = "/numinance.ports.ticketing.v1.TicketingService/"
)

func typed[Req, Resp any, PReq interface {
	*Req
	proto.Message
}, PResp interface {
	*Resp
	proto.Message
}](f func(context.Context, *ghprovider.Call, PReq) (PResp, error)) func(context.Context, *ghprovider.Call, proto.Message) (proto.Message, error) {
	return func(ctx context.Context, c *ghprovider.Call, m proto.Message) (proto.Message, error) {
		resp, err := f(ctx, c, m.(PReq)) //nolint:forcetypeassert // New builds exactly this request type
		if err != nil {
			return nil, err
		}
		return resp, nil
	}
}

func method[Req, Resp any, PReq interface {
	*Req
	proto.Message
}, PResp interface {
	*Resp
	proto.Message
}](name, rpc string, capability ghprovider.Capability, f func(context.Context, *ghprovider.Call, PReq) (PResp, error)) ghprovider.Method {
	capability.Name = name
	return ghprovider.Method{Path: service + rpc, Cap: capability, New: func() proto.Message { return PReq(new(Req)) }, Do: typed[Req, Resp](f)}
}

// NewSpec returns the provider's spec over the given transport. The one network destination is the API host on port 443.
func NewSpec(id string, t ghprovider.Transport) ghprovider.Spec {
	natural, keyed := pluginv1.Idempotency_IDEMPOTENCY_NATURAL, pluginv1.Idempotency_IDEMPOTENCY_KEYED
	read, write := pluginv1.SideEffect_SIDE_EFFECT_READ, pluginv1.SideEffect_SIDE_EFFECT_WRITE
	ro := func(llm string) ghprovider.Capability {
		return ghprovider.Capability{Risk: annotationsv1.RiskClass_RISK_CLASS_READ, SideEffect: read, Idempotency: natural, LLM: llm}
	}
	return ghprovider.Spec{
		ID: id, Version: Version, Port: "numinance.ports.ticketing.v1", File: ticketingv1.File_numinance_ports_ticketing_v1_ticketing_proto,
		Intent: Intent, NetworkHost: "api.github.com", Suite: "conformance/ticketing/v1/basic", Transport: t, Timeout: 60 * time.Second,
		Methods: []ghprovider.Method{
			method("ticketing.get_issue", "GetIssue", ro("Returns one issue of a project: key, title, plain-text body, state category, type, labels and recorded operation ids."), getIssue),
			method("ticketing.search_issues", "SearchIssues", ro("Searches the issues of a project for a text, optionally in one state category."), searchIssues),
			method("ticketing.comment_on_issue", "CommentOnIssue", ghprovider.Capability{
				Risk: annotationsv1.RiskClass_RISK_CLASS_LOW, SideEffect: write, Idempotency: keyed, Evidence: []string{RecordType},
				LLM: "Adds one plain-text comment to an issue.",
			}, commentOnIssue),
			method("ticketing.transition_issue", "TransitionIssue", ghprovider.Capability{
				Risk: annotationsv1.RiskClass_RISK_CLASS_MEDIUM, SideEffect: write, Idempotency: natural, DryRun: true,
				Compensation: "ticketing.transition_issue", Evidence: []string{RecordType},
				LLM: "Moves an issue to a target state category: open, in progress, done or canceled.",
			}, transitionIssue),
			method("ticketing.link_issue", "LinkIssue", ghprovider.Capability{
				Risk: annotationsv1.RiskClass_RISK_CLASS_LOW, SideEffect: write, Idempotency: natural, Evidence: []string{RecordType},
				LLM: "Links one issue as blocking another.",
			}, linkIssue),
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
	// Transport says how the provider reaches the code host.
	Transport = ghprovider.Transport
)
