# verifier-command

The command verifier and the remote-command verifier (design section 15, "Command verifiers" and "Remote test machines"; ADR 0096):
capability providers of `numinance.ports.verifier.v1` over a typed command. Running a command is a provider, never a string in
configuration. Both are written against the public SDK only.

## Config

`config_ref` resolves to a `CommandConfig` (`verifier.proto`, since 1.4.0): protojson with proto names, at most 64 KiB, unknown keys
refused.

- **Template** (`CommandTemplate`): a bare program name looked up only in the operator's `-tool-dir` directories, an argument array of
  literals, typed slots and at most one output path, an environment allow-list (loader, shell start, `PATH`, `HOME`, agent socket and
  any name holding SECRET, TOKEN, PASSWORD, KEY, CREDENTIAL, AUTH, COOKIE or SESSION refused), a working directory inside the
  candidate, a timeout of 1 to 3600 seconds and an output shape (`EXIT_CODE` or `JUNIT_XML`). There is no shell anywhere.
- **Approval**: a template runs only when its digest (`sha256:` and the hex sha256 of its deterministic protobuf encoding) is in the
  owner's approved file (`-approved-templates`, one digest per line). The digest binds every element of the template and none of the
  per-run arguments. `verifier-command -template-digest <config.json>` prints it. Anything else is INVALID_ARGUMENT before anything
  runs.
- **Arguments** (`SlotValue`): data, each value exactly one argv element. A value is validated against its slot's type (clean relative
  path, test id, or one of an ENUM's allowed values) and never starts with `-`.
- **Destructive steps**: a template literal that spells a destructive step (`reset`, `drop`, `truncate`, `wipe`, `fresh`, `flushall`
  and the like, split at `:`, `-`, `_`, `.`, `/`, `=`) runs only when the template names it in `destructive_steps`. No ENUM value and no
  slot value may be one, so a binding can never add one.
- **Test selection** (`TestSelection`): changed paths are mapped to tests by prefix rules and fill one TEST_ID or PATH slot. A changed
  path that matches no rule, or no changed path, leaves the slot empty and the full suite runs: a selection never skips a test it
  cannot map.

## Command verifier

Runs the template on the extracted candidate (verifier-python's tar rules) in a private temporary directory with `PATH` (the tool
directories), a private `HOME`, `LANG` and the allow-list only, its own process group killed at the timeout, and at most 8 MiB of
output (more is LIMIT_EXCEEDED, never truncated). A template with `runs_candidate_code` runs only through the operator's nested sandbox
launcher (`-nested`, run as `<nested> -- <program> <args>`); without one it is UNAVAILABLE and candidate code never runs unnested.

## Remote-command verifier

The candidate is a pointer the host writes (`{"version":1,"worktree":"<abs>","git_dir":"<abs>","commit":"<full id>"}`, both
directories under the configured root and neither inside the other). The git directory comes from the pointer, never from the
worktree's `.git` file, which the author can rewrite. The provider:

1. refuses a worktree whose head is not the recorded commit, whose index differs from the commit's tree (a staged change), that
   has an untracked file outside the ignore rules, or whose tracked files differ from the commit's blobs in content, mode or link
   target (CONFLICT), before the machine is touched;
2. exports the tree of the commit, never the files on disk.

3. asks the host for the handle of its one credential intent, `verifier.remote.<machine>`, and resolves it to the machine's endpoint;
   an endpoint other than the manifest's one network intent runs nothing;
4. takes the machine's lock (one run at a time: an in-process slot and an atomic `mkdir <dir>/lock` on the machine; held is CONFLICT),
   syncs the tree into `<dir>/tree` of the directory reserved for Numinance, runs the template there under `env -i` and
   `timeout -s KILL`, reads the report from `<dir>/out`, and releases the lock on every path. The machine's directory must be
   absolute, clean, not `/` and end in a segment named `numinance` (`numinance`, `numinance-ci`, ...); any other is refused at start.
   A lock left by a provider that crashed while holding it keeps the machine CONFLICT until an operator removes `<dir>/lock`; it is
   never broken automatically.

Steps 1 and 2 run no code of the repository. git runs with `--git-dir` from the pointer, no system or global config, lazy fetching and
every transport off, fsmonitor, untracked cache and hooks off, and only plumbing that applies no filter (`rev-parse`, `ls-tree`,
`ls-files`, `cat-file --batch`); the provider hashes the worktree's files itself rather than letting `status` run clean filters, and
writes the export through an `os.Root` rather than letting `archive` run smudge filters. A file that a filter or an end-of-line
conversion changes on checkout therefore reads as changed and the tree is refused, never passed. A submodule is exported as an empty
directory, as `git archive` does.

A connection or sync failure is UNAVAILABLE and a required interactive sign-in is PERMISSION_DENIED (the verification context
escalates it); both are FAILED, so the layer is inconclusive, never passed. The transport is the system `ssh` and `rsync` started as
argument arrays (`SSH` in `remote`): `-F /dev/null`, `BatchMode=yes`, `IdentitiesOnly=yes`, `IdentityAgent=none`, strict host keys
from the handle's known_hosts file, no forwarding, no proxy, no control socket, no password or keyboard-interactive method. ssh hands
the remote command to a shell as one string, so every word is POSIX-quoted. The receipt adds `remote_machine`, `synced_commit` and
`residual_risk` (`candidate-code-on-remote-machine`) for a host of spec 1.4.0 or later: agent-written tests still execute on that
machine.

## Evidence

Exactly one `VerifierReport` per call: the 1.0.0 keys, `command_sha256` and test counts for a host of 1.3.0 or later, and the remote
keys above. Never the findings.

## Tests

`go test ./plugins/official/verifier-command/... ./conformance/verifier/...` (from `numinance-spec`). V1-AO is
`provider/v1ao_test.go` and the `TestV1AO_*` tests of `remote/remote_test.go`; the conformance kit runs in replay mode with a fake
remote in `conformance/verifier/v1/command_kit_test.go` (CORE cases for both providers, REMOTE-001 to REMOTE-008).

## Not done (WP-34 part 2)

- The launch of the remote-command verifier: a binary or flag set that names the machine, its reserved directory, the worktree root and
  the ssh, rsync and git paths, and a production `remote.Endpoints`. Plugin protocol v1 is handle-only and the broker never returns
  credential material, so the handle-to-key resolution needs a broker path for a materialised SSH key (a credentials change, with its
  security review). Until then only the replay build with a fake remote runs.
- The host side in `numinance`: a verification binding for the command verifiers, the host's exception to HOST-002 for exactly this
  provider's one network and credential intent, and the pointer the host writes for the work unit's worktree.
- The nested sandbox launcher itself (the sandbox fleet card), as for verifier-playwright.
