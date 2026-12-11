package provider

import (
	"strings"
	"unicode"
)

// outgoing is the message text the provider posts: the Engine's text and, when there is one, the link on its own line, with the
// three characters Slack reads as control sequences escaped (&, < and >, as the Slack formatting reference asks). Every mention,
// channel link, special mention (here, channel, everyone), user group and markup link is written inside angle brackets, so once
// they are escaped nothing in the text can mention anyone or become a link with hidden text. The request also turns mrkdwn off,
// so asterisks, underscores, tildes and back quotes stay characters.
func outgoing(text, link string) string {
	if link != "" {
		text += "\n" + link
	}
	return slackEscaper.Replace(text)
}

var slackEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;") //nolint:gochecknoglobals // stateless

var slackUnescaper = strings.NewReplacer("&lt;", "<", "&gt;", ">", "&amp;", "&") //nolint:gochecknoglobals // stateless

// incoming turns the text of a reply into the port's plain text: Slack's three escapes are decoded, white space other than tab
// and line feed becomes a space, and every character outside the printable categories (control, format, bidirectional,
// zero-width, private use, unassigned) is dropped. A mention stays the characters Slack stored, for instance <@U123>; it is
// never resolved. The result is untrusted data and is never repaired beyond this.
func incoming(s string) string {
	s = slackUnescaper.Replace(strings.ToValidUTF8(s, ""))
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch {
		case r == '\t' || r == '\n' || r == ' ':
			b.WriteRune(r)
		case unicode.In(r, unicode.L, unicode.M, unicode.N, unicode.P, unicode.S):
			b.WriteRune(r)
		case unicode.Is(unicode.Zs, r):
			b.WriteByte(' ')
		}
	}
	return b.String()
}

// incomingName is a display name: one line of printable text, at most 256 bytes, or empty when it cannot be one.
func incomingName(s string) string {
	s = strings.TrimSpace(strings.NewReplacer("\t", " ", "\n", " ").Replace(incoming(s)))
	if len(s) > maxAuthor {
		return ""
	}
	return s
}
