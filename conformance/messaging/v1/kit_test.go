package messagingkit_test

import (
	"context"
	"testing"

	messagingkit "github.com/numinance/numinance-spec/conformance/messaging/v1"
	messagingv1 "github.com/numinance/numinance-spec/sdk/go/gen/numinance/ports/messaging/v1"
)

// careless answers every call with success and a fixed id, writes nothing, emits nothing and reads no reply: a provider that
// invents results. The kit must fail it on every case.
type careless struct{}

func (careless) PostAcknowledgement(context.Context, messagingkit.Options, *messagingv1.PostAcknowledgementRequest) (*messagingv1.PostAcknowledgementResponse, []messagingkit.Evidence, error) {
	return &messagingv1.PostAcknowledgementResponse{MessageId: "1.000001"}, nil, nil
}

func (careless) AskQuestion(context.Context, messagingkit.Options, *messagingv1.AskQuestionRequest) (*messagingv1.AskQuestionResponse, []messagingkit.Evidence, error) {
	return &messagingv1.AskQuestionResponse{MessageId: "1.000001"}, nil, nil
}

func (careless) PostStatus(context.Context, messagingkit.Options, *messagingv1.PostStatusRequest) (*messagingv1.PostStatusResponse, []messagingkit.Evidence, error) {
	return &messagingv1.PostStatusResponse{MessageId: "1.000001"}, nil, nil
}

func (careless) Replies(context.Context, *messagingv1.Conversation, string) ([]*messagingv1.ReplyReceived, int, error) {
	return nil, 0, nil
}

func (careless) Writes() []messagingkit.Outbound { return nil }

func TestCases_FailAProviderThatInventsResults(t *testing.T) {
	s := messagingkit.Subject{
		Target: careless{}, Channel: "C0KITMAIN", Thread: "1700000000.000100", Hidden: "C0KITHIDDEN", Missing: "C0KITMISSING",
		RateLimited: "C0KITLIMITED", Unavailable: "C0KITDOWN", OwnStatus: "1.000002", OtherChangeStatus: "1.000003", Human: "U0KITHUMAN",
		ReplyThread: &messagingv1.Conversation{Channel: "C0KITMAIN", Thread: "1.000004"}, ReplyAfter: "1.000004",
		Bot: "B0KIT", App: "U0KITAPP", Renamed: "U0KITRENAMED",
	}
	for _, c := range messagingkit.Cases() {
		if err := c.Check(t.Context(), s); err == nil {
			t.Errorf("%s (%s) passed a provider that invents results", c.ID, c.Name)
		}
	}
}

func TestValidateReply_EnforcesThePortsBounds(t *testing.T) {
	ok := func() *messagingv1.ReplyReceived {
		return &messagingv1.ReplyReceived{Conversation: &messagingv1.Conversation{Channel: "C1"}, MessageId: "1.000001", AuthorId: "U1", Text: "yes\tplease\n"}
	}
	if err := messagingkit.ValidateReply(ok()); err != nil {
		t.Fatalf("ValidateReply(valid) = %v, want nil", err)
	}
	bad := map[string]func(*messagingv1.ReplyReceived){
		"no conversation":      func(r *messagingv1.ReplyReceived) { r.Conversation = nil },
		"no author":            func(r *messagingv1.ReplyReceived) { r.AuthorId = "" },
		"text over 16384":      func(r *messagingv1.ReplyReceived) { r.Text = string(make([]byte, 16385)) },
		"text with a control":  func(r *messagingv1.ReplyReceived) { r.Text = "a\rb" },
		"display name newline": func(r *messagingv1.ReplyReceived) { r.AuthorDisplayName = "a\nb" },
		"message id grammar":   func(r *messagingv1.ReplyReceived) { r.MessageId = "-1" },
	}
	for name, edit := range bad {
		r := ok()
		edit(r)
		if err := messagingkit.ValidateReply(r); err == nil {
			t.Errorf("ValidateReply(%s) = nil, want an error", name)
		}
	}
}
