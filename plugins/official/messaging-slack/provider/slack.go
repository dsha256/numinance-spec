package provider

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/url"

	"google.golang.org/protobuf/types/known/structpb"

	pluginv1 "github.com/numinance/numinance-spec/sdk/go/gen/numinance/plugin/v1"
	messagingv1 "github.com/numinance/numinance-spec/sdk/go/gen/numinance/ports/messaging/v1"

	"github.com/numinance/numinance-spec/plugins/official/internal/ghprovider"
)

// Every message the provider posts carries Slack message metadata of eventType: the change id, the kind of message and a hash of
// the host's idempotency key. A repeat of a call finds the message it posted by the hash instead of posting again, and an edit
// checks the kind and the change of the message it is asked to edit. Metadata is readable by any member of the workspace, so it
// holds no text and the key only as a hash. Anyone can post a message with metadata of the same shape, so a message counts as
// the provider's only when its author is the bot user of the credential in use (auth.test).
const eventType = "numinance_message"

// The kinds of message the provider posts.
const (
	kindAcknowledgement = "acknowledgement"
	kindQuestion        = "question"
	kindStatus          = "status"
)

// How far back a repeat looks for the message it posted: the latest messages of the channel, or of the thread.
const (
	recentChannel = "50"
	recentThread  = "200"
)

type payload struct {
	Op         string `json:"op,omitempty"`
	ChangeID   string `json:"change_id"`
	Kind       string `json:"kind"`
	QuestionID string `json:"question_id,omitempty"`
}

type metadata struct {
	EventType    string  `json:"event_type"`
	EventPayload payload `json:"event_payload"`
}

// message is the part of a Slack message this provider reads. Every field is untrusted.
type message struct {
	Subtype     string `json:"subtype"`
	TS          string `json:"ts"`
	ThreadTS    string `json:"thread_ts"`
	User        string `json:"user"`
	BotID       string `json:"bot_id"`
	AppID       string `json:"app_id"`
	Text        string `json:"text"`
	UserProfile *struct {
		DisplayName string `json:"display_name"`
		RealName    string `json:"real_name"`
	} `json:"user_profile"`
	BotProfile *struct {
		Name string `json:"name"`
	} `json:"bot_profile"`
	Metadata *struct {
		EventType    string          `json:"event_type"`
		EventPayload json.RawMessage `json:"event_payload"`
	} `json:"metadata"`
}

// ours returns the message's metadata payload when the message carries the provider's event type; it says nothing about who
// posted it.
func (m *message) ours() (payload, bool) {
	var p payload
	if m.Metadata == nil || m.Metadata.EventType != eventType || json.Unmarshal(m.Metadata.EventPayload, &p) != nil {
		return payload{}, false
	}
	return p, true
}

// in reports whether the message sits in the conversation: at the top level of the channel, or in the thread.
func (m *message) in(c *messagingv1.Conversation) bool {
	if c.GetThread() == "" {
		return m.ThreadTS == "" || m.ThreadTS == m.TS
	}
	return m.ThreadTS == c.GetThread() && m.TS != c.GetThread()
}

type history struct {
	Messages []message `json:"messages"`
}

// postBody is a chat.postMessage request: plain text with markup parsing off, no name linking and no unfurling.
type postBody struct {
	Channel     string   `json:"channel"`
	ThreadTS    string   `json:"thread_ts,omitempty"`
	Text        string   `json:"text"`
	Mrkdwn      bool     `json:"mrkdwn"`
	Parse       string   `json:"parse"`
	LinkNames   bool     `json:"link_names"`
	UnfurlLinks bool     `json:"unfurl_links"`
	UnfurlMedia bool     `json:"unfurl_media"`
	Metadata    metadata `json:"metadata"`
}

// updateBody is a chat.update request. parse and link_names are sent because chat.update resets them to its own defaults
// otherwise; the metadata of the message is kept (an update without metadata retains it).
type updateBody struct {
	Channel   string `json:"channel"`
	TS        string `json:"ts"`
	Text      string `json:"text"`
	Parse     string `json:"parse"`
	LinkNames bool   `json:"link_names"`
}

// slack is the provider. It holds no state: a repeat is answered from the product, never from memory.
type slack struct{}

// client returns the Web API client of a call. A live call asks the host for the credential handle of the manifest's intent
// first; a host that cannot give one ends the call as unavailable and nothing is sent. A replay asks for none.
func (p *slack) client(ctx context.Context, c *ghprovider.Call) (client, error) {
	gc, err := c.Client(ctx)
	if err != nil {
		return client{}, fail(pluginv1.Reason_REASON_UPSTREAM_UNAVAILABLE, msgUnavailable)
	}
	return client{rt: gc.Transport, handle: gc.Handle}, nil
}

// recent reads the latest messages of the conversation with their metadata.
func (cl client) recent(ctx context.Context, conv *messagingv1.Conversation) ([]message, error) {
	q := url.Values{"channel": {conv.GetChannel()}, "include_all_metadata": {"true"}, "limit": {recentChannel}}
	m := "conversations.history"
	if conv.GetThread() != "" {
		q.Set("ts", conv.GetThread())
		q.Set("limit", recentThread)
		m = "conversations.replies"
	}
	var h history
	if err := cl.get(ctx, m, q, &h); err != nil {
		return nil, err
	}
	return h.Messages, nil
}

// exact reads the one message ts of the conversation, if it is there.
func (cl client) exact(ctx context.Context, conv *messagingv1.Conversation, ts string) (message, bool, error) {
	q := url.Values{"channel": {conv.GetChannel()}, "include_all_metadata": {"true"}, "inclusive": {"true"}, "latest": {ts}, "oldest": {ts}, "limit": {"1"}}
	m := "conversations.history"
	if conv.GetThread() != "" {
		q.Set("ts", conv.GetThread())
		q.Set("limit", "10")
		m = "conversations.replies"
	}
	var h history
	if err := cl.get(ctx, m, q, &h); err != nil {
		return message{}, false, err
	}
	for _, msg := range h.Messages {
		if msg.TS == ts && msg.in(conv) {
			return msg, true, nil
		}
	}
	return message{}, false, nil
}

// botUser returns the user id of the bot of the credential in use.
func (cl client) botUser(ctx context.Context) (string, error) {
	var a struct {
		UserID string `json:"user_id"`
	}
	if err := cl.post(ctx, "auth.test", nil, &a); err != nil {
		return "", err
	}
	if a.UserID == "" {
		return "", errBadAnswer
	}
	return a.UserID, nil
}

func opHash(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:16])
}

// receipt submits the compact messaging-action record: the verb, the conversation, the change id, the message id and the result,
// never the text. A submission that fails leaves the call PARTIAL, and the call says why.
func receipt(ctx context.Context, c *ghprovider.Call, verb string, conv *messagingv1.Conversation, changeID, messageID, result string) {
	err := c.Emit(ctx, "action", RecordType, &structpb.Struct{Fields: map[string]*structpb.Value{
		"verb":       structpb.NewStringValue(verb),
		"channel":    structpb.NewStringValue(conv.GetChannel()),
		"thread":     structpb.NewStringValue(conv.GetThread()),
		"change_id":  structpb.NewStringValue(changeID),
		"message_id": structpb.NewStringValue(messageID),
		"result":     structpb.NewStringValue(result),
	}})
	if err != nil {
		c.Warn(pluginv1.Reason_REASON_UPSTREAM_UNAVAILABLE)
	}
}

// post is one new message of a verb. A dry run reads the conversation (which fails for a channel or thread the bot cannot see or
// post in) and posts nothing. Otherwise a message the provider already posted under the host's key is answered; failing that,
// the message is posted.
func (p *slack) post(ctx context.Context, c *ghprovider.Call, verb string, conv *messagingv1.Conversation, meta payload, text, link string) (string, error) {
	if !c.DryRun() && c.IdempotencyKey() == "" {
		return "", invalid(msgKey)
	}
	cl, err := p.client(ctx, c)
	if err != nil {
		return "", err
	}
	msgs, err := cl.recent(ctx, conv)
	if err != nil {
		return "", failure(ctx, err)
	}
	if c.DryRun() {
		return "", nil
	}
	meta.Op = opHash(c.IdempotencyKey())
	var candidates []*message
	for i := range msgs {
		if pl, ok := msgs[i].ours(); ok && pl.Op == meta.Op && pl.ChangeID == meta.ChangeID && pl.Kind == meta.Kind && msgs[i].in(conv) {
			candidates = append(candidates, &msgs[i])
		}
	}
	if len(candidates) > 0 {
		bot, err := cl.botUser(ctx)
		if err != nil {
			return "", failure(ctx, err)
		}
		for _, m := range candidates {
			if m.User == bot && idRe.MatchString(m.TS) {
				receipt(ctx, c, verb, conv, meta.ChangeID, m.TS, "existing")
				return m.TS, nil
			}
		}
	}
	var out struct {
		TS string `json:"ts"`
	}
	body := postBody{
		Channel: conv.GetChannel(), ThreadTS: conv.GetThread(), Text: outgoing(text, link), Parse: "none",
		Metadata: metadata{EventType: eventType, EventPayload: meta},
	}
	if err := cl.post(ctx, "chat.postMessage", body, &out); err != nil {
		return "", failure(ctx, err)
	}
	c.Wrote(pluginv1.SideEffect_SIDE_EFFECT_WRITE, conv.GetChannel())
	if !idRe.MatchString(out.TS) {
		// Posted, but the product named no usable id: the call is not a success, and a repeat under the key finds the message.
		return "", fail(pluginv1.Reason_REASON_UPSTREAM_ERROR, msgUpstream)
	}
	receipt(ctx, c, verb, conv, meta.ChangeID, out.TS, "posted")
	return out.TS, nil
}

func (p *slack) postAcknowledgement(ctx context.Context, c *ghprovider.Call, m *messagingv1.PostAcknowledgementRequest) (*messagingv1.PostAcknowledgementResponse, error) {
	if err := validPost(m.GetConversation(), m.GetChangeId(), m.GetText()); err != nil {
		return nil, err
	}
	if err := validLink(m.GetLink()); err != nil {
		return nil, err
	}
	id, err := p.post(ctx, c, "PostAcknowledgement", m.GetConversation(), payload{ChangeID: m.GetChangeId(), Kind: kindAcknowledgement}, m.GetText(), m.GetLink())
	if err != nil {
		return nil, err
	}
	return &messagingv1.PostAcknowledgementResponse{MessageId: id}, nil
}

func (p *slack) askQuestion(ctx context.Context, c *ghprovider.Call, m *messagingv1.AskQuestionRequest) (*messagingv1.AskQuestionResponse, error) {
	if err := validPost(m.GetConversation(), m.GetChangeId(), m.GetText()); err != nil {
		return nil, err
	}
	if !questionIDRe.MatchString(m.GetQuestionId()) {
		return nil, invalid(msgQuestionID)
	}
	meta := payload{ChangeID: m.GetChangeId(), Kind: kindQuestion, QuestionID: m.GetQuestionId()}
	id, err := p.post(ctx, c, "AskQuestion", m.GetConversation(), meta, m.GetText(), "")
	if err != nil {
		return nil, err
	}
	return &messagingv1.AskQuestionResponse{MessageId: id}, nil
}

func (p *slack) postStatus(ctx context.Context, c *ghprovider.Call, m *messagingv1.PostStatusRequest) (*messagingv1.PostStatusResponse, error) {
	if err := validPost(m.GetConversation(), m.GetChangeId(), m.GetText()); err != nil {
		return nil, err
	}
	if err := validLink(m.GetLink()); err != nil {
		return nil, err
	}
	if m.GetReplaceMessageId() != "" && !idRe.MatchString(m.GetReplaceMessageId()) {
		return nil, invalid(msgReplace)
	}
	if m.GetReplaceMessageId() == "" {
		id, err := p.post(ctx, c, "PostStatus", m.GetConversation(), payload{ChangeID: m.GetChangeId(), Kind: kindStatus}, m.GetText(), m.GetLink())
		if err != nil {
			return nil, err
		}
		return &messagingv1.PostStatusResponse{MessageId: id}, nil
	}
	id, err := p.edit(ctx, c, m)
	if err != nil {
		return nil, err
	}
	return &messagingv1.PostStatusResponse{MessageId: id}, nil
}

// edit replaces the text of an earlier status message. The message must be in the conversation of the request, carry the
// provider's metadata for a status of the same change, and be the bot's own; anything else is NOT_FOUND and nothing is edited.
// An edit is idempotent by itself: a repeat writes the same text again and answers the same id. A dry run checks and edits
// nothing.
func (p *slack) edit(ctx context.Context, c *ghprovider.Call, m *messagingv1.PostStatusRequest) (string, error) {
	conv, ts := m.GetConversation(), m.GetReplaceMessageId()
	cl, err := p.client(ctx, c)
	if err != nil {
		return "", err
	}
	msg, found, err := cl.exact(ctx, conv, ts)
	if err != nil {
		return "", failure(ctx, err)
	}
	if !found {
		return "", notFound()
	}
	if pl, ok := msg.ours(); !ok || pl.Kind != kindStatus || pl.ChangeID != m.GetChangeId() {
		return "", notFound()
	}
	bot, err := cl.botUser(ctx)
	if err != nil {
		return "", failure(ctx, err)
	}
	if msg.User != bot {
		return "", notFound()
	}
	if c.DryRun() {
		return "", nil
	}
	var out struct {
		TS string `json:"ts"`
	}
	body := updateBody{Channel: conv.GetChannel(), TS: ts, Text: outgoing(m.GetText(), m.GetLink()), Parse: "none"}
	if err := cl.post(ctx, "chat.update", body, &out); err != nil {
		return "", failure(ctx, err)
	}
	c.Wrote(pluginv1.SideEffect_SIDE_EFFECT_WRITE, conv.GetChannel())
	if out.TS != ts {
		return "", fail(pluginv1.Reason_REASON_UPSTREAM_ERROR, msgUpstream)
	}
	receipt(ctx, c, "PostStatus", conv, m.GetChangeId(), ts, "edited")
	return ts, nil
}
