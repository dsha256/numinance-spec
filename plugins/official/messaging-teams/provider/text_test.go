package provider

import (
	"strings"
	"testing"
)

func TestOutgoing_EscapesEverythingHTMLReads(t *testing.T) {
	m := marker{kind: kindStatus, changeID: "chg_0123456789abcdef0123456789abcdef", op: "00112233445566778899aabbccddeeff"}
	ref := "<br><br>ref numinance/status/chg_0123456789abcdef0123456789abcdef/00112233445566778899aabbccddeeff"
	tests := []struct {
		name, text, link, want string
	}{
		{name: "plain text with a link", text: "hello", link: "https://x.example.test/a?b=1&c=2", want: "hello<br>https://x.example.test/a?b=1&amp;c=2"},
		{
			name: "a mention element and a link element", text: `<at id="0">All</at> <a href="https://evil.example.test">click</a>`,
			want: "&lt;at id=&#34;0&#34;&gt;All&lt;/at&gt; &lt;a href=&#34;https://evil.example.test&#34;&gt;click&lt;/a&gt;",
		},
		{name: "a reference already written", text: "&amp; &lt; it's", want: "&amp;amp; &amp;lt; it&#39;s"},
		{name: "lines become line breaks", text: "a\nb", want: "a<br>b"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := outgoing(tt.text, tt.link, m); got != tt.want+ref {
				t.Errorf("outgoing(%q, %q) = %q, want %q", tt.text, tt.link, got, tt.want+ref)
			}
		})
	}
}

func TestIncoming_ReducesAReplyToPlainText(t *testing.T) {
	tests := []struct {
		name string
		in   body
		want string
	}{
		{name: "elements are removed and references decoded once", in: body{"html", "<p>a &lt;b&gt; &amp;lt; <b>bold</b></p>"}, want: "a <b> &lt; bold"},
		{name: "a mention stays the name it shows", in: body{"html", `<at id="0">Robin</at> yes`}, want: "Robin yes"},
		{name: "line breaks and paragraphs become line feeds", in: body{"html", "<p>one</p><p>two<br/>three</p>"}, want: "one\ntwo\nthree"},
		{name: "an unterminated element ends the text", in: body{"html", "ok <span title="}, want: "ok"},
		{name: "a text body is taken as it is", in: body{"text", "<b>x</b>"}, want: "<b>x</b>"},
		{name: "control, bidirectional and zero-width characters are dropped", in: body{"text", "ok\r\x00\u202e\u200b\u2066done"}, want: "okdone"},
		{name: "tab and line feed stay, other space becomes a space", in: body{"text", "a\tb\nc\u00a0d"}, want: "a\tb\nc d"},
		{name: "invalid UTF-8 is dropped", in: body{"text", "a\xffb"}, want: "ab"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := incoming(tt.in); got != tt.want {
				t.Errorf("incoming(%q) = %q, want %q", tt.in.Content, got, tt.want)
			}
		})
	}
	if got := incomingName(strings.Repeat("n", 257)); got != "" {
		t.Errorf("incomingName(257 bytes) = %q, want empty", got)
	}
}

func TestParseMarker_ReadsTheLastReferenceLine(t *testing.T) {
	m := marker{kind: kindAcknowledgement, changeID: "chg_0123456789abcdef0123456789abcdef", op: "00112233445566778899aabbccddeeff"}
	quoted := marker{kind: kindStatus, changeID: "chg_fedcba9876543210fedcba9876543210", op: "ffeeddccbbaa99887766554433221100"}
	b := body{"html", outgoing("a quote of "+quoted.String(), "", m)}
	if got, ok := parseMarker(b); !ok || got != m {
		t.Errorf("parseMarker = %v, %v, want %v", got, ok, m)
	}
	if _, ok := parseMarker(body{"html", "<p>no reference</p>"}); ok {
		t.Error("parseMarker found a reference in a message without one")
	}
}

func TestSplitChannel_AcceptsOnlyTeamAndChannel(t *testing.T) {
	team, ch, ok := splitChannel("00000000-0000-4000-8000-00000000a001:19:kitmain@thread.tacv2")
	if !ok || team != "00000000-0000-4000-8000-00000000a001" || ch != "19:kitmain@thread.tacv2" {
		t.Errorf("splitChannel(valid) = %q, %q, %v", team, ch, ok)
	}
	for _, c := range []string{
		"", "C0KITMAIN", "00000000-0000-4000-8000-00000000a001", "00000000-0000-4000-8000-00000000a001:general",
		"x:19:kitmain@thread.tacv2", "00000000-0000-4000-8000-00000000a001:19:a/b@thread.tacv2",
	} {
		if _, _, ok := splitChannel(c); ok {
			t.Errorf("splitChannel(%q) accepted a channel not of the Teams form", c)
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
