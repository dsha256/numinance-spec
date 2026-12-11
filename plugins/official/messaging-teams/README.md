# messaging-teams

The messaging provider for Microsoft Teams: a thin Teams app that is a capability provider of `numinance.ports.messaging.v1` (plugin
id `dev.numinance.messaging-teams`) over Microsoft Graph channel messages. It is written against the public SDK only and names no
vendor in the core: the change context knows only the port. It has the same structure as `messaging-slack`. There are two builds:
the replay build, over a hand-written redacted cassette, and the live build, which reaches `graph.microsoft.com` through the egress
proxy with a credential handle for the Graph token.

## What a call does

Three verbs, each one `PluginService.Invoke`, each LOW, keyed by the host's idempotency key, with a dry run and one
`messaging-action` record.

| Verb | What it sends |
|---|---|
| `PostAcknowledgement` | a read of the conversation (the channel's latest messages, or the thread's replies); if a message of the account carries the key's hash, it is the answer (`GET /me` names the account); otherwise one `POST .../messages` (or `.../messages/{thread}/replies`) |
| `AskQuestion` | the same, with the kind `question` |
| `PostStatus` | without `replace_message_id`, the same; with it, a `GET` of that one message in the conversation, a check that it is the account's own status of the same change, then one `PATCH` of its body |

- **Ids.** A conversation channel is the team id and the channel id joined by a colon:
  `<team guid>:19:<id>@thread.tacv2`. A thread, a message id and `replace_message_id` are Graph's decimal chatMessage ids. Both
  forms sit inside the grammars of `messaging.proto`; a value in the grammar but not in the Teams form is INVALID_ARGUMENT.
- **Requests** are validated against `messaging.proto` (channel, thread and message id grammars, change id, text of 1 to 4000
  printable bytes, https link) before anything is sent. A rejection is one fixed message per field and never repeats the value.
- **Text is posted as text.** The body is HTML in which the provider escaped `&`, `<`, `>`, `"` and `'`, so no element can appear:
  a Teams mention is an `<at>` element with an entry in the message's `mentions`, a link with hidden text is an `<a>` element and
  formatting is an element. The message carries no `mentions`, no `attachments` and no subject; line breaks are the only element
  the provider writes. The link goes on its own line as escaped text, never an `<a>` element, and the provider attaches no card.
  Graph has no setting that turns a client's URL preview off; whether a Teams client shows one for a URL in a posted message has
  not been checked against a live tenant.
- **Idempotency.** Graph keeps no metadata on a channel message that a caller could set and read back, so every message ends with
  a visible reference line, `ref numinance/<kind>/<change id>/<hash>`, where the hash is the first 16 bytes of the SHA-256 of the
  host's key, never the key itself. A repeat finds the message by that line in the latest 50 messages of the channel (50 replies of
  a thread). Anyone in the channel can write the same line, so a message counts only when its author is the account of the
  credential in use. An edit keeps the reference line of the message it edits.
- **Errors.** HTTP 403 (a channel the account is not a member of) and 404 are one `NOT_FOUND` with one message; 401 is
  `PERMISSION_DENIED`; 429 is `RATE_LIMITED`; 5xx is `UPSTREAM_UNAVAILABLE`; anything else is `UPSTREAM_ERROR`. No message holds a
  channel, a text or anything Graph answered. An outage is an error, never an empty answer.
- **Evidence.** Each write that posted, edited or found its message emits one `messaging-action` record: `verb`, `channel`,
  `thread`, `change_id`, `message_id`, `result` (`posted`, `existing` or `edited`). Never the text. A dry run emits none.

## Replies

`provider.Reader.Replies` is the polling read of the ReceiveReply event: the replies of the question's thread
(`GET .../messages/{thread}/replies`), each reply after the question mapped to `ReplyReceived`, oldest first. Graph's message ids grow
with the creation time, so "after" is a larger id. plugin/v1 does not yet define how a provider delivers the event to the host; the
intake path that polls calls the reader. Graph change notifications and Bot Framework activities are not used: both need an
endpoint that receives calls and a secret or key to check them, and this process receives nothing and holds no secret.

- `author_id` is the stable Entra object id of a user, or the id of the application (a bot, a connector or a webhook) for an
  application's message; a renamed account keeps its id. `author_is_bot` is true for every application. `author_display_name` is
  display only.
- The text is untrusted data: every element is removed (a line break or the end of a paragraph becomes a line feed), HTML's
  character references are decoded once, control, bidirectional, zero-width and other non-printable characters are dropped, and a
  mention stays the name it shows, never resolved. A reply over 16384 bytes, or with no usable author, id, thread or time, is
  refused (counted), never truncated. System events and deleted messages are not replies.
- One page of 50 replies is read.

## Builds

| Build | Package | Use |
|---|---|---|
| `messaging-teams-replay` | `cmd/replay` | the provider over the embedded cassette; no network, no token; its manifest declares no network destination, no credential intent and the dev environment only |
| `messaging-teams` | `cmd/live` | the provider for the tenant of the broker's Graph token, through the egress proxy; its manifest declares `graph.microsoft.com` on port 443 and the credential intent `messaging.teams.graph` |

Build into a temporary directory, never into the tree: `go build -o "$(mktemp -d)/messaging-teams" ./plugins/official/messaging-teams/cmd/live`
from `numinance-spec`. Run by hand, either build refuses (wrong magic cookie).

## Live mode

- **Credential.** The provider asks the host for a handle for `messaging.teams.graph` and sends it in `Numinance-Handle`. The egress
  proxy strips it and injects `Authorization: Bearer <Graph token>` from the broker. The token is never in this process, its flags,
  its environment or its logs.
- **Account.** Graph accepts a new channel message only with a delegated token (application permissions post only for import), so
  the token belongs to a dedicated Numinance account of the tenant, a member of every team and channel it posts to. Delegated scopes:
  `ChannelMessage.Send` (post and reply), `ChannelMessage.ReadWrite` (edit the account's own message), `ChannelMessage.Read.All`
  (read messages and replies) and `User.Read` (`GET /me`). A channel the account is not in reads as not found.
- **Egress.** `provider.Live` accepts only `https` requests for `graph.microsoft.com` that carry a handle the host gave a proxy for,
  and sends each to that proxy as an absolute-form request for `graph.microsoft.com:443`. Every URL is built from
  `graph.microsoft.com/v1.0` and escaped path segments; no URL of an answer is fetched (an `@odata.nextLink` is ignored) and no
  redirect is followed. Answers are bounded to 4 MiB and 30 seconds.

## Tests

`go test ./plugins/official/messaging-teams/... ./conformance/messaging/...` from `numinance-spec`; no network and no token.

| Test | What it shows |
|---|---|
| `TestConformance_ReplayingTeamsProviderPassesEveryCase` | the messaging kit, all 14 cases, none skipped |
| `TestAcknowledgement_PostsPlainTextOnceAndAnswersARepeat` | the post's body, its reference line, the record, a repeat answered without a post, a planted message refused |
| `TestQuestionAndReply_TheAnswerArrivesAsUntrustedData` | one question, the human's reply as `ReplyReceived`, hostile HTML reduced to plain data |
| `TestStatus_PostsThenEditsInPlace` | a status and its in-place edit, escaped, with the reference line kept |
| `TestRequests_StayOnGraphWithoutCredentials` | every request of the kit is for `graph.microsoft.com`, the account or a channel of the team, without a credential |
| `TestRequests_RefuseAChannelNotOfTheTeamsForm` | a channel in the grammar but not `<team>:<channel>` is rejected before anything is sent |
| `TestLive_RefusesARequestWithoutAHandleOrForAnotherHost` | the live transport refuses before sending |
| `TestManifest_SatisfiesTheHostsRulesForThePort` | one capability per RPC, fitting its annotation; the replay manifest declares no network and no credential |
| `TestEmbedded_IsRedactedAndInvented` | the cassette holds no token-shaped string, no tenant URL and only invented ids |

The cassette (`replay/testdata/teams.json`) is written by hand from the public Graph v1.0 reference for an invented tenant; every
GUID starts with `00000000-0000-4000-8000-` and every channel is a `kit` name.
