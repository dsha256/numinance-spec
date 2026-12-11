package provider

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	ticketingv1 "github.com/numinance/numinance-spec/sdk/go/gen/numinance/ports/ticketing/v1"
)

// The grammar of ticketing.proto ("Formats") narrowed to the code host: a project is exactly `<owner>/<repo>` and an issue key is
// an issue number. A request that breaks it ends INVALID_ARGUMENT and never reaches the code host.
var (
	segmentRe  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,99}$`)
	issueKeyRe = regexp.MustCompile(`^[1-9]\d{0,9}$`)
	// htmlCommentRe matches a Markdown body's HTML comments: hidden from a person who reads the issue, so they are dropped and a
	// model reads no more of the ticket than a person sees.
	htmlCommentRe = regexp.MustCompile(`(?s)<!--.*?(-->|$)`)
)

const (
	maxSearchText = 256
	maxCommentLen = 8192
	maxBodyBound  = 65536
	maxResults    = 50
)

func validProject(p string) bool {
	owner, name, ok := strings.Cut(p, "/")
	return ok && !strings.Contains(p, "..") && segmentRe.MatchString(owner) && segmentRe.MatchString(name)
}

func validIssueKey(k string) bool { return issueKeyRe.MatchString(k) }

func printableRune(r rune) bool {
	return r == ' ' || unicode.IsLetter(r) || unicode.IsMark(r) || unicode.IsNumber(r) || unicode.IsPunct(r) || unicode.IsSymbol(r)
}

// validSearchText: at most 256 printable bytes (empty matches every issue).
func validSearchText(t string) bool {
	if len(t) > maxSearchText || !utf8.ValidString(t) {
		return false
	}
	for _, r := range t {
		if !printableRune(r) {
			return false
		}
	}
	return true
}

// validCommentBody: 1 to 8192 bytes of valid UTF-8 text; a line feed and a tab are layout, every other control, bidirectional
// and zero-width character is refused, because a comment is read by people and such characters can disguise what it says.
func validCommentBody(b string) bool {
	if len(b) < 1 || len(b) > maxCommentLen || !utf8.ValidString(b) {
		return false
	}
	for _, r := range b {
		if r != '\n' && r != '\t' && !printableRune(r) {
			return false
		}
	}
	return true
}

func knownState(s ticketingv1.IssueStateCategory) bool {
	return s >= ticketingv1.IssueStateCategory_ISSUE_STATE_CATEGORY_OPEN && s <= ticketingv1.IssueStateCategory_ISSUE_STATE_CATEGORY_CANCELED
}

// sanitize makes a string the code host returned fit the port's text rules: it keeps the printable characters, turns other white
// space into a space and drops every control, bidirectional, zero-width and other format character. With layout set (a body) a
// line feed and a tab survive and a carriage return becomes a line feed; without it they become spaces.
func sanitize(s string, layout bool) string {
	s = strings.ToValidUTF8(s, "�")
	if layout {
		s = strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
	}
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch {
		case r == '\n' || r == '\t':
			if layout {
				b.WriteRune(r)
			} else {
				b.WriteByte(' ')
			}
		case printableRune(r):
			b.WriteRune(r)
		case unicode.Is(unicode.Zs, r) || unicode.Is(unicode.Zl, r) || unicode.Is(unicode.Zp, r) || r == '\r':
			b.WriteByte(' ')
		}
	}
	return strings.TrimSpace(b.String())
}

// plainText renders a Markdown body as plain text: hidden HTML comments are dropped and the rest is kept as characters (Markdown
// is readable as text, and no link in it is ever followed), then sanitized.
func plainText(markdown string) string {
	return sanitize(htmlCommentRe.ReplaceAllString(markdown, ""), true)
}

// cutAt returns the longest prefix of s of at most limit bytes that ends at a character boundary, and whether s was longer.
func cutAt(s string, limit int) (string, bool) {
	if len(s) <= limit {
		return s, false
	}
	cut := limit
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut], true
}

func marker(digest string) string { return "<!-- numinance:" + digest + " -->" }

// commentBody is the Markdown the provider posts for a plain-text comment: the text in a fenced code block longer than any run
// of backticks in it, so a mention, a link, an image or any other markup in the text stays characters and notifies nobody,
// followed by the hidden marker of the host's key.
func commentBody(text, digest string) string {
	longest, run := 0, 0
	for _, r := range text {
		if r == '`' {
			run++
			longest = max(longest, run)
			continue
		}
		run = 0
	}
	fence := strings.Repeat("`", max(3, longest+1))
	return fence + "text\n" + text + "\n" + fence + "\n" + marker(digest)
}
