package provider

import (
	pluginv1 "github.com/numinance/numinance-spec/sdk/go/gen/numinance/plugin/v1"

	"github.com/numinance/numinance-spec/plugins/official/internal/ghprovider"
)

// CallError is a call that ends FAILED with one reason and one fixed message. The message is a constant of this file: it never
// holds a channel, a message id, the text of a message or anything the chat product returned. The wire carries the reason only;
// the message is what a test, a log line and the kit read.
type CallError struct {
	Reason  pluginv1.Reason
	Message string
}

// Error implements error; it is the fixed message.
func (e *CallError) Error() string { return e.Message }

// Unwrap lets the shared server see the reason and end the call FAILED with it.
func (e *CallError) Unwrap() error { return ghprovider.Fail(e.Reason) }

// The fixed messages. A rejection names the field, never the value and never the bound as a number.
const (
	msgConversation = "invalid request: conversation is missing"
	msgChannel      = "invalid request: conversation channel is malformed"
	msgThread       = "invalid request: conversation thread is malformed"
	msgChangeID     = "invalid request: change id is malformed"
	msgText         = "invalid request: text is malformed"
	msgLink         = "invalid request: link is malformed"
	msgQuestionID   = "invalid request: question id is malformed"
	msgReplace      = "invalid request: replace message id is malformed"
	msgAfter        = "invalid request: after message id is malformed"
	msgKey          = "invalid request: an idempotency key is required"

	msgNotFound    = "not found"
	msgDenied      = "the chat product refused the credential"
	msgRateLimited = "chat product rate limit reached, retry later"
	msgUnavailable = "chat product unavailable, retry later"
	msgUpstream    = "unexpected answer from the chat product"
	msgOverLimit   = "chat product answer is over the size limit"
	msgTimeout     = "chat product call timed out"
)

func fail(r pluginv1.Reason, msg string) error { return &CallError{Reason: r, Message: msg} }

func invalid(msg string) error { return fail(pluginv1.Reason_REASON_INVALID_ARGUMENT, msg) }

func notFound() error { return fail(pluginv1.Reason_REASON_NOT_FOUND, msgNotFound) }
