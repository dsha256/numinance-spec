package replay_test

import (
	"errors"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/numinance/numinance-spec/plugins/official/messaging-teams/replay"
)

// TestEmbedded_IsRedactedAndInvented: the cassette says how it was made, and holds nothing that looks like a token, no tenant or
// SharePoint URL, and only invented ids: every GUID has the kit's prefix and every channel a kit name.
func TestEmbedded_IsRedactedAndInvented(t *testing.T) {
	b := replay.Embedded()
	c, err := replay.Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Interactions) == 0 {
		t.Fatal("the cassette holds no exchange")
	}
	if regexp.MustCompile(`eyJ[A-Za-z0-9_-]{8,}|(?i)bearer |access_token|refresh_token`).Match(b) {
		t.Error("the cassette holds a string shaped like a token")
	}
	if regexp.MustCompile(`(?i)https?://[a-z0-9.-]*(sharepoint\.com|microsoft\.com|office\.com)`).Match(b) {
		t.Error("the cassette names a tenant URL")
	}
	for _, id := range regexp.MustCompile(`[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}`).FindAll(b, -1) {
		if !strings.HasPrefix(string(id), "00000000-0000-4000-8000-") {
			t.Errorf("id %q is not one of the kit's invented ids", id)
		}
	}
	for _, ch := range regexp.MustCompile(`19:[^@"]*@thread`).FindAll(b, -1) {
		if !strings.HasPrefix(string(ch), "19:kit") {
			t.Errorf("channel %q is not one of the kit's invented channels", ch)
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
			r, _ := http.NewRequestWithContext(t.Context(), http.MethodGet,
				"https://graph.microsoft.com/v1.0/teams/00000000-0000-4000-8000-00000000a001/channels/19:kitnone@thread.tacv2/messages?$top=50", http.NoBody)
			return r
		}},
		{"another host", func() *http.Request {
			r, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://evil.example.test/v1.0/me", http.NoBody)
			return r
		}},
		{"a request that authenticates", func() *http.Request {
			r, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://graph.microsoft.com/v1.0/me", http.NoBody)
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
		`{"redaction":"x","interactions":[{"method":"POST","path":"/v1.0/x","status":200,"request":[1]}]}`,
		`{"redaction":"x","interactions":[]} {}`,
	} {
		if _, err := replay.Parse([]byte(b)); err == nil {
			t.Errorf("Parse(%s) = nil error, want a refusal", b)
		}
	}
}
