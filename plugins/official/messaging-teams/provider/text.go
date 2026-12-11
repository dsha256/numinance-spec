package provider

import (
	"html"
	"regexp"
	"strings"
	"unicode"
)

// marker is the reference line every message the provider posts ends with: the kind of message, the change id and the first 16
// bytes of the SHA-256 of the host's idempotency key, never the key itself. Graph keeps no metadata on a channel message that the
// provider could set and read back, so the reference is part of the visible text. A repeat of a call finds the message it posted
// by the hash, and an edit checks the kind and the change of the message it is asked to edit. Anyone in the channel can write the
// same line, so a message counts as the provider's only when its author is the account of the credential in use (GET /me).
type marker struct {
	kind, changeID, op string
}

func (m marker) String() string { return "ref numinance/" + m.kind + "/" + m.changeID + "/" + m.op }

var markerRe = regexp.MustCompile(`ref numinance/(acknowledgement|question|status)/(chg_[0-9a-f]{32})/([0-9a-f]{32})`)

// parseMarker returns the last reference line of a message body, the one the provider appends; it says nothing about who wrote
// it.
func parseMarker(b body) (marker, bool) {
	all := markerRe.FindAllStringSubmatch(plain(b), -1)
	if len(all) == 0 {
		return marker{}, false
	}
	last := all[len(all)-1]
	return marker{kind: last[1], changeID: last[2], op: last[3]}, true
}

// outgoing is the HTML body the provider posts: the Engine's text and, when there is one, the link on its own line, then the
// reference line. Every character HTML reads as markup (&, <, >, " and ') is escaped, so nothing in the text can become a tag: a
// Teams mention is an <at> element with an entry in the message's mentions, a link with hidden text is an <a> element, and
// formatting is an element, so none of them can appear. The message carries no mentions and no attachments. Line breaks are the
// only element the provider writes.
func outgoing(text, link string, m marker) string {
	if link != "" {
		text += "\n" + link
	}
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		lines[i] = html.EscapeString(l)
	}
	return strings.Join(lines, "<br>") + "<br><br>" + html.EscapeString(m.String())
}

// plain turns a message body into text: for an HTML body, every element is removed (a line break and the end of a paragraph or
// a block become a line feed; an unterminated tag ends the text) and HTML's character references are decoded once. A mention
// stays the name it shows; it is never resolved.
func plain(b body) string {
	if !strings.EqualFold(b.ContentType, "html") {
		return b.Content
	}
	var out strings.Builder
	s := b.Content
	for {
		i := strings.IndexByte(s, '<')
		if i < 0 {
			out.WriteString(s)
			break
		}
		out.WriteString(s[:i])
		j := strings.IndexByte(s[i:], '>')
		if j < 0 {
			break
		}
		name := strings.ToLower(strings.TrimSpace(strings.TrimSuffix(s[i+1:i+j], "/")))
		if f := strings.Fields(name); len(f) > 0 {
			name = f[0]
		}
		switch name {
		case "br", "/p", "/div", "/li":
			out.WriteByte('\n')
		}
		s = s[i+j+1:]
	}
	return strings.TrimSpace(html.UnescapeString(out.String()))
}

// incoming turns the body of a reply into the port's plain text: the body is reduced to text (plain), white space other than tab
// and line feed becomes a space, and every character outside the printable categories (control, format, bidirectional,
// zero-width, private use, unassigned) is dropped. The result is untrusted data and is never repaired beyond this.
func incoming(b body) string { return printableOnly(plain(b)) }

func printableOnly(s string) string {
	s = strings.ToValidUTF8(s, "")
	var out strings.Builder
	out.Grow(len(s))
	for _, r := range s {
		switch {
		case r == '\t' || r == '\n' || r == ' ':
			out.WriteRune(r)
		case unicode.In(r, unicode.L, unicode.M, unicode.N, unicode.P, unicode.S):
			out.WriteRune(r)
		case unicode.Is(unicode.Zs, r):
			out.WriteByte(' ')
		}
	}
	return out.String()
}

// incomingName is a display name: one line of printable text, at most 256 bytes, or empty when it cannot be one.
func incomingName(s string) string {
	s = strings.TrimSpace(strings.NewReplacer("\t", " ", "\n", " ").Replace(printableOnly(s)))
	if len(s) > maxAuthor {
		return ""
	}
	return s
}
