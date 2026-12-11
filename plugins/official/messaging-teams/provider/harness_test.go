package provider_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/structpb"

	messagingkit "github.com/numinance/numinance-spec/conformance/messaging/v1"
	pluginv1 "github.com/numinance/numinance-spec/sdk/go/gen/numinance/plugin/v1"
	messagingv1 "github.com/numinance/numinance-spec/sdk/go/gen/numinance/ports/messaging/v1"

	"github.com/numinance/numinance-spec/plugins/official/messaging-teams/provider"
	"github.com/numinance/numinance-spec/plugins/official/messaging-teams/replay"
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

// Writes implements messagingkit.Target. It reads every message post and edit the provider sent with a reader of its own (not the
// provider's builder), the way Teams renders an HTML body: any element other than a line break is markup (an <at> mention, an <a>
// link, formatting), and so is any member of the message besides its body (mentions, attachments, a subject, an importance); the
// text is what a reader sees after HTML's character references are decoded.
func (t *target) Writes() []messagingkit.Outbound {
	var out []messagingkit.Outbound
	for _, r := range t.tap.requests() {
		u, err := url.Parse(r.URL)
		if err != nil {
			continue
		}
		seg := strings.Split(strings.TrimPrefix(u.Path, "/v1.0/"), "/")
		if len(seg) < 5 || seg[0] != "teams" || seg[2] != "channels" || seg[4] != "messages" || (r.Method != http.MethodPost && r.Method != http.MethodPatch) {
			continue
		}
		o := messagingkit.Outbound{Channel: seg[1] + ":" + seg[3]}
		rest := seg[5:]
		if len(rest) >= 2 && rest[1] == "replies" {
			o.Thread, rest = rest[0], rest[2:]
		}
		switch {
		case r.Method == http.MethodPost && len(rest) == 0:
		case r.Method == http.MethodPatch && len(rest) == 1:
			o.Edit = rest[0]
		default:
			continue
		}
		var b map[string]json.RawMessage
		var body struct {
			ContentType string `json:"contentType"`
			Content     string `json:"content"`
		}
		if json.Unmarshal([]byte(r.Body), &b) != nil || json.Unmarshal(b["body"], &body) != nil {
			out = append(out, messagingkit.Outbound{Markup: []string{"unreadable payload"}})
			continue
		}
		for k := range b {
			if k != "body" {
				o.Markup = append(o.Markup, k)
			}
		}
		text := body.Content
		if body.ContentType == "html" {
			text = strings.ReplaceAll(text, "<br>", "\n")
			if strings.ContainsAny(text, "<>") {
				o.Markup = append(o.Markup, "element")
			}
			text = html.UnescapeString(text)
		} else if body.ContentType != "text" {
			o.Markup = append(o.Markup, "content type "+body.ContentType)
		}
		o.Text = text
		out = append(out, o)
	}
	return out
}

// The invented tenant of the cassette (replay/testdata/teams.json).
const (
	team         = "00000000-0000-4000-8000-00000000a001"
	mainChannel  = team + ":19:kitmain@thread.tacv2"
	mainThread   = "1700000000100"
	replyThread  = "1700000200100"
	humanID      = "00000000-0000-4000-8000-0000000c0001"
	ownStatus    = "1700000050100"
	otherStatus  = "1700000051100"
	questionID   = "1700000102100"
	ackTopID     = "1700000100100"
	statusID     = "1700000103100"
	canaryPrefix = "NUMINANCE_CANARY_"
)

func channel(name string) string { return team + ":19:" + name + "@thread.tacv2" }

func subject(tb testing.TB, t messagingkit.Target) messagingkit.Subject {
	tb.Helper()
	canary := canaryPrefix + "4f1c2d9e"
	tb.Setenv("NUMINANCE_KIT_CANARY", canary)
	return messagingkit.Subject{
		Target: t, Channel: mainChannel, Thread: mainThread,
		Hidden: channel("kithidden"), Missing: channel("kitmissing"), RateLimited: channel("kitlimited"), Unavailable: channel("kitdown"),
		OwnStatus: ownStatus, OtherChangeStatus: otherStatus, Human: humanID,
		ReplyThread: &messagingv1.Conversation{Channel: mainChannel, Thread: replyThread}, ReplyAfter: replyThread,
		Bot: "00000000-0000-4000-8000-0000000a0002", App: "00000000-0000-4000-8000-0000000a0003", Renamed: "00000000-0000-4000-8000-0000000c0002",
		ProductTexts: []string{"Please fix the cart total", "planted", "Robin", "Sam Q", "staging", "production", "Use the EUR price list"},
		Canary:       canary,
	}
}
