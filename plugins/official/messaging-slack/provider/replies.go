package provider

import (
	"context"
	"net/url"
	"strconv"
	"strings"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	pluginv1 "github.com/numinance/numinance-spec/sdk/go/gen/numinance/plugin/v1"
	messagingv1 "github.com/numinance/numinance-spec/sdk/go/gen/numinance/ports/messaging/v1"
)

// repliesLimit is the page of conversations.replies a read asks for; a thread with more replies after the question is read up to
// this many (the Engine asks one question and waits for one answer).
const repliesLimit = "200"

// Reader reads the replies posted after a message, with conversations.replies (a polling read), and maps each to the port's
// ReplyReceived, the payload of the ReceiveReply event. plugin/v1 does not yet define how a provider delivers the event to the
// host, so this is the provider's half of that path: whoever polls calls Replies and hands each reply to the intake path.
// Events API delivery is not used: it needs the app's signing secret to authenticate a request, and this process holds no secret.
type Reader struct {
	t    Transport
	host Host
}

// NewReader returns the reader over the given transport. A live reader asks host for a credential handle of Intent per read.
func NewReader(t Transport, host Host) *Reader { return &Reader{t: t, host: host} }

// Replies returns the replies in conv after the message after, oldest first, and how many replies it refused. A thread of conv
// names the thread to read; with none, the thread is the one under after (a question posted at the top level of the channel).
// A reply is refused, never repaired or truncated, when its text is over 16384 bytes after it is reduced to plain text, when it
// names no usable author or when its id or time is not in the product's form. invocation names the call a credential handle is
// asked for.
func (r *Reader) Replies(ctx context.Context, invocation string, conv *messagingv1.Conversation, after string) ([]*messagingv1.ReplyReceived, int, error) {
	if err := validConversation(conv); err != nil {
		return nil, 0, err
	}
	afterAt, ok := parseTS(after)
	if !idRe.MatchString(after) || !ok {
		return nil, 0, invalid(msgAfter)
	}
	cl := client{rt: r.t.RT}
	if !r.t.Replay {
		h, err := r.host.Credential(ctx, invocation, Intent)
		if err != nil || h == "" {
			return nil, 0, fail(pluginv1.Reason_REASON_UPSTREAM_UNAVAILABLE, msgUnavailable)
		}
		cl.handle = h
	}
	thread := conv.GetThread()
	if thread == "" {
		thread = after
	}
	var h history
	q := url.Values{"channel": {conv.GetChannel()}, "ts": {thread}, "oldest": {after}, "limit": {repliesLimit}}
	if err := cl.get(ctx, "conversations.replies", q, &h); err != nil {
		return nil, 0, failure(ctx, err)
	}
	var out []*messagingv1.ReplyReceived
	refused := 0
	for _, m := range h.Messages {
		if m.TS == thread {
			continue // the parent of the thread
		}
		if m.Subtype != "" && m.Subtype != "bot_message" && m.Subtype != "thread_broadcast" {
			continue // a join, a topic change and other events are not replies
		}
		at, ok := parseTS(m.TS)
		if !ok || !idRe.MatchString(m.TS) {
			refused++
			continue
		}
		if !at.After(afterAt) {
			continue
		}
		rr, ok := reply(conv.GetChannel(), m, at)
		if !ok {
			refused++
			continue
		}
		out = append(out, rr)
	}
	return out, refused, nil
}

// reply maps one Slack message onto a ReplyReceived, or reports that it cannot be one within the port's bounds.
func reply(channel string, m message, at time.Time) (*messagingv1.ReplyReceived, bool) {
	author := m.User
	if author == "" {
		author = m.BotID // a bot message of an integration has no user
	}
	if author == "" || len(author) > maxAuthor || !printable(author, false) {
		return nil, false
	}
	if m.ThreadTS != "" && !idRe.MatchString(m.ThreadTS) {
		return nil, false
	}
	text := incoming(m.Text)
	if len(text) > maxReplyText {
		return nil, false
	}
	name := ""
	switch {
	case m.UserProfile != nil && m.UserProfile.DisplayName != "":
		name = m.UserProfile.DisplayName
	case m.UserProfile != nil:
		name = m.UserProfile.RealName
	case m.BotProfile != nil:
		name = m.BotProfile.Name
	}
	inReplyTo := ""
	if m.ThreadTS != m.TS {
		inReplyTo = m.ThreadTS
	}
	return &messagingv1.ReplyReceived{
		Conversation:      &messagingv1.Conversation{Channel: channel, Thread: m.ThreadTS},
		MessageId:         m.TS,
		InReplyTo:         inReplyTo,
		AuthorId:          author,
		AuthorDisplayName: incomingName(name),
		AuthorIsBot:       m.BotID != "" || m.AppID != "" || m.Subtype == "bot_message",
		Text:              text,
		ReceivedAt:        timestamppb.New(at),
	}, true
}

// parseTS reads a Slack message timestamp, seconds and a six-digit fraction ("1700000000.000100").
func parseTS(ts string) (time.Time, bool) {
	sec, frac, ok := strings.Cut(ts, ".")
	if !ok || len(frac) != 6 || sec == "" || len(sec) > 12 {
		return time.Time{}, false
	}
	s, err1 := strconv.ParseInt(sec, 10, 64)
	us, err2 := strconv.ParseInt(frac, 10, 64)
	if err1 != nil || err2 != nil || s < 0 || us < 0 {
		return time.Time{}, false
	}
	return time.Unix(s, us*1000).UTC(), true
}
