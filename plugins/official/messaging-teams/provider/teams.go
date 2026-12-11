package provider

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"

	"google.golang.org/protobuf/types/known/structpb"

	pluginv1 "github.com/numinance/numinance-spec/sdk/go/gen/numinance/plugin/v1"
	messagingv1 "github.com/numinance/numinance-spec/sdk/go/gen/numinance/ports/messaging/v1"

	"github.com/numinance/numinance-spec/plugins/official/internal/ghprovider"
)

// The kinds of message the provider posts.
const (
	kindAcknowledgement = "acknowledgement"
	kindQuestion        = "question"
	kindStatus          = "status"
)

// recentQuery is the one page a repeat reads to find the message it posted: the latest 50 top-level messages of the channel, or
// 50 replies of the thread (Graph's largest page for both).
const recentQuery = "$top=50"

// body is the body of a chatMessage.
type body struct {
	ContentType string `json:"contentType"`
	Content     string `json:"content"`
}

// identity is a user or an application of a chatMessage's from.
type identity struct {
	ID                      string `json:"id"`
	DisplayName             string `json:"displayName"`
	ApplicationIdentityType string `json:"applicationIdentityType"`
}

// message is the part of a Graph chatMessage this provider reads. Every field is untrusted.
type message struct {
	ID              string  `json:"id"`
	ReplyToID       string  `json:"replyToId"`
	MessageType     string  `json:"messageType"`
	CreatedDateTime string  `json:"createdDateTime"`
	DeletedDateTime *string `json:"deletedDateTime"`
	From            *struct {
		User        *identity `json:"user"`
		Application *identity `json:"application"`
	} `json:"from"`
	Body body `json:"body"`
}

// in reports whether the message sits in the conversation: at the top level of the channel, or in the thread.
func (m *message) in(c *messagingv1.Conversation) bool { return m.ReplyToID == c.GetThread() }

// user returns the user id of the message's author, or empty when an application wrote it.
func (m *message) user() string {
	if m.From == nil || m.From.User == nil || m.From.Application != nil {
		return ""
	}
	return m.From.User.ID
}

type page struct {
	Value []message `json:"value"`
}

// postBody is a chatMessage a post or an edit sends: an HTML body the provider escaped, no mentions, no attachments, no subject.
type postBody struct {
	Body body `json:"body"`
}

// teams is the provider. It holds no state: a repeat is answered from the product, never from memory.
type teams struct{}

// client returns the Graph client of a call. A live call asks the host for the credential handle of the manifest's intent first;
// a host that cannot give one ends the call as unavailable and nothing is sent. A replay asks for none.
func (p *teams) client(ctx context.Context, c *ghprovider.Call) (client, error) {
	gc, err := c.Client(ctx)
	if err != nil {
		return client{}, fail(pluginv1.Reason_REASON_UPSTREAM_UNAVAILABLE, msgUnavailable)
	}
	return client{rt: gc.Transport, handle: gc.Handle}, nil
}

// messages returns the path segments of the messages of a conversation: the channel's, or the replies of its thread.
func messages(conv *messagingv1.Conversation) []string {
	team, ch, _ := splitChannel(conv.GetChannel()) // validated before any call
	seg := []string{"teams", team, "channels", ch, "messages"}
	if conv.GetThread() != "" {
		seg = append(seg, conv.GetThread(), "replies")
	}
	return seg
}

// recent reads the latest messages of the conversation.
func (cl client) recent(ctx context.Context, conv *messagingv1.Conversation) ([]message, error) {
	var pg page
	if err := cl.do(ctx, http.MethodGet, recentQuery, nil, &pg, messages(conv)...); err != nil {
		return nil, err
	}
	return pg.Value, nil
}

// exact reads the one message id of the conversation. A message of another conversation is not found.
func (cl client) exact(ctx context.Context, conv *messagingv1.Conversation, id string) (message, bool, error) {
	var m message
	if err := cl.do(ctx, http.MethodGet, "", nil, &m, append(messages(conv), id)...); err != nil {
		return message{}, false, err
	}
	if m.ID != id || !m.in(conv) || m.DeletedDateTime != nil {
		return message{}, false, nil
	}
	return m, true, nil
}

// self returns the user id of the account of the credential in use.
func (cl client) self(ctx context.Context) (string, error) {
	var me struct {
		ID string `json:"id"`
	}
	if err := cl.do(ctx, http.MethodGet, "", nil, &me, "me"); err != nil {
		return "", err
	}
	if me.ID == "" {
		return "", errBadAnswer
	}
	return me.ID, nil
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

// post is one new message of a verb. A dry run reads the conversation (which fails for a channel or thread the account cannot
// see) and posts nothing. Otherwise a message the provider already posted under the host's key is answered; failing that, the
// message is posted.
func (p *teams) post(ctx context.Context, c *ghprovider.Call, verb string, conv *messagingv1.Conversation, m marker, text, link string) (string, error) {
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
	m.op = opHash(c.IdempotencyKey())
	var candidates []*message
	for i := range msgs {
		if got, ok := parseMarker(msgs[i].Body); ok && got == m && msgs[i].in(conv) && msgs[i].DeletedDateTime == nil {
			candidates = append(candidates, &msgs[i])
		}
	}
	if len(candidates) > 0 {
		me, err := cl.self(ctx)
		if err != nil {
			return "", failure(ctx, err)
		}
		for _, msg := range candidates {
			if msg.user() == me && messageIDRe.MatchString(msg.ID) {
				receipt(ctx, c, verb, conv, m.changeID, msg.ID, "existing")
				return msg.ID, nil
			}
		}
	}
	var out message
	req := postBody{Body: body{ContentType: "html", Content: outgoing(text, link, m)}}
	if err := cl.do(ctx, http.MethodPost, "", req, &out, messages(conv)...); err != nil {
		return "", failure(ctx, err)
	}
	c.Wrote(pluginv1.SideEffect_SIDE_EFFECT_WRITE, conv.GetChannel())
	if !messageIDRe.MatchString(out.ID) {
		// Posted, but the product named no usable id: the call is not a success, and a repeat under the key finds the message.
		return "", fail(pluginv1.Reason_REASON_UPSTREAM_ERROR, msgUpstream)
	}
	receipt(ctx, c, verb, conv, m.changeID, out.ID, "posted")
	return out.ID, nil
}

func (p *teams) postAcknowledgement(ctx context.Context, c *ghprovider.Call, m *messagingv1.PostAcknowledgementRequest) (*messagingv1.PostAcknowledgementResponse, error) {
	if err := validPost(m.GetConversation(), m.GetChangeId(), m.GetText()); err != nil {
		return nil, err
	}
	if err := validLink(m.GetLink()); err != nil {
		return nil, err
	}
	id, err := p.post(ctx, c, "PostAcknowledgement", m.GetConversation(), marker{kind: kindAcknowledgement, changeID: m.GetChangeId()}, m.GetText(), m.GetLink())
	if err != nil {
		return nil, err
	}
	return &messagingv1.PostAcknowledgementResponse{MessageId: id}, nil
}

func (p *teams) askQuestion(ctx context.Context, c *ghprovider.Call, m *messagingv1.AskQuestionRequest) (*messagingv1.AskQuestionResponse, error) {
	if err := validPost(m.GetConversation(), m.GetChangeId(), m.GetText()); err != nil {
		return nil, err
	}
	if !questionIDRe.MatchString(m.GetQuestionId()) {
		return nil, invalid(msgQuestionID)
	}
	// The question id is not in the reference line: the key's hash already tells two questions apart, and the Engine matches the
	// answer by in_reply_to, the message id this call returns.
	id, err := p.post(ctx, c, "AskQuestion", m.GetConversation(), marker{kind: kindQuestion, changeID: m.GetChangeId()}, m.GetText(), "")
	if err != nil {
		return nil, err
	}
	return &messagingv1.AskQuestionResponse{MessageId: id}, nil
}

func (p *teams) postStatus(ctx context.Context, c *ghprovider.Call, m *messagingv1.PostStatusRequest) (*messagingv1.PostStatusResponse, error) {
	if err := validPost(m.GetConversation(), m.GetChangeId(), m.GetText()); err != nil {
		return nil, err
	}
	if err := validLink(m.GetLink()); err != nil {
		return nil, err
	}
	if r := m.GetReplaceMessageId(); r != "" && (!idRe.MatchString(r) || !messageIDRe.MatchString(r)) {
		return nil, invalid(msgReplace)
	}
	if m.GetReplaceMessageId() == "" {
		id, err := p.post(ctx, c, "PostStatus", m.GetConversation(), marker{kind: kindStatus, changeID: m.GetChangeId()}, m.GetText(), m.GetLink())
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

// edit replaces the text of an earlier status message. The message must be in the conversation of the request, end with the
// provider's reference line for a status of the same change, and be the account's own; anything else is NOT_FOUND and nothing is
// edited. The edited text keeps the reference line of the message, so a repeat of the call that posted it still finds it. An edit
// is idempotent by itself: a repeat writes the same text again and answers the same id. A dry run checks and edits nothing.
func (p *teams) edit(ctx context.Context, c *ghprovider.Call, m *messagingv1.PostStatusRequest) (string, error) {
	conv, id := m.GetConversation(), m.GetReplaceMessageId()
	cl, err := p.client(ctx, c)
	if err != nil {
		return "", err
	}
	msg, found, err := cl.exact(ctx, conv, id)
	if err != nil {
		return "", failure(ctx, err)
	}
	if !found {
		return "", notFound()
	}
	ref, ok := parseMarker(msg.Body)
	if !ok || ref.kind != kindStatus || ref.changeID != m.GetChangeId() {
		return "", notFound()
	}
	me, err := cl.self(ctx)
	if err != nil {
		return "", failure(ctx, err)
	}
	if msg.user() != me {
		return "", notFound()
	}
	if c.DryRun() {
		return "", nil
	}
	req := postBody{Body: body{ContentType: "html", Content: outgoing(m.GetText(), m.GetLink(), ref)}}
	if err := cl.do(ctx, http.MethodPatch, "", req, nil, append(messages(conv), id)...); err != nil {
		return "", failure(ctx, err)
	}
	c.Wrote(pluginv1.SideEffect_SIDE_EFFECT_WRITE, conv.GetChannel())
	receipt(ctx, c, "PostStatus", conv, m.GetChangeId(), id, "edited")
	return id, nil
}
