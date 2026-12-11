# messaging-slack

The messaging provider for Slack: a thin Slack app that is a capability provider of `numinance.ports.messaging.v1` (plugin id
`dev.numinance.messaging-slack`) over the Slack Web API. It is written against the public SDK only and names no vendor in the core:
the change context knows only the port. There are two builds: the replay build, over a hand-written redacted cassette, and the live
build, which reaches `slack.com` through the egress proxy with a credential handle for the bot token.

## What a call does

Three verbs, each one `PluginService.Invoke`, each LOW, keyed by the host's idempotency key, with a dry run and one
`messaging-action` record.

| Verb | What it sends |
|---|---|
| `PostAcknowledgement` | a read of the conversation (`conversations.history`, or `conversations.replies` for a thread) with metadata; if a message of the bot carries the key's hash, it is the answer (`auth.test` names the bot); otherwise one `chat.postMessage` |
| `AskQuestion` | the same, with the question id in the message metadata |
| `PostStatus` | without `replace_message_id`, the same; with it, a read of that one message, a check that it is in the conversation, is the bot's own and is a status of the same change, then one `chat.update` |

- **Requests** are validated against `messaging.proto` (channel, thread and message id grammars, change id, text of 1 to 4000
  printable bytes, https link) before anything is sent. A rejection is one fixed message per field and never repeats the value.
- **Text is posted as text.** The provider escapes `&`, `<` and `>`, the only way Slack text mentions a user, a group, `here`,
  `channel` or `everyone`, or carries a link with hidden text. A post sets `mrkdwn: false`, `parse: none`, `link_names: false`,
  `unfurl_links: false` and `unfurl_media: false`; an edit sets `parse: none` and `link_names: false` (chat.update resets them
  otherwise; it has no `mrkdwn` argument, so formatting characters in an edited status may render as formatting, while a mention or
  a markup link still cannot). The link goes on its own line.
- **Idempotency.** Every message carries Slack message metadata (`event_type` `numinance_message`) with the change id, the kind of
  message, the question id and the first 16 bytes of the SHA-256 of the host's key (field `op`), never the key itself: metadata is readable by any
  member of the workspace. A repeat finds the message by the hash in the latest 50 messages of the channel (200 of a thread). Anyone
  can post the same metadata, so a message counts only when its author is the bot user of the credential in use.
- **Errors.** `channel_not_found`, `not_in_channel`, `thread_not_found`, `message_not_found` and `cant_update_message` are one
  `NOT_FOUND` with one message; authentication and scope errors and `is_archived` are `PERMISSION_DENIED`; HTTP 429, `ratelimited`
  and `message_limit_exceeded` are `RATE_LIMITED`; HTTP 5xx and Slack's transient errors are `UPSTREAM_UNAVAILABLE`; anything else is
  `UPSTREAM_ERROR`. No message holds a channel, a text or anything Slack answered. An outage is an error, never an empty answer.
- **Evidence.** Each write that posted, edited or found its message emits one `messaging-action` record: `verb`, `channel`,
  `thread`, `change_id`, `message_id`, `result` (`posted`, `existing` or `edited`). Never the text. A dry run emits none.

## Replies

`provider.Reader.Replies` is the polling read of the ReceiveReply event: `conversations.replies` of the question's thread after the
question, each message mapped to `ReplyReceived`. plugin/v1 does not yet define how a provider delivers the event to the host; the
intake path that polls calls the reader. The Events API is not used: authenticating its requests needs the app's signing secret, and
this process holds no secret.

- `author_id` is Slack's stable `user` id (or `bot_id` for an integration's bot message), the only author field the Engine matches
  against the requester. A renamed account keeps its id. `author_is_bot` is true for a message with a `bot_id`, an `app_id` or the
  `bot_message` subtype. `author_display_name` is display only.
- The text is untrusted data: Slack's three escapes are decoded once, control, bidirectional, zero-width and other non-printable
  characters are dropped, and a mention stays its characters (`<@U123>`), never resolved. A reply over 16384 bytes, or with no usable
  author, id or time, is refused (counted), never truncated. Joins and other events in the thread are not replies.
- One page of 200 replies is read.

## Builds

| Build | Package | Use |
|---|---|---|
| `messaging-slack-replay` | `cmd/replay` | the provider over the embedded cassette; no network, no token; its manifest declares no network destination, no credential intent and the dev environment only |
| `messaging-slack` | `cmd/live` | the provider for the workspace of the broker's bot token, through the egress proxy; its manifest declares `slack.com` on port 443 and the credential intent `messaging.slack.api` |

Build into a temporary directory, never into the tree: `go build -o "$(mktemp -d)/messaging-slack" ./plugins/official/messaging-slack/cmd/live`
from `numinance-spec`. Run by hand, either build refuses (wrong magic cookie).

## Live mode

- **Credential.** The provider asks the host for a handle for `messaging.slack.api` and sends it in `Numinance-Handle`. The egress
  proxy strips it and injects `Authorization: Bearer <bot token>` from the broker. The token is never in this process, its flags, its
  environment or its logs.
- **Egress.** `provider.Live` accepts only `https` requests for `slack.com` that carry a handle the host gave a proxy for, and sends
  each to that proxy as an absolute-form request for `slack.com:443`. Every URL is built from `slack.com` and a method name; no URL
  of an answer is fetched and no redirect is followed. Answers are bounded to 4 MiB and 30 seconds.
- **Slack app.** Bot token scopes: `chat:write`, `channels:history` and `groups:history` (and `im:history`, `mpim:history` for direct
  conversations). The bot must be a member of every channel it posts to; a channel it is not in reads as not found.
- **Rate limits.** `conversations.history` and `conversations.replies` are limited much harder for an app installed outside its own
  organisation and not listed in the Slack Marketplace; a self-hosted install is an internal app of the customer's organisation.

## Tests

`go test ./plugins/official/messaging-slack/... ./conformance/messaging/...` from `numinance-spec`; no network and no token.

| Test | What it shows |
|---|---|
| `TestConformance_ReplayingSlackProviderPassesEveryCase` | the messaging kit, all 14 cases, none skipped |
| `TestAcknowledgement_PostsPlainTextOnceAndAnswersARepeat` | the post's flags, text and metadata, the record, a repeat answered without a post, a planted message refused |
| `TestQuestionAndReply_TheAnswerArrivesAsUntrustedData` | one question, the human's reply as `ReplyReceived`, hostile text reduced to plain data |
| `TestStatus_PostsThenEditsInPlace` | a status and its in-place edit |
| `TestRequests_StayOnTheWebAPIWithoutCredentials` | every request of the kit is for `slack.com`, a known method, without a credential |
| `TestLive_RefusesARequestWithoutAHandleOrForAnotherHost` | the live transport refuses before sending |
| `TestManifest_SatisfiesTheHostsRulesForThePort` | one capability per RPC, fitting its annotation; the replay manifest declares no network and no credential |
| `TestEmbedded_IsRedactedAndInvented` | the cassette holds no token-shaped string, no workspace URL and only invented ids |

The cassette (`replay/testdata/slack.json`) is written by hand from the public Web API reference for an invented workspace; every id
has a `KIT` prefix. Three exchanges serve the Engine's intake acceptance test in channel `C0KITINTAKE`: an empty history, and one
`chat.postMessage` each for the acknowledgement and a status of the invented change `chg_00000000000000000000000000000001`. They name
the channel, the change and the kind, not the key hash, because the host derives the key per call.
