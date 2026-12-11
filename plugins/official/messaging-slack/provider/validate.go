package provider

import (
	"net/url"
	"regexp"
	"unicode"
	"unicode/utf8"

	messagingv1 "github.com/numinance/numinance-spec/sdk/go/gen/numinance/ports/messaging/v1"
)

// The grammars of messaging.proto (Formats).
var (
	idRe         = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:@-]{0,255}$`)
	changeIDRe   = regexp.MustCompile(`^chg_[0-9a-f]{32}$`)
	questionIDRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$`)
)

const (
	maxText      = 4000
	maxLink      = 1024
	maxReplyText = 16384
	maxAuthor    = 256
)

// printable reports whether s holds only Unicode categories L, M, N, P, S and U+0020, and tab and line feed when multiline.
func printable(s string, multiline bool) bool {
	if !utf8.ValidString(s) {
		return false
	}
	for _, r := range s {
		switch {
		case r == ' ', multiline && (r == '\t' || r == '\n'):
		case unicode.In(r, unicode.L, unicode.M, unicode.N, unicode.P, unicode.S):
		default:
			return false
		}
	}
	return true
}

// validConversation checks a conversation: a channel in its grammar and, when set, a thread in its grammar.
func validConversation(c *messagingv1.Conversation) error {
	switch {
	case c == nil:
		return invalid(msgConversation)
	case !idRe.MatchString(c.GetChannel()):
		return invalid(msgChannel)
	case c.GetThread() != "" && !idRe.MatchString(c.GetThread()):
		return invalid(msgThread)
	}
	return nil
}

// validPost checks what every write verb carries: the conversation, the change id and 1 to 4000 bytes of printable text.
func validPost(c *messagingv1.Conversation, changeID, text string) error {
	if err := validConversation(c); err != nil {
		return err
	}
	if !changeIDRe.MatchString(changeID) {
		return invalid(msgChangeID)
	}
	if text == "" || len(text) > maxText || !printable(text, true) {
		return invalid(msgText)
	}
	return nil
}

// validLink checks an optional link: an absolute https URL with a host and no user information, at most 1024 bytes.
func validLink(link string) error {
	if link == "" {
		return nil
	}
	u, err := url.Parse(link)
	if len(link) > maxLink || err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || !printable(link, false) {
		return invalid(msgLink)
	}
	return nil
}
