package provider

import (
	"strings"
	"testing"
)

func TestOutgoing_EscapesEverySequenceSlackReads(t *testing.T) {
	tests := []struct {
		name, text, link, want string
	}{
		{name: "plain text with a link", text: "hello", link: "https://x.example.test/a?b=1&c=2", want: "hello\nhttps://x.example.test/a?b=1&amp;c=2"},
		{name: "user, group and channel mentions", text: "<@U1> <!subteam^S1> <!here> <!channel>", want: "&lt;@U1&gt; &lt;!subteam^S1&gt; &lt;!here&gt; &lt;!channel&gt;"},
		{name: "a link with hidden text", text: "<https://evil.example.test|click>", want: "&lt;https://evil.example.test|click&gt;"},
		{name: "an escape already written", text: "&amp; &lt;", want: "&amp;amp; &amp;lt;"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := outgoing(tt.text, tt.link); got != tt.want {
				t.Errorf("outgoing(%q, %q) = %q, want %q", tt.text, tt.link, got, tt.want)
			}
		})
	}
}

func TestIncoming_ReducesAReplyToPlainText(t *testing.T) {
	tests := []struct {
		name, in, want string
	}{
		{name: "escapes are decoded once", in: "a &lt;b&gt; &amp;lt;", want: "a <b> &lt;"},
		{name: "a mention stays its characters", in: "<@U0KIT> yes", want: "<@U0KIT> yes"},
		{name: "control, bidirectional and zero-width characters are dropped", in: "ok\r\x00\u202e\u200b\u2066done", want: "okdone"},
		{name: "tab and line feed stay, other space becomes a space", in: "a\tb\nc\u00a0d", want: "a\tb\nc d"},
		{name: "invalid UTF-8 is dropped", in: "a\xffb", want: "ab"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := incoming(tt.in); got != tt.want {
				t.Errorf("incoming(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
	if got := incomingName(strings.Repeat("n", 257)); got != "" {
		t.Errorf("incomingName(257 bytes) = %q, want empty", got)
	}
}

func TestParseTS_ReadsOnlySlacksForm(t *testing.T) {
	for _, ts := range []string{"1700000000.000100", "0.000000"} {
		if _, ok := parseTS(ts); !ok {
			t.Errorf("parseTS(%q) refused a Slack timestamp", ts)
		}
	}
	for _, ts := range []string{"", "1700000000", "1700000000.1", "abc.000100", "1700000000.00010x", "-1.000000", "1234567890123.000000"} {
		if _, ok := parseTS(ts); ok {
			t.Errorf("parseTS(%q) accepted a malformed timestamp", ts)
		}
	}
}

func TestValidLink_AcceptsOnlyAnAbsoluteHTTPSURL(t *testing.T) {
	for _, l := range []string{"", "https://numinance.example.test/changes/chg_1"} {
		if err := validLink(l); err != nil {
			t.Errorf("validLink(%q) = %v, want nil", l, err)
		}
	}
	for _, l := range []string{"http://x.example.test/", "/changes/1", "https://", "https://u:p@x.example.test/", "https://x.example.test/\n", "https://x.example.test/" + strings.Repeat("a", 1024)} {
		if err := validLink(l); err == nil {
			t.Errorf("validLink(%q) = nil, want a rejection", l)
		}
	}
}
