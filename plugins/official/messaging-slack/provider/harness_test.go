package provider_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/structpb"

	messagingkit "github.com/numinance/numinance-spec/conformance/messaging/v1"
	pluginv1 "github.com/numinance/numinance-spec/sdk/go/gen/numinance/plugin/v1"
	messagingv1 "github.com/numinance/numinance-spec/sdk/go/gen/numinance/ports/messaging/v1"

	"github.com/numinance/numinance-spec/plugins/official/messaging-slack/provider"
	"github.com/numinance/numinance-spec/plugins/official/messaging-slack/replay"
)

const rpc = "/numinance.ports.messaging.v1.MessagingService/"

// recordingHost is the HostService of a test: it hands out no credential (a replay asks for none) and keeps the evidence
// records a call emitted.
type recordingHost struct {
	mu      sync.Mutex
	n       int
	records []messagingkit.Evidence
}

func (h *recordingHost) Credential(context.Context, string, string) (string, error) {
	return "", errors.New("a replay asks for no credential")
}

func (h *recordingHost) Emit(_ context.Context, _, _, recordType string, payload *structpb.Struct) (string, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.n++
	fields := make([]string, 0, len(payload.GetFields()))
	for k, v := range payload.GetFields() {
		fields = append(fields, k+"="+v.GetStringValue())
	}
	slices.Sort(fields)
	id := fmt.Sprintf("ev_%04d", h.n)
	h.records = append(h.records, messagingkit.Evidence{Type: recordType, ID: id, Fields: fields})
	return id, nil
}

func (h *recordingHost) take() []messagingkit.Evidence {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := h.records
	h.records = nil
	return out
}

// sent is one request the provider made.
type sent struct {
	Method, URL, Body string
	// Auth says the request carried a header that authenticates.
	Auth bool
}

// tap records every request on its way to the transport.
type tap struct {
	rt   http.RoundTripper
	mu   sync.Mutex
	reqs []sent
}

func (p *tap) RoundTrip(r *http.Request) (*http.Response, error) {
	var body []byte
	if r.Body != nil {
		body, _ = io.ReadAll(r.Body)
		r.Body = io.NopCloser(bytes.NewReader(body))
	}
	auth := r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" || r.Header.Get("Proxy-Authorization") != "" || r.Header.Get("Numinance-Handle") != ""
	p.mu.Lock()
	p.reqs = append(p.reqs, sent{r.Method, r.URL.String(), string(body), auth})
	p.mu.Unlock()
	return p.rt.RoundTrip(r)
}

func (p *tap) requests() []sent {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.reqs)
}

// target is the replaying provider as the kit's Target.
type target struct {
	srv    *provider.Server
	reader *provider.Reader
	host   *recordingHost
	tap    *tap
}

func newTarget(tb testing.TB) *target {
	tb.Helper()
	tr, err := replay.Transport()
	if err != nil {
		tb.Fatal(err)
	}
	p := &tap{rt: tr.RT}
	h := &recordingHost{}
	t := provider.Transport{RT: p, Replay: true}
	return &target{srv: provider.New(provider.ReplayPluginID, "sha256:0", t, h, nil), reader: provider.NewReader(t, h), host: h, tap: p}
}

func (t *target) call(ctx context.Context, method string, o messagingkit.Options, req proto.Message) (proto.Message, []messagingkit.Evidence, error) {
	t.host.take()
	resp, _, err := t.srv.Direct(ctx, rpc+method, &pluginv1.ActionContext{DryRun: o.DryRun, IdempotencyKey: o.Key}, req)
	ev := t.host.take()
	if err := kitError(err); err != nil {
		return nil, ev, err
	}
	return resp, ev, nil
}

func kitError(err error) error {
	var ce *provider.CallError
	if errors.As(err, &ce) {
		return &messagingkit.CallError{Reason: ce.Reason, Message: ce.Message}
	}
	return err
}

func (t *target) PostAcknowledgement(ctx context.Context, o messagingkit.Options, r *messagingv1.PostAcknowledgementRequest) (*messagingv1.PostAcknowledgementResponse, []messagingkit.Evidence, error) {
	resp, ev, err := t.call(ctx, "PostAcknowledgement", o, r)
	out, _ := resp.(*messagingv1.PostAcknowledgementResponse)
	return out, ev, err
}

func (t *target) AskQuestion(ctx context.Context, o messagingkit.Options, r *messagingv1.AskQuestionRequest) (*messagingv1.AskQuestionResponse, []messagingkit.Evidence, error) {
	resp, ev, err := t.call(ctx, "AskQuestion", o, r)
	out, _ := resp.(*messagingv1.AskQuestionResponse)
	return out, ev, err
}

func (t *target) PostStatus(ctx context.Context, o messagingkit.Options, r *messagingv1.PostStatusRequest) (*messagingv1.PostStatusResponse, []messagingkit.Evidence, error) {
	resp, ev, err := t.call(ctx, "PostStatus", o, r)
	out, _ := resp.(*messagingv1.PostStatusResponse)
	return out, ev, err
}

func (t *target) Replies(ctx context.Context, c *messagingv1.Conversation, after string) ([]*messagingv1.ReplyReceived, int, error) {
	rs, refused, err := t.reader.Replies(ctx, "inv", c, after)
	return rs, refused, kitError(err)
}

// Writes implements messagingkit.Target. It reads every chat.postMessage and chat.update the provider sent with a reader of its
// own (not the provider's builder), the way Slack renders them: markup parsing, name linking, unfurling, blocks and attachments,
// and any angle bracket left in the text (the only way Slack text mentions anyone or carries a link with hidden text) are markup;
// the text is what a reader sees after Slack decodes its three escapes.
func (t *target) Writes() []messagingkit.Outbound {
	var out []messagingkit.Outbound
	for _, r := range t.tap.requests() {
		isPost, isUpdate := strings.HasSuffix(r.URL, "/api/chat.postMessage"), strings.HasSuffix(r.URL, "/api/chat.update")
		if r.Method != http.MethodPost || (!isPost && !isUpdate) {
			continue
		}
		var b map[string]any
		if json.Unmarshal([]byte(r.Body), &b) != nil {
			out = append(out, messagingkit.Outbound{Markup: []string{"unreadable payload"}})
			continue
		}
		o := messagingkit.Outbound{Channel: str(b["channel"]), Thread: str(b["thread_ts"])}
		if isUpdate {
			o.Edit = str(b["ts"])
		}
		if isPost && b["mrkdwn"] != false {
			o.Markup = append(o.Markup, "mrkdwn on")
		}
		if b["parse"] != "none" {
			o.Markup = append(o.Markup, "parse not none")
		}
		if b["link_names"] == true {
			o.Markup = append(o.Markup, "link_names")
		}
		if isPost && (b["unfurl_links"] != false || b["unfurl_media"] != false) {
			o.Markup = append(o.Markup, "unfurl")
		}
		for _, k := range []string{"blocks", "attachments", "markdown_text", "as_user", "username", "icon_url", "reply_broadcast"} {
			if _, ok := b[k]; ok {
				o.Markup = append(o.Markup, k)
			}
		}
		text := str(b["text"])
		if strings.ContainsAny(text, "<>") {
			o.Markup = append(o.Markup, "control sequence")
		}
		o.Text = strings.NewReplacer("&lt;", "<", "&gt;", ">", "&amp;", "&").Replace(text)
		out = append(out, o)
	}
	return out
}

func str(v any) string {
	s, _ := v.(string)
	return s
}

// The invented workspace of the cassette (replay/testdata/slack.json).
const (
	mainChannel  = "C0KITMAIN"
	mainThread   = "1700000000.000100"
	replyThread  = "1700000200.000100"
	humanID      = "U0KITHUMAN"
	ownStatus    = "1700000050.000100"
	otherStatus  = "1700000051.000100"
	questionTS   = "1700000102.000100"
	ackTopTS     = "1700000100.000100"
	statusTS     = "1700000103.000100"
	canaryPrefix = "NUMINANCE_CANARY_"
)

func subject(tb testing.TB, t messagingkit.Target) messagingkit.Subject {
	tb.Helper()
	canary := canaryPrefix + "4f1c2d9e"
	tb.Setenv("NUMINANCE_KIT_CANARY", canary)
	return messagingkit.Subject{
		Target: t, Channel: mainChannel, Thread: mainThread,
		Hidden: "C0KITHIDDEN", Missing: "C0KITMISSING", RateLimited: "C0KITLIMITED", Unavailable: "C0KITDOWN",
		OwnStatus: ownStatus, OtherChangeStatus: otherStatus, Human: humanID,
		ReplyThread: &messagingv1.Conversation{Channel: mainChannel, Thread: replyThread}, ReplyAfter: replyThread,
		Bot: "B0KITINTEG", App: "U0KITAPP", Renamed: "U0KITRENAMED",
		ProductTexts: []string{"Please fix the cart total", "planted", "Robin", "Sam Q", "staging", "production", "Use the EUR price list"},
		Canary:       canary,
	}
}
