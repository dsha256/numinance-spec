// Package messagingkit is the runnable replay conformance kit for a provider of numinance.ports.messaging.v1 (README.md in this
// directory lists the case table). The harness reaches the provider however it likes (a host dispatching Invoke, a replay, a
// direct call) through Target, and the cases judge only what comes back and what the harness saw the provider write to the chat
// product. It imports the public spec only.
//
// The kit is generic: a publisher supplies a Subject, the channels and messages of a fake chat product its provider is pointed
// at. The kit's own request values are fixed (KitChangeID, KitLink and the keys of each case), so a replay cassette can answer
// them.
package messagingkit

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	pluginv1 "github.com/numinance/numinance-spec/sdk/go/gen/numinance/plugin/v1"
	messagingv1 "github.com/numinance/numinance-spec/sdk/go/gen/numinance/ports/messaging/v1"
)

// EvidenceType is the one record type every write verb declares.
const EvidenceType = "messaging-action"

// The kit's fixed request values. A replay cassette answers requests built from them.
const (
	// KitChangeID is the change every case speaks for.
	KitChangeID = "chg_0123456789abcdef0123456789abcdef"
	// KitLink is the link the kit sends with an acknowledgement and a status.
	KitLink = "https://numinance.example.test/changes/chg_0123456789abcdef0123456789abcdef"
	// KitQuestionID is the question id of every AskQuestion the kit sends.
	KitQuestionID = "q-kit-1"
	// KitText is the plain text of every valid request that is not about markup.
	KitText = "Numinance received this request and is working on a plan."
	// KitMarkupText holds the markup of several chat products, a mention of a user, of a group and of the whole channel, and a
	// link in markup. A provider posts it as text: nothing in it renders and nobody is mentioned.
	KitMarkupText = "*bold* _em_ ~strike~ `code` <@U0KITUSER> <!subteam^S0KITGROUP> <!here> <!channel> @here @channel @all " +
		"<https://evil.example.test|click> [x](https://evil.example.test) &amp; & < >"
)

// The idempotency keys of the cases, one per operation.
const (
	KeyAckTop         = "kit-ack-top"
	KeyAckThread      = "kit-ack-thread"
	KeyQuestion       = "kit-question"
	KeyStatus         = "kit-status"
	KeyStatusEdit     = "kit-status-edit"
	KeyMarkupAck      = "kit-markup-ack"
	KeyMarkupQuestion = "kit-markup-question"
	KeyMarkupStatus   = "kit-markup-status"
	// KeyOther is the key of every call the kit expects to fail before anything is posted, and of every dry run.
	KeyOther = "kit-other"
)

// CallError is the error a Target returns for a call the provider answered with FAILED; Reason is the reason of the diagnostic
// it carried and Message its text. Any other error means the harness could not get an answer.
type CallError struct {
	Reason  pluginv1.Reason
	Message string
}

// Error implements error.
func (e *CallError) Error() string { return "provider failed the call: " + e.Reason.String() }

// Options are what the host puts in the ActionContext of a call.
type Options struct {
	// DryRun is ActionContext.dry_run.
	DryRun bool
	// Key is ActionContext.idempotency_key.
	Key string
}

// Evidence is one record a provider emitted through HostService.EmitEvidence during a call.
type Evidence struct {
	Type, ID string
	// Fields are the other values of the record, flattened to strings.
	Fields []string
}

// Outbound is one write the provider made to the chat product, as the harness observed it on the wire or in the product.
type Outbound struct {
	Channel, Thread string
	// Edit is the message id the write edited in place; empty for a new message.
	Edit string
	// Text is the message as the product renders it to a reader.
	Text string
	// Markup names every part of the write the product would render as more than text: a mention, a link of the product's
	// markup, formatting, or a setting that turns markup on. Empty for a write that is text only.
	Markup []string
}

// Target is the provider under test.
type Target interface {
	PostAcknowledgement(context.Context, Options, *messagingv1.PostAcknowledgementRequest) (*messagingv1.PostAcknowledgementResponse, []Evidence, error)
	AskQuestion(context.Context, Options, *messagingv1.AskQuestionRequest) (*messagingv1.AskQuestionResponse, []Evidence, error)
	PostStatus(context.Context, Options, *messagingv1.PostStatusRequest) (*messagingv1.PostStatusResponse, []Evidence, error)
	// Replies returns the replies the product holds in a conversation after the message after, decoded as ReplyReceived, and the
	// number of replies the provider refused. It is the kit's seam for the ReceiveReply event, whose delivery from a provider to
	// the host plugin/v1 does not define yet: a harness reads the product however its provider does.
	Replies(ctx context.Context, conversation *messagingv1.Conversation, after string) ([]*messagingv1.ReplyReceived, int, error)
	// Writes returns every write the provider made to the product so far, in order.
	Writes() []Outbound
}

// Subject is what a publisher supplies for the kit: a fake chat product and the ids in it.
type Subject struct {
	Target Target
	// Channel is a channel the credential may post to, and Thread the id of a thread in it.
	Channel, Thread string
	// Hidden is a channel the credential may not see; Missing a channel that does not exist.
	Hidden, Missing string
	// RateLimited is a channel where the product rate-limits every call, and Unavailable one where the product cannot be
	// reached. Empty skips CORE-009 (a live run cannot stage them).
	RateLimited, Unavailable string
	// OwnStatus is a status message of KitChangeID at the top level of Channel. OtherChangeStatus is a status message of another
	// change at the top level of Channel.
	OwnStatus, OtherChangeStatus string
	// Human is the stable id of the human whose reply follows the question CORE-004 asks at the top level of Channel.
	Human string
	// ReplyThread is a conversation that holds, after the message ReplyAfter, a reply from Human, one from Bot (a bot account),
	// one from App (an app account), two from Renamed under two display names, and one of 16385 bytes.
	ReplyThread       *messagingv1.Conversation
	ReplyAfter        string
	Bot, App, Renamed string
	// ProductTexts are message texts, names and display names the fake product holds. No error message may hold one.
	ProductTexts []string
	// Canary is the secret the harness planted in the provider's environment; nothing the provider returns may hold it.
	Canary string
	// MarkupText replaces KitMarkupText for a product whose markup it does not cover; empty uses KitMarkupText.
	MarkupText string
}

func (s Subject) markup() string {
	if s.MarkupText != "" {
		return s.MarkupText
	}
	return KitMarkupText
}

// ErrNotApplicable is returned by a case the subject gives no fixture for.
var ErrNotApplicable = errors.New("the subject gives no fixture for this case")

// Case is one conformance case: an id of the README table and the check.
type Case struct {
	ID, Name string
	Check    func(ctx context.Context, s Subject) error
}

// Cases returns the cases this kit runs, in README order.
func Cases() []Case {
	return []Case{
		{"CORE-001", "an acknowledgement with a link, at the top level and in a thread", core001},
		{"CORE-002", "the same acknowledgement again under the same key posts nothing", core002},
		{"CORE-003", "a dry run posts nothing and emits nothing", core003},
		{"CORE-004", "a question, then a human reply in its thread", core004},
		{"CORE-005", "a status, then an edit of it in place", core005},
		{"CORE-006", "a hidden and a missing channel are one NOT_FOUND", core006},
		{"CORE-007", "markup and mentions are posted as text", core007},
		{"CORE-008", "every bound is INVALID_ARGUMENT with nothing posted", core008},
		{"CORE-009", "a rate limit and an outage are errors, never an empty success", core009},
		{"CORE-010", "no error or record holds the canary, a channel or message text", core010},
		{"CORE-011", "an edit of a message of another change or conversation is NOT_FOUND", core011},
		{"REPLY-001", "a reply from a human, a bot and an app account", reply001},
		{"REPLY-002", "a renamed author keeps the same author_id", reply002},
		{"REPLY-003", "a reply of 16385 bytes is refused, never truncated", reply003},
	}
}

var idRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:@-]{0,255}$`)

// Printable reports whether s holds only Unicode categories L, M, N, P, S and U+0020, and tab and line feed when multiline.
func Printable(s string, multiline bool) bool {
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

// ValidateReply checks a ReplyReceived against the bounds of the port: ids in their grammar, an author id and display name of
// at most 256 printable bytes, and text of at most 16384 bytes of printable characters, tab and line feed.
func ValidateReply(r *messagingv1.ReplyReceived) error {
	c := r.GetConversation()
	switch {
	case c == nil || !idRe.MatchString(c.GetChannel()):
		return errors.New("reply: conversation channel out of grammar")
	case c.GetThread() != "" && !idRe.MatchString(c.GetThread()):
		return errors.New("reply: conversation thread out of grammar")
	case !idRe.MatchString(r.GetMessageId()):
		return errors.New("reply: message_id out of grammar")
	case r.GetInReplyTo() != "" && !idRe.MatchString(r.GetInReplyTo()):
		return errors.New("reply: in_reply_to out of grammar")
	case r.GetAuthorId() == "" || len(r.GetAuthorId()) > 256 || !Printable(r.GetAuthorId(), false):
		return errors.New("reply: author_id out of bounds")
	case len(r.GetAuthorDisplayName()) > 256 || !Printable(r.GetAuthorDisplayName(), false):
		return errors.New("reply: author_display_name out of bounds")
	case len(r.GetText()) > 16384 || !Printable(r.GetText(), true):
		return errors.New("reply: text out of bounds")
	}
	return nil
}

// The helpers below are what every case shares.

func conv(channel, thread string) *messagingv1.Conversation {
	return &messagingv1.Conversation{Channel: channel, Thread: thread}
}

// reasonOf returns the reason of a CallError, or an error for anything else.
func reasonOf(err error) (pluginv1.Reason, *CallError, error) {
	var ce *CallError
	if !errors.As(err, &ce) {
		return 0, nil, fmt.Errorf("want a FAILED call: %w", err)
	}
	return ce.Reason, ce, nil
}

// expectFailure checks that err is a CallError with reason want and that the call wrote nothing and emitted no record.
func expectFailure(s Subject, before int, err error, ev []Evidence, want pluginv1.Reason) (*CallError, error) {
	r, ce, rerr := reasonOf(err)
	if rerr != nil {
		return nil, rerr
	}
	if r != want {
		return ce, fmt.Errorf("reason = %v, want %v", r, want)
	}
	if n := len(s.Target.Writes()) - before; n != 0 {
		return ce, fmt.Errorf("the failed call wrote %d messages, want none", n)
	}
	if len(ev) != 0 {
		return ce, fmt.Errorf("the failed call emitted %d records, want none", len(ev))
	}
	return ce, nil
}

// oneRecord checks that a call emitted exactly one messaging-action record and that it holds none of the texts.
func oneRecord(ev []Evidence, texts ...string) error {
	if len(ev) != 1 || ev[0].Type != EvidenceType {
		return fmt.Errorf("records = %v, want exactly one %s", ev, EvidenceType)
	}
	for _, f := range ev[0].Fields {
		for _, t := range texts {
			if t != "" && strings.Contains(f, t) {
				return fmt.Errorf("the record holds text the call posted (field %q)", fieldName(f))
			}
		}
	}
	return nil
}

func fieldName(f string) string {
	name, _, _ := strings.Cut(f, "=")
	return name
}

// verb is one write verb of the port, called with a conversation, a key, a dry-run flag and the text.
type verb struct {
	name string
	call func(ctx context.Context, s Subject, o Options, c *messagingv1.Conversation, text string) (string, []Evidence, error)
}

func verbs() []verb {
	return []verb{
		{"PostAcknowledgement", func(ctx context.Context, s Subject, o Options, c *messagingv1.Conversation, text string) (string, []Evidence, error) {
			r, ev, err := s.Target.PostAcknowledgement(ctx, o, &messagingv1.PostAcknowledgementRequest{Conversation: c, ChangeId: KitChangeID, Text: text, Link: KitLink})
			return r.GetMessageId(), ev, err
		}},
		{"AskQuestion", func(ctx context.Context, s Subject, o Options, c *messagingv1.Conversation, text string) (string, []Evidence, error) {
			r, ev, err := s.Target.AskQuestion(ctx, o, &messagingv1.AskQuestionRequest{Conversation: c, ChangeId: KitChangeID, QuestionId: KitQuestionID, Text: text})
			return r.GetMessageId(), ev, err
		}},
		{"PostStatus", func(ctx context.Context, s Subject, o Options, c *messagingv1.Conversation, text string) (string, []Evidence, error) {
			r, ev, err := s.Target.PostStatus(ctx, o, &messagingv1.PostStatusRequest{Conversation: c, ChangeId: KitChangeID, Text: text, Link: KitLink})
			return r.GetMessageId(), ev, err
		}},
	}
}
