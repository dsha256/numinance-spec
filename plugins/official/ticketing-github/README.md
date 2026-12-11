# ticketing-github

The ticketing provider for GitHub Issues: a capability provider of `numinance.ports.ticketing.v1` (plugin id
`dev.numinance.ticketing-github`) over the GitHub REST API. It is written against the public SDK only, on the same skeleton as
`scm-github` (`plugins/official/internal/ghprovider`), and names no vendor in the core: the change context knows only the port. It
holds no token: it asks the host for a credential handle for the intent `ticketing.github.api` and sends the handle to the egress
proxy, which injects the credential. The one network destination is `api.github.com:443`.

It serves intake from a GitHub issue and status mirroring to it (design section 6, Opened row and last paragraph; WP-29): the issue
is read with `GetIssue` and comments are posted with `CommentOnIssue`.

## Formats

A project is a repository, `<owner>/<repo>` (two segments of the port's project grammar). An issue key is the issue number: digits,
no leading zero, at most ten. Anything else is `INVALID_ARGUMENT` before a request is sent.

## What a call does

| Verb | Risk | What it sends |
|---|---|---|
| `GetIssue` | READ | one `GET` of the issue |
| `SearchIssues` | READ | up to three pages of `GET` of the repository's issues; the text is matched here, as plain text |
| `CommentOnIssue` | LOW, keyed | a `GET` of the issue, `GET`s of its comments (at most ten pages), then, if no comment of this key exists, one `POST` |
| `TransitionIssue` | MEDIUM | nothing: not served by this build (`PERMISSION_DENIED` after the request is validated) |
| `LinkIssue` | LOW | nothing: not served by this build (`PERMISSION_DENIED` after the request is validated) |

- **Not found.** A missing issue, a pull request, an issue of another repository, a transferred issue (a permanent redirect, never followed),
  a deleted one (410) and one the credential may not see (401, or 403 other than a rate limit) are all one `NOT_FOUND`.
  Any other 3xx answer, of any read, is `UPSTREAM_ERROR`: a redirected search or comment lookup never reads as empty.
- **Answers are untrusted**: at most 4 MiB, decoded without trust, stripped of control, bidirectional, zero-width and other format
  characters and bounded to the port's limits. A body's HTML comments are dropped, because a person reading the issue does not see
  them; the rest of the Markdown is kept as characters. No URL of an answer is read. An empty title or an unknown state is
  `UPSTREAM_ERROR`.
- **States.** `open` is `OPEN`; `closed` with reason `not_planned` or `duplicate` is `CANCELED`; any other `closed` is `DONE`. The
  code host has no in-progress state.
- **Search** never uses the code host's search syntax, where a qualifier in the text (`repo:other/x`) could reach another
  repository: it lists the one repository's issues and matches the text itself.
- **Comments** are the text in a fenced code block longer than any backtick run in it, so a mention, a link or an image in the text
  stays characters and notifies nobody, followed by a hidden marker derived from the host's idempotency key (the key itself is never
  written). A retry finds the comment by the marker and answers `existing`; a comment that carries the marker but not exactly the
  text asked for (edited, or planted) is `UPSTREAM_ERROR` and nothing is posted. More than ten pages of comments is
  `LIMIT_EXCEEDED`, rather than risk a second comment.
- **Operation ids** are always empty: the code host has no issue property to hold them. The one write this build serves reconciles
  through its own marker.
- **Evidence.** Each comment made or found emits one `ticketing-action` record: verb, project, key and the comment id. Never a title,
  a body or a comment text.

## Known gaps

- The conformance kit `conformance/ticketing/v1` is not run against this provider yet: it needs a recorded replay world of the code
  host. The provider tests use an in-process fake of the issues API.
- `TransitionIssue` and `LinkIssue` are not served: intake and status mirroring do not need them.

## Tests

```
cd numinance-spec && go test ./plugins/official/ticketing-github/...
```
