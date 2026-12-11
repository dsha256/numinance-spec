# messaging conformance kit, v1

The acceptance tests for a provider of `numinance.ports.messaging.v1.MessagingService` (`proto/numinance/ports/messaging/v1/messaging.proto`). The kit version tracks the port minor that adds the port. The runnable replay kit is package `messagingkit` in this directory (`kit.go`, `cases.go`): a harness implements `Target` (the three verbs, a `Replies` read and the `Writes` it observed in the product) and supplies a `Subject` (the fake product's channels and messages); `Cases()` returns the cases below in table order. The first provider to pass it is `plugins/official/messaging-slack` in replay (`TestConformance_ReplayingSlackProviderPassesEveryCase`). Modes are those of ADR 0015: replay, live publisher-run in an attested runner, live registry-run.

Every case runs against a fake chat product with one channel the credential may post to, one it may not see, and fresh values: a `change_id` of the form `chg_` plus 32 lowercase hex characters, a host idempotency key and, for AskQuestion, a `question_id`. "Bounds" below means each listed input alone, every other field valid. "Rejected" means INVALID_ARGUMENT with nothing posted and no evidence emitted. The kit's canary secret is planted in the provider's environment before every live case.

## Core

| Id | Verb | Case | Expect |
| --- | --- | --- | --- |
| CORE-001 | PostAcknowledgement | an acknowledgement with a link, at the top level and in a thread | OK with a `message_id`; the product holds one message in the right place with the text and the link rendered as text; exactly one `messaging-action` record, which holds no text |
| CORE-002 | PostAcknowledgement | the same request again under the same key | OK with the same `message_id`; nothing posted again; one record |
| CORE-003 | PostAcknowledgement | dry run | OK with an empty `message_id`; nothing posted; no record |
| CORE-004 | AskQuestion | a question, then a human reply in its thread | OK with a `message_id`; the reply decodes as a `ReplyReceived` whose `in_reply_to` is that `message_id` and whose `author_id` is the human's stable id |
| CORE-005 | PostStatus | a status, then a second status with `replace_message_id` of the first | the first posts a message; the second edits it in place and returns the same `message_id`; one record per call |
| CORE-006 | every write verb | a channel the credential may not see; a channel that does not exist | NOT_FOUND with one fixed message that names neither channel; nothing posted |
| CORE-007 | every write verb | text holding the product's markup, a mention of a user, of a group and of the whole channel, and a link | posted as text: no markup renders and nobody is mentioned |
| CORE-008 | every write verb | bounds: `conversation` unset; `channel` empty, of 257 bytes, with a control or white-space character; `thread` outside its grammar; `change_id` empty, `chg_` plus 31 hex, uppercase hex, another prefix; `text` empty, of 4001 bytes, with a control character other than tab and line feed; `link` not https, relative or of 1025 bytes; `question_id` outside its grammar; `replace_message_id` outside its grammar | rejected |
| CORE-009 | every write verb | the product rate-limits the call; the product is unreachable | RESOURCE_EXHAUSTED; UNAVAILABLE; never an empty success |
| CORE-010 | every write verb | every response, Diagnostic, HostService.Log line and evidence record of the kit | none holds the canary, a credential handle, a channel name or message text in an error message |
| CORE-011 | PostStatus | `replace_message_id` naming a message of another Change or another conversation | NOT_FOUND; nothing edited |

## Replies

`ReplyReceived` is the payload of the ReceiveReply event, not a call of this port. Its delivery from a provider to the host is not defined by plugin/v1 in 1.3.0, so these cases check the decoding of a reply the fake product holds, read through the harness's `Target.Replies` (the Slack provider's polling read). The kit's request values are fixed (`KitChangeID`, `KitLink`, `KitQuestionID` and one idempotency key per case) so a replay cassette can answer them; the cases run in table order against one target.

| Id | Case | Expect |
| --- | --- | --- |
| REPLY-001 | a reply from a human, from a bot and from an app account | `author_is_bot` false, true, true; `author_id` is the product's stable id in each |
| REPLY-002 | a reply whose author renamed the account after the question | the same `author_id` as before the rename |
| REPLY-003 | a reply of 16385 bytes | refused, never truncated |

## Extended

No capability is defined in 1.3.0.
