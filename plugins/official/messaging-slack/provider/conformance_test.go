package provider_test

import (
	"errors"
	"testing"

	messagingkit "github.com/numinance/numinance-spec/conformance/messaging/v1"
)

// TestConformance_ReplayingSlackProviderPassesEveryCase runs the messaging kit against the replaying build of the provider: every
// case, none skipped. The cassette is one workspace whose state moves from case to case (the first acknowledgement changes what
// the next read answers), so the cases run in the kit's order against one provider.
func TestConformance_ReplayingSlackProviderPassesEveryCase(t *testing.T) {
	cases := messagingkit.Cases()
	if len(cases) != 14 {
		t.Fatalf("the kit has %d cases, want 14", len(cases))
	}
	s := subject(t, newTarget(t))
	for _, c := range cases {
		t.Run(c.ID, func(t *testing.T) {
			err := c.Check(t.Context(), s)
			if errors.Is(err, messagingkit.ErrNotApplicable) {
				t.Fatalf("%s (%s) was skipped: %v; the Slack provider must run every case", c.ID, c.Name, err)
			}
			if err != nil {
				t.Errorf("%s (%s): %v", c.ID, c.Name, err)
			}
		})
	}
}
