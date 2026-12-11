package provider

import (
	"cmp"
	"context"
	"net/http"
	"slices"
	"strconv"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	pluginv1 "github.com/numinance/numinance-spec/sdk/go/gen/numinance/plugin/v1"
	messagingv1 "github.com/numinance/numinance-spec/sdk/go/gen/numinance/ports/messaging/v1"
)

// Reader reads the replies posted after a message, with the replies of its thread in Graph (a polling read), and maps each to
// the port's ReplyReceived, the payload of the ReceiveReply event. plugin/v1 does not yet define how a provider delivers the event
// to the host, so this is the provider's half of that path: whoever polls calls Replies and hands each reply to the intake path.
// Graph change notifications and Bot Framework activities are not used: both need an endpoint that receives calls and a secret
// or a key to check them, and this process receives nothing and holds no secret.
type Reader struct {
	t    Transport
	host Host
}

// NewReader returns the reader over the given transport. A live reader asks host for a credential handle of Intent per read.
func NewReader(t Transport, host Host) *Reader { return &Reader{t: t, host: host} }

// Replies returns the replies in conv after the message after, oldest first, and how many replies it refused. A thread of conv
// names the thread to read; with none, the thread is the one under after (a question posted at the top level of the channel).
// Graph's message ids grow with the time a message was created, so "after" is a larger id. A reply is refused, never repaired
// or truncated, when its text is over 16384 bytes after it is reduced to plain text, when it names no usable author or when its
// id, thread or time is not in the product's form. invocation names the call a credential handle is asked for. One page of 50
// replies is read.
func (r *Reader) Replies(ctx context.Context, invocation string, conv *messagingv1.Conversation, after string) ([]*messagingv1.ReplyReceived, int, error) {
	if err := validConversation(conv); err != nil {
		return nil, 0, err
	}
	if !idRe.MatchString(after) || !messageIDRe.MatchString(after) {
		return nil, 0, invalid(msgAfter)
	}
	afterID, err := strconv.ParseUint(after, 10, 64)
	if err != nil {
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
	thread := &messagingv1.Conversation{Channel: conv.GetChannel(), Thread: conv.GetThread()}
	if thread.Thread == "" {
		thread.Thread = after
	}
	var pg page
	if err := cl.do(ctx, http.MethodGet, recentQuery, nil, &pg, messages(thread)...); err != nil {
		return nil, 0, failure(ctx, err)
	}
	type numbered struct {
		id uint64
		r  *messagingv1.ReplyReceived
	}
	var got []numbered
	refused := 0
	for _, m := range pg.Value {
		if m.MessageType != "message" || m.DeletedDateTime != nil {
			continue // a system event (a member added, a channel renamed) or a deleted reply is not a reply
		}
		id, err := strconv.ParseUint(m.ID, 10, 64)
		if err != nil || !messageIDRe.MatchString(m.ID) || m.ReplyToID != thread.Thread {
			refused++
			continue
		}
		if id <= afterID {
			continue
		}
		rr, ok := reply(thread, m)
		if !ok {
			refused++
			continue
		}
		got = append(got, numbered{id: id, r: rr})
	}
	slices.SortFunc(got, func(a, b numbered) int { return cmp.Compare(a.id, b.id) })
	out := make([]*messagingv1.ReplyReceived, 0, len(got))
	for _, n := range got {
		out = append(out, n.r)
	}
	return out, refused, nil
}

// reply maps one chatMessage onto a ReplyReceived, or reports that it cannot be one within the port's bounds. author_id is the
// stable Entra object id of a user, or the id of the application (a bot, a connector or a webhook) that wrote it; a renamed
// account keeps its id. author_is_bot is true for every application.
func reply(thread *messagingv1.Conversation, m message) (*messagingv1.ReplyReceived, bool) {
	if m.From == nil {
		return nil, false
	}
	who, isBot := m.From.User, false
	if m.From.Application != nil {
		who, isBot = m.From.Application, true
	}
	if who == nil || who.ID == "" || len(who.ID) > maxAuthor || !printable(who.ID, false) {
		return nil, false
	}
	at, err := time.Parse(time.RFC3339Nano, m.CreatedDateTime)
	if err != nil {
		return nil, false
	}
	text := incoming(m.Body)
	if len(text) > maxReplyText {
		return nil, false
	}
	return &messagingv1.ReplyReceived{
		Conversation:      &messagingv1.Conversation{Channel: thread.GetChannel(), Thread: thread.GetThread()},
		MessageId:         m.ID,
		InReplyTo:         m.ReplyToID,
		AuthorId:          who.ID,
		AuthorDisplayName: incomingName(who.DisplayName),
		AuthorIsBot:       isBot,
		Text:              text,
		ReceivedAt:        timestamppb.New(at.UTC()),
	}, true
}
