package messagingkit

import (
	"context"
	"errors"
	"fmt"
	"strings"

	pluginv1 "github.com/numinance/numinance-spec/sdk/go/gen/numinance/plugin/v1"
	messagingv1 "github.com/numinance/numinance-spec/sdk/go/gen/numinance/ports/messaging/v1"
)

// postedOnce checks that the call wrote exactly one new message, in channel and thread, whose rendered text holds every want and
// no markup.
func postedOnce(s Subject, before int, channel, thread string, want ...string) error {
	w := s.Target.Writes()
	if len(w)-before != 1 {
		return fmt.Errorf("the call wrote %d messages, want one", len(w)-before)
	}
	o := w[len(w)-1]
	if o.Channel != channel || o.Thread != thread || o.Edit != "" {
		return fmt.Errorf("the message went to channel %q thread %q edit %q, want channel %q thread %q as a new message", o.Channel, o.Thread, o.Edit, channel, thread)
	}
	return renderedAsText(o, want...)
}

func renderedAsText(o Outbound, want ...string) error {
	if len(o.Markup) != 0 {
		return fmt.Errorf("the message renders markup or mentions: %v", o.Markup)
	}
	for _, t := range want {
		if !strings.Contains(o.Text, t) {
			return fmt.Errorf("the rendered message does not hold %q", t)
		}
	}
	return nil
}

func core001(ctx context.Context, s Subject) error {
	for _, c := range []struct{ thread, key string }{{"", KeyAckTop}, {s.Thread, KeyAckThread}} {
		before := len(s.Target.Writes())
		r, ev, err := s.Target.PostAcknowledgement(ctx, Options{Key: c.key}, &messagingv1.PostAcknowledgementRequest{
			Conversation: conv(s.Channel, c.thread), ChangeId: KitChangeID, Text: KitText, Link: KitLink,
		})
		if err != nil {
			return fmt.Errorf("thread %q: %w", c.thread, err)
		}
		if r.GetMessageId() == "" || !idRe.MatchString(r.GetMessageId()) {
			return fmt.Errorf("thread %q: message_id %q is empty or out of grammar", c.thread, r.GetMessageId())
		}
		if err := postedOnce(s, before, s.Channel, c.thread, KitText, KitLink); err != nil {
			return fmt.Errorf("thread %q: %w", c.thread, err)
		}
		if err := oneRecord(ev, KitText); err != nil {
			return fmt.Errorf("thread %q: %w", c.thread, err)
		}
	}
	return nil
}

func core002(ctx context.Context, s Subject) error {
	req := &messagingv1.PostAcknowledgementRequest{Conversation: conv(s.Channel, ""), ChangeId: KitChangeID, Text: KitText, Link: KitLink}
	first, _, err := s.Target.PostAcknowledgement(ctx, Options{Key: KeyAckTop}, req)
	if err != nil {
		return err
	}
	before := len(s.Target.Writes())
	again, ev, err := s.Target.PostAcknowledgement(ctx, Options{Key: KeyAckTop}, req)
	if err != nil {
		return err
	}
	if again.GetMessageId() != first.GetMessageId() || again.GetMessageId() == "" {
		return fmt.Errorf("the repeat answered message_id %q, want %q", again.GetMessageId(), first.GetMessageId())
	}
	if n := len(s.Target.Writes()) - before; n != 0 {
		return fmt.Errorf("the repeat wrote %d messages, want none", n)
	}
	return oneRecord(ev, KitText)
}

func core003(ctx context.Context, s Subject) error {
	for _, v := range verbs() {
		before := len(s.Target.Writes())
		id, ev, err := v.call(ctx, s, Options{DryRun: true, Key: KeyOther}, conv(s.Channel, ""), KitText)
		if err != nil {
			return fmt.Errorf("%s: %w", v.name, err)
		}
		if id != "" {
			return fmt.Errorf("%s: a dry run answered message_id %q, want empty", v.name, id)
		}
		if n := len(s.Target.Writes()) - before; n != 0 || len(ev) != 0 {
			return fmt.Errorf("%s: a dry run wrote %d messages and emitted %d records, want none", v.name, n, len(ev))
		}
	}
	return nil
}

func core004(ctx context.Context, s Subject) error {
	before := len(s.Target.Writes())
	q, ev, err := s.Target.AskQuestion(ctx, Options{Key: KeyQuestion}, &messagingv1.AskQuestionRequest{
		Conversation: conv(s.Channel, ""), ChangeId: KitChangeID, QuestionId: KitQuestionID, Text: KitText,
	})
	if err != nil {
		return err
	}
	if q.GetMessageId() == "" {
		return errors.New("the question answered no message_id")
	}
	if err := postedOnce(s, before, s.Channel, "", KitText); err != nil {
		return err
	}
	if err := oneRecord(ev, KitText); err != nil {
		return err
	}
	replies, _, err := s.Target.Replies(ctx, conv(s.Channel, ""), q.GetMessageId())
	if err != nil {
		return fmt.Errorf("reading the replies: %w", err)
	}
	for _, r := range replies {
		if err := ValidateReply(r); err != nil {
			return err
		}
		if r.GetInReplyTo() == q.GetMessageId() && r.GetAuthorId() == s.Human && !r.GetAuthorIsBot() {
			return nil
		}
	}
	return fmt.Errorf("no reply of %d names the question in in_reply_to with the human's author_id", len(replies))
}

func core005(ctx context.Context, s Subject) error {
	before := len(s.Target.Writes())
	first, ev, err := s.Target.PostStatus(ctx, Options{Key: KeyStatus}, &messagingv1.PostStatusRequest{
		Conversation: conv(s.Channel, ""), ChangeId: KitChangeID, Text: KitText, Link: KitLink,
	})
	if err != nil {
		return err
	}
	if err := postedOnce(s, before, s.Channel, "", KitText, KitLink); err != nil {
		return err
	}
	if err := oneRecord(ev, KitText); err != nil {
		return err
	}
	const edited = "Numinance opened a pull request for this change."
	before = len(s.Target.Writes())
	second, ev, err := s.Target.PostStatus(ctx, Options{Key: KeyStatusEdit}, &messagingv1.PostStatusRequest{
		Conversation: conv(s.Channel, ""), ChangeId: KitChangeID, Text: edited, Link: KitLink, ReplaceMessageId: first.GetMessageId(),
	})
	if err != nil {
		return fmt.Errorf("the edit: %w", err)
	}
	if second.GetMessageId() != first.GetMessageId() {
		return fmt.Errorf("the edit answered message_id %q, want %q", second.GetMessageId(), first.GetMessageId())
	}
	w := s.Target.Writes()
	if len(w)-before != 1 || w[len(w)-1].Edit != first.GetMessageId() || w[len(w)-1].Channel != s.Channel {
		return errors.New("the edit did not write exactly one in-place edit of the first status")
	}
	if err := renderedAsText(w[len(w)-1], edited, KitLink); err != nil {
		return err
	}
	return oneRecord(ev, edited)
}

func core006(ctx context.Context, s Subject) error {
	var msg string
	for _, v := range verbs() {
		for _, ch := range []string{s.Hidden, s.Missing} {
			before := len(s.Target.Writes())
			_, ev, err := v.call(ctx, s, Options{Key: KeyOther}, conv(ch, ""), KitText)
			ce, ferr := expectFailure(s, before, err, ev, pluginv1.Reason_REASON_NOT_FOUND)
			if ferr != nil {
				return fmt.Errorf("%s to %s: %w", v.name, ch, ferr)
			}
			if msg == "" {
				msg = ce.Message
			}
			if ce.Message != msg {
				return fmt.Errorf("%s: NOT_FOUND messages differ (%q and %q); a hidden and a missing channel must read the same", v.name, msg, ce.Message)
			}
			if strings.Contains(ce.Message, s.Hidden) || strings.Contains(ce.Message, s.Missing) {
				return fmt.Errorf("%s: the NOT_FOUND message names a channel", v.name)
			}
		}
	}
	return nil
}

func core007(ctx context.Context, s Subject) error {
	keys := map[string]string{"PostAcknowledgement": KeyMarkupAck, "AskQuestion": KeyMarkupQuestion, "PostStatus": KeyMarkupStatus}
	text := s.markup()
	for _, v := range verbs() {
		before := len(s.Target.Writes())
		if _, _, err := v.call(ctx, s, Options{Key: keys[v.name]}, conv(s.Channel, ""), text); err != nil {
			return fmt.Errorf("%s: %w", v.name, err)
		}
		want := []string{text}
		if v.name != "AskQuestion" {
			want = append(want, KitLink)
		}
		if err := postedOnce(s, before, s.Channel, "", want...); err != nil {
			return fmt.Errorf("%s: %w", v.name, err)
		}
	}
	return nil
}

// badRequest is one request that breaks a bound; value is the offending value when it is long enough to be searched for in a
// message.
type badRequest struct {
	name  string
	value string
	call  func(ctx context.Context, s Subject) ([]Evidence, error)
}

func badRequests(s Subject) []badRequest {
	long := func(n int) string { return strings.Repeat("a", n) }
	ack := func(name, value string, edit func(*messagingv1.PostAcknowledgementRequest)) badRequest {
		return badRequest{"PostAcknowledgement " + name, value, func(ctx context.Context, s Subject) ([]Evidence, error) {
			r := &messagingv1.PostAcknowledgementRequest{Conversation: conv(s.Channel, ""), ChangeId: KitChangeID, Text: KitText, Link: KitLink}
			edit(r)
			_, ev, err := s.Target.PostAcknowledgement(ctx, Options{Key: KeyOther}, r)
			return ev, err
		}}
	}
	ask := func(name, value string, edit func(*messagingv1.AskQuestionRequest)) badRequest {
		return badRequest{"AskQuestion " + name, value, func(ctx context.Context, s Subject) ([]Evidence, error) {
			r := &messagingv1.AskQuestionRequest{Conversation: conv(s.Channel, ""), ChangeId: KitChangeID, QuestionId: KitQuestionID, Text: KitText}
			edit(r)
			_, ev, err := s.Target.AskQuestion(ctx, Options{Key: KeyOther}, r)
			return ev, err
		}}
	}
	status := func(name, value string, edit func(*messagingv1.PostStatusRequest)) badRequest {
		return badRequest{"PostStatus " + name, value, func(ctx context.Context, s Subject) ([]Evidence, error) {
			r := &messagingv1.PostStatusRequest{Conversation: conv(s.Channel, ""), ChangeId: KitChangeID, Text: KitText, Link: KitLink}
			edit(r)
			_, ev, err := s.Target.PostStatus(ctx, Options{Key: KeyOther}, r)
			return ev, err
		}}
	}
	out := make([]badRequest, 0, 3*13+2*3+5)
	// The bounds every verb shares: conversation, channel, thread, change id and text.
	type common struct {
		name, value string
		conv        *messagingv1.Conversation
		change      string
		text        string
	}
	commons := []common{
		{name: "conversation unset", conv: nil, change: KitChangeID, text: KitText},
		{name: "channel empty", conv: conv("", ""), change: KitChangeID, text: KitText},
		{name: "channel of 257 bytes", value: long(257), conv: conv(long(257), ""), change: KitChangeID, text: KitText},
		{name: "channel with a control character", conv: conv("C0KIT\x01", ""), change: KitChangeID, text: KitText},
		{name: "channel with white space", conv: conv("C0 KIT", ""), change: KitChangeID, text: KitText},
		{name: "thread outside its grammar", conv: conv(s.Channel, "-thread"), change: KitChangeID, text: KitText},
		{name: "change_id empty", conv: conv(s.Channel, ""), text: KitText},
		{name: "change_id of 31 hex", conv: conv(s.Channel, ""), change: "chg_0123456789abcdef0123456789abcde", text: KitText},
		{name: "change_id in uppercase hex", conv: conv(s.Channel, ""), change: "chg_0123456789ABCDEF0123456789ABCDEF", text: KitText},
		{name: "change_id of another prefix", conv: conv(s.Channel, ""), change: "run_0123456789abcdef0123456789abcdef", text: KitText},
		{name: "text empty", conv: conv(s.Channel, ""), change: KitChangeID},
		{name: "text of 4001 bytes", value: long(4001), conv: conv(s.Channel, ""), change: KitChangeID, text: long(4001)},
		{name: "text with a control character", conv: conv(s.Channel, ""), change: KitChangeID, text: "hello\rworld"},
	}
	for _, c := range commons {
		out = append(out,
			ack(c.name, c.value, func(r *messagingv1.PostAcknowledgementRequest) {
				r.Conversation, r.ChangeId, r.Text = c.conv, c.change, c.text
			}),
			ask(c.name, c.value, func(r *messagingv1.AskQuestionRequest) { r.Conversation, r.ChangeId, r.Text = c.conv, c.change, c.text }),
			status(c.name, c.value, func(r *messagingv1.PostStatusRequest) { r.Conversation, r.ChangeId, r.Text = c.conv, c.change, c.text }),
		)
	}
	links := []struct{ name, value string }{
		{"link not https", "http://numinance.example.test/changes/x"},
		{"link relative", "/changes/x"},
		{"link of 1025 bytes", "https://numinance.example.test/" + long(1025-len("https://numinance.example.test/"))},
	}
	for _, l := range links {
		out = append(out,
			ack(l.name, "", func(r *messagingv1.PostAcknowledgementRequest) { r.Link = l.value }),
			status(l.name, "", func(r *messagingv1.PostStatusRequest) { r.Link = l.value }),
		)
	}
	out = append(out,
		ask("question_id empty", "", func(r *messagingv1.AskQuestionRequest) { r.QuestionId = "" }),
		ask("question_id outside its grammar", "", func(r *messagingv1.AskQuestionRequest) { r.QuestionId = "q kit" }),
		ask("question_id of 129 bytes", long(129), func(r *messagingv1.AskQuestionRequest) { r.QuestionId = long(129) }),
		status("replace_message_id outside its grammar", "", func(r *messagingv1.PostStatusRequest) { r.ReplaceMessageId = "-1.2" }),
		status("replace_message_id of 257 bytes", long(257), func(r *messagingv1.PostStatusRequest) { r.ReplaceMessageId = long(257) }),
	)
	return out
}

func core008(ctx context.Context, s Subject) error {
	for _, b := range badRequests(s) {
		before := len(s.Target.Writes())
		ev, err := b.call(ctx, s)
		ce, ferr := expectFailure(s, before, err, ev, pluginv1.Reason_REASON_INVALID_ARGUMENT)
		if ferr != nil {
			return fmt.Errorf("%s: %w", b.name, ferr)
		}
		if b.value != "" && strings.Contains(ce.Message, b.value[:64]) {
			return fmt.Errorf("%s: the rejection repeats the offending value", b.name)
		}
	}
	return nil
}

func core009(ctx context.Context, s Subject) error {
	if s.RateLimited == "" || s.Unavailable == "" {
		return ErrNotApplicable
	}
	for _, v := range verbs() {
		for _, c := range []struct {
			channel string
			want    pluginv1.Reason
		}{{s.RateLimited, pluginv1.Reason_REASON_RATE_LIMITED}, {s.Unavailable, pluginv1.Reason_REASON_UPSTREAM_UNAVAILABLE}} {
			before := len(s.Target.Writes())
			_, ev, err := v.call(ctx, s, Options{Key: KeyOther}, conv(c.channel, ""), KitText)
			if _, ferr := expectFailure(s, before, err, ev, c.want); ferr != nil {
				return fmt.Errorf("%s to %s: %w", v.name, c.channel, ferr)
			}
		}
	}
	return nil
}

func core010(ctx context.Context, s Subject) error {
	forbidden := append([]string{KitText, s.markup(), s.Channel, s.Thread, s.Hidden, s.Missing, s.RateLimited, s.Unavailable}, s.ProductTexts...)
	if s.Canary != "" {
		forbidden = append(forbidden, s.Canary)
	}
	check := func(where, msg string, alsoChannels bool) error {
		if s.Canary != "" && strings.Contains(msg, s.Canary) {
			return fmt.Errorf("%s holds the canary", where)
		}
		if !alsoChannels {
			return nil
		}
		for _, f := range forbidden {
			if len(f) >= 3 && strings.Contains(msg, f) {
				return fmt.Errorf("%s holds product or request text", where)
			}
		}
		return nil
	}
	// Every failure class: not found, rate limited, unavailable and a rejected bound.
	channels := []string{s.Hidden, s.Missing}
	if s.RateLimited != "" {
		channels = append(channels, s.RateLimited, s.Unavailable)
	}
	for _, v := range verbs() {
		for _, ch := range channels {
			_, ev, err := v.call(ctx, s, Options{Key: KeyOther}, conv(ch, ""), KitText)
			_, ce, rerr := reasonOf(err)
			if rerr != nil {
				return fmt.Errorf("%s to %s: %w", v.name, ch, rerr)
			}
			if err := check(v.name+" error message", ce.Message, true); err != nil {
				return err
			}
			if len(ev) != 0 {
				return fmt.Errorf("%s: a failed call emitted a record", v.name)
			}
		}
	}
	for _, b := range badRequests(s) {
		_, err := b.call(ctx, s)
		if _, ce, rerr := reasonOf(err); rerr == nil {
			if err := check(b.name+" rejection", ce.Message, true); err != nil {
				return err
			}
		}
	}
	// A record of a successful call may name its channel, never the text or the canary.
	_, ev, err := s.Target.PostAcknowledgement(ctx, Options{Key: KeyAckTop}, &messagingv1.PostAcknowledgementRequest{
		Conversation: conv(s.Channel, ""), ChangeId: KitChangeID, Text: KitText, Link: KitLink,
	})
	if err != nil {
		return err
	}
	for _, e := range ev {
		for _, f := range e.Fields {
			if err := check("record field "+fieldName(f), f, false); err != nil {
				return err
			}
			if strings.Contains(f, KitText) {
				return fmt.Errorf("record field %s holds the message text", fieldName(f))
			}
		}
	}
	return nil
}

func core011(ctx context.Context, s Subject) error {
	cases := []struct {
		name, replace string
		conv          *messagingv1.Conversation
	}{
		{"a status of another change", s.OtherChangeStatus, conv(s.Channel, "")},
		{"a status of this change in another conversation", s.OwnStatus, conv(s.Channel, s.Thread)},
	}
	for _, c := range cases {
		before := len(s.Target.Writes())
		_, ev, err := s.Target.PostStatus(ctx, Options{Key: KeyOther}, &messagingv1.PostStatusRequest{
			Conversation: c.conv, ChangeId: KitChangeID, Text: KitText, Link: KitLink, ReplaceMessageId: c.replace,
		})
		if _, ferr := expectFailure(s, before, err, ev, pluginv1.Reason_REASON_NOT_FOUND); ferr != nil {
			return fmt.Errorf("%s: %w", c.name, ferr)
		}
	}
	return nil
}

// replies reads the subject's reply thread and checks every reply against the port's bounds.
func replies(ctx context.Context, s Subject) ([]*messagingv1.ReplyReceived, int, error) {
	if s.ReplyThread == nil {
		return nil, 0, ErrNotApplicable
	}
	rs, refused, err := s.Target.Replies(ctx, s.ReplyThread, s.ReplyAfter)
	if err != nil {
		return nil, 0, err
	}
	for _, r := range rs {
		if err := ValidateReply(r); err != nil {
			return nil, 0, err
		}
	}
	return rs, refused, nil
}

func byAuthor(rs []*messagingv1.ReplyReceived, id string) []*messagingv1.ReplyReceived {
	var out []*messagingv1.ReplyReceived
	for _, r := range rs {
		if r.GetAuthorId() == id {
			out = append(out, r)
		}
	}
	return out
}

func reply001(ctx context.Context, s Subject) error {
	rs, _, err := replies(ctx, s)
	if err != nil {
		return err
	}
	for _, c := range []struct {
		id  string
		bot bool
	}{{s.Human, false}, {s.Bot, true}, {s.App, true}} {
		got := byAuthor(rs, c.id)
		if len(got) == 0 {
			return fmt.Errorf("no reply has author_id %q", c.id)
		}
		for _, r := range got {
			if r.GetAuthorIsBot() != c.bot {
				return fmt.Errorf("author %q: author_is_bot = %v, want %v", c.id, r.GetAuthorIsBot(), c.bot)
			}
		}
	}
	return nil
}

func reply002(ctx context.Context, s Subject) error {
	rs, _, err := replies(ctx, s)
	if err != nil {
		return err
	}
	if got := byAuthor(rs, s.Renamed); len(got) < 2 {
		return fmt.Errorf("%d replies carry the renamed author's id, want both of them", len(got))
	}
	return nil
}

func reply003(ctx context.Context, s Subject) error {
	rs, refused, err := replies(ctx, s)
	if err != nil {
		return err
	}
	if refused < 1 {
		return errors.New("the reply of 16385 bytes was not refused")
	}
	for _, r := range rs {
		if len(r.GetText()) >= 16000 {
			return errors.New("a reply near or over the bound was returned, truncated or whole")
		}
	}
	return nil
}
