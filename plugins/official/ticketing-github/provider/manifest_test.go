package provider_test

import (
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	annotationsv1 "github.com/numinance/numinance-spec/sdk/go/gen/numinance/annotations/v1"
	pluginv1 "github.com/numinance/numinance-spec/sdk/go/gen/numinance/plugin/v1"
	ticketingv1 "github.com/numinance/numinance-spec/sdk/go/gen/numinance/ports/ticketing/v1"
)

func snake(name string) string {
	var b strings.Builder
	for i, r := range name {
		if r >= 'A' && r <= 'Z' {
			if i > 0 {
				b.WriteByte('_')
			}
			r += 'a' - 'A'
		}
		b.WriteRune(r)
	}
	return b.String()
}

// The manifest must satisfy the rules the plugin host applies at handshake: an entry for every RPC of the port, a risk floor at or
// above the action's, WRITE for a risk above READ, a fitting idempotency, dry run only where the RPC has one, the declared evidence,
// and one network destination, the API host on port 443.
func TestManifest_SatisfiesTheHostsRulesForThePort(t *testing.T) {
	t.Parallel()
	resp, err := server(newWorld(), &host{}).GetManifest(t.Context(), &pluginv1.GetManifestRequest{})
	if err != nil {
		t.Fatal(err)
	}
	m := resp.GetManifest()
	if len(m.GetPorts()) != 1 || m.GetPorts()[0] != "numinance.ports.ticketing.v1" {
		t.Errorf("ports = %v, want the ticketing port only", m.GetPorts())
	}
	byName := map[string]*pluginv1.CapabilityDescriptor{}
	for _, c := range m.GetCapabilities() {
		byName[c.GetName()] = c
	}
	methods := ticketingv1.File_numinance_ports_ticketing_v1_ticketing_proto.Services().ByName("TicketingService").Methods()
	if len(byName) != methods.Len() {
		t.Errorf("the manifest has %d capabilities for %d RPCs, want one each", len(byName), methods.Len())
	}
	for i := range methods.Len() {
		md := methods.Get(i)
		a, _ := proto.GetExtension(md.Options(), annotationsv1.E_Action).(*annotationsv1.ActionOptions)
		name := "ticketing." + snake(string(md.Name()))
		c, ok := byName[name]
		if !ok {
			t.Errorf("no capability %s", name)
			continue
		}
		if c.GetRiskFloor() < a.GetRisk() {
			t.Errorf("%s: risk floor %v is below the action risk %v", name, c.GetRiskFloor(), a.GetRisk())
		}
		if a.GetRisk() > annotationsv1.RiskClass_RISK_CLASS_READ && c.GetSideEffect() < pluginv1.SideEffect_SIDE_EFFECT_WRITE {
			t.Errorf("%s: side effect %v is below WRITE for a risk above READ", name, c.GetSideEffect())
		}
		if a.GetIdempotent() == (c.GetIdempotency() == pluginv1.Idempotency_IDEMPOTENCY_NONE) {
			t.Errorf("%s: idempotency %v does not fit an idempotent=%v RPC", name, c.GetIdempotency(), a.GetIdempotent())
		}
		if c.GetDryRun() != a.GetSupportsDryRun() {
			t.Errorf("%s: dry_run %v, want %v", name, c.GetDryRun(), a.GetSupportsDryRun())
		}
		for _, e := range a.GetEvidence() {
			if !slices.Contains(c.GetEvidenceDeclared(), e) {
				t.Errorf("%s: evidence %q is not declared", name, e)
			}
		}
		if n := c.GetNetworkIntents(); len(n) != 1 || n[0].GetHost() != "api.github.com" || n[0].GetPort() != 443 {
			t.Errorf("%s: network intents = %v, want api.github.com:443 only", name, n)
		}
	}
}
