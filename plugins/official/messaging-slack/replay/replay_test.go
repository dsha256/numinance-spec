package replay_test

import (
	"errors"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/numinance/numinance-spec/plugins/official/messaging-slack/replay"
)

// TestEmbedded_IsRedactedAndInvented: the cassette says how it was made, and holds nothing that looks like a Slack token, a
// workspace URL off the reserved .test domain or an id outside the kit's invented prefixes.
func TestEmbedded_IsRedactedAndInvented(t *testing.T) {
	b := replay.Embedded()
	c, err := replay.Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Interactions) == 0 {
		t.Fatal("the cassette holds no exchange")
	}
	if regexp.MustCompile(`xox[abeoprs]-|xapp-`).Match(b) {
		t.Error("the cassette holds a string shaped like a Slack token")
	}
	if regexp.MustCompile(`slack\.com/|\.slack\.com`).Match(b) {
		t.Error("the cassette names a Slack workspace URL")
	}
	for _, id := range regexp.MustCompile(`"(?:user|bot_id|app_id|team_id|channel)":"([^"]*)"`).FindAllSubmatch(b, -1) {
		if !strings.Contains(string(id[1]), "KIT") {
			t.Errorf("id %q is not one of the kit's invented ids", id[1])
		}
	}
}

func TestReplay_FailsClosed(t *testing.T) {
	tr, err := replay.Transport()
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		req  func() *http.Request
	}{
		{"an unrecorded request", func() *http.Request {
			r, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://slack.com/api/conversations.history?channel=C0KITNONE", http.NoBody)
			return r
		}},
		{"another host", func() *http.Request {
			r, _ := http.NewRequestWithContext(t.Context(), http.MethodPost, "https://evil.example.test/api/auth.test", http.NoBody)
			return r
		}},
		{"a request that authenticates", func() *http.Request {
			r, _ := http.NewRequestWithContext(t.Context(), http.MethodPost, "https://slack.com/api/auth.test", http.NoBody)
			r.Header.Set("Authorization", "Bearer redacted")
			return r
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp, err := tr.RT.RoundTrip(tt.req())
			if err == nil {
				_ = resp.Body.Close()
			}
			if !errors.Is(err, replay.ErrNoRecording) {
				t.Errorf("RoundTrip = %v, want ErrNoRecording", err)
			}
		})
	}
}

func TestParse_RefusesAnIncompleteCassette(t *testing.T) {
	for _, b := range []string{
		`{"interactions":[]}`,
		`{"redaction":"x","interactions":[{"method":"GET","status":200}]}`,
		`{"redaction":"x","interactions":[],"extra":1}`,
		`{"redaction":"x","interactions":[{"method":"POST","path":"/api/x","status":200,"request":[1]}]}`,
		`{"redaction":"x","interactions":[]} {}`,
	} {
		if _, err := replay.Parse([]byte(b)); err == nil {
			t.Errorf("Parse(%s) = nil error, want a refusal", b)
		}
	}
}
