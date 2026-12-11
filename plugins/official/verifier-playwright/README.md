# verifier-playwright

The verifier provider for UI verification (design section 15: "UI verification (Playwright screenshots, for Changes touching UI
paths)"): a capability provider of `numinance.ports.verifier.v1` that runs Playwright Test on a candidate and reports what failed.
It is written against the public SDK only and names no vendor in the core: the verification context knows only the port, the
layer `ui` and the rule ids the catalog publishes (`catalog`).

## What a call does

`Run(candidate_ref, config_ref)` is one OPERATION call. The provider resolves `config_ref` through `HostService.ResolveReference`
(at most 64 KiB, strict JSON), runs Playwright and returns the findings.

- **Config** is JSON `{"check": "playwright", "settings": "<the text of a Playwright configuration module>", "timeout_seconds": 300}`.
  The settings are written as `numinance.playwright.config.mjs` at the root of the extracted tree, replacing a candidate file of that
  name, and passed with `--config`: no configuration of the candidate is read. Another check is UNAVAILABLE; an unknown key is
  INVALID_ARGUMENT. The UI paths that trigger the layer are the binding's (`ui_paths` in the toolchain, read by
  `verificationwire`), never the provider's.
- **Command**: `npx --no-install playwright test --config <config> --reporter=json --forbid-only --output <output>`. npx never
  downloads; `test.only` fails the run.
- **Candidate code runs only nested.** Playwright runs the candidate's tests and the application they start, which the port allows
  only in a nested sandbox (a separate uid and namespaces, no inherited descriptor, no write access to the provider). The provider
  does not build that sandbox; the operator names a launcher that does (`-nested`, run as `<nested> -- <command>` in the tree). Without
  one every run is UNAVAILABLE, and candidate code never runs unnested.
- **Bounds**: the candidate is a tar of regular files and directories (verifier-python's extraction rules, 64 MiB); no environment but
  `PATH` (the `-tool-dir` directories), a private `HOME`, `CI=1`; a timeout (default 5 minutes, at most 10) after which the whole
  process group is killed; at most 8 MiB of report (more ends the call FAILED, never truncated); at most 32 screenshots of at most
  8 MiB each.
- **Report** is the JSON reporter's document (Playwright Test 1.64, `types/testReporter.d.ts` `JSONReport`), read strictly where it
  matters: no trailing data, suites nested at most 32 deep, a closed set of test statuses, and stats that must count exactly the tests
  the report lists. A report that breaks any of these, an exit status other than 0 or 1, or exit 1 with no failed test and no run
  error ends the call FAILED with no findings.
- **Findings** (rule ids in `catalog`): `playwright/test-failed` (HIGH, a test whose outcome was not the expected one),
  `playwright/test-flaky` (MEDIUM), `playwright/run-error` (HIGH, an error outside any test), `playwright/no-tests` (HIGH, a run
  that ran nothing), and `numinance.directive/playwright-skip|fixme|fail` (MEDIUM, an annotation of the candidate that switches a
  test off or inverts it, which Playwright cannot be told to ignore). Messages lose Playwright's colour sequences and are normalised
  to the port's bounds; findings are merged by fingerprint (check, rule, path, message).
- **Evidence**: exactly one `VerifierReport` per call, the payload the port's `VerifierReport` message names: the 1.0.0 keys, and for
  a host of spec 1.3.0 or later `command_sha256` (the digest of the command above with placeholders for the private paths),
  `tests_passed` (flaky ones included), `tests_failed` and `screenshots` (each PNG the report attaches inside the output directory,
  as a reference `screenshot/<path>` with its sha256). Never the findings.

## Builds

| Build | Package | Use |
|---|---|---|
| `verifier-playwright` | `.` | runs Playwright through the operator's nested sandbox launcher; launched by a plugin host |
| `verifier-playwright-replay` | `cmd/replay` | the same provider over recorded Playwright output (`replay/recordings`); no Node, browser or network |

Build into a temporary directory, never into the tree: `go build -o "$(mktemp -d)/verifier-playwright-replay" ./plugins/official/verifier-playwright/cmd/replay`.

## Recordings

`testdata/record.sh` runs Playwright on each candidate of `testdata/candidates` with `testdata/config/playwright.config.mjs` and
writes the redacted report, the exit status and the screenshots under `replay/recordings/<sha256 of "kit-candidate:<name>">/`.
`seeded` lost the Pay button of its checkout page (one failed test and its failure screenshot), `clean` has it, `skipped` marks a
test `test.skip`. Recorded with Playwright 1.64 and Chromium headless shell 1255 on 2026-12-10; work, output and home directories
are rewritten to `/work`, `/output` and `/home/redacted`. `crashing` (exit 134, no output) and `malformed` (a report whose stats
say every test passed while it lists a failed one, with an instruction in the error text) are written by hand.

## Tests

`go test ./plugins/official/verifier-playwright/...` (from `numinance-spec`): the catalog, the report parser and its bounds, the
server over the replay Runner (the seeded defect with its screenshot receipt, the clean pass, the skip directive, the receipt keys
an older host does not get, crashing and lying output, the strict config) and the exec runner through a stand-in launcher. The
host-level acceptance is `verificationwire` `playwright_e2e_test.go`.

## Not done

- The nested sandbox launcher itself (the sandbox fleet card); until it exists the live build is UNAVAILABLE.
- A candidate that carries the whole worktree and its installed dependencies: the host-run executor's candidate holds the manifest
  and the changed files only, so a live run sees no `node_modules` and no unchanged file (the sandbox fleet card, with the
  candidate store).
- Uploading the screenshots: plugin protocol v1 has no upload, so the receipt names each image by digest and the image stays in the
  provider's temporary directory (a plugin protocol change; WP-30 reads the references for the PR proof).
- The SBOM and provenance references in the manifest are placeholders, as in the other official providers.
