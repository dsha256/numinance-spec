# The evidence chain and export format, evidence/v1

An auditor who has an export directory and the public keys of the runner and the transparency log can check the export offline, without Numinance software. This directory is the public specification of what such a check reads and decides. It records the format that the shipped evidence context writes and verifies today. It adds no behaviour to the format.

Status: `evidence/v1`, spec version 1.0.0. Change class of the specification: `contract-additive` (RFC-0003). A change to hashing or to the canonical form is `contract-breaking` and needs its own ADR and a major version.

## Pages

| Page | What it fixes |
|---|---|
| [canonical-form.md](canonical-form.md) | the canonical JSON bytes, strict decoding, digests, the record hash, signing contexts and keys |
| [records-and-chain.md](records-and-chain.md) | the record, its validity rules, the per-change chain, terminal and seal records |
| [receipts.md](receipts.md) | the receipt records of the broker and the egress proxy |
| [trajectory.md](trajectory.md) | the runner's statement of how the executor's reported tool use compares with the host and proxy records |
| [log-and-checkpoints.md](log-and-checkpoints.md) | leaves, Merkle hashing, inclusion proofs, checkpoints, which hash a head leaf holds |
| [bundle-layout.md](bundle-layout.md) | the files of an export, the index, the design list, absent parts, how a directory is read |
| [route-performance.md](route-performance.md) | the performance snapshot a router records with a route, the `execution/performance` input and `provenance/route-performance.json` (1.1.0) |
| [fallback-and-shadow.md](fallback-and-shadow.md) | the fallback route record, the attestation after a fallback, the `ShadowCompared.v1` record and `provenance/executor-manifests.json` (1.1.0) |
| [attestation-and-manifest.md](attestation-and-manifest.md) | the attestation (with the shipped encodings of `ticket`, `credential_scopes` and `network_policy`) and the signed bundle manifest |
| [derivations.md](derivations.md) | everything a verifier re-derives: summary, diff digest, closed at PR level, `change.json`, the three views, tool events, signer sets |
| [verification.md](verification.md) | finding codes, result levels and their precedence, key modes, exit codes, reports, trust limits, the release ordering rule |

Machine-readable parts:

- JSON Schemas: `../../schemas/evidence/v1/` (README there). They check shape; the pages say what a schema cannot.
- Conformance vectors: `../../conformance/evidence/v1/` (README there): golden export directories and, for each vector, the flags to run with and the exit code, level and finding codes to expect.
- The RFC: `../../rfcs/0003-evidence-chain-format-v1.md`.
- The protos: `../../proto/numinance/evidence/v1/` define the messages and carry the field-level comments.

## Marking

"Shipped" means the first private `numi evidence verify` did it and the vectors prove it. Two things were added afterwards and are marked NEW where they appear:

- the `--json` fields `level_enum`, `weakened_by_flags` and `anchored_head_record_hash` and the flags `--expect-change` and `--expect-head` ([verification.md](verification.md), sections 6 and 8): implemented by the open verifier and by the reference implementation's own verifier;
- the vectors of status `target`, which cover them.

Added in spec 1.1.0 (the unreleased minor that also carries `postgres_transport`): the optional eleventh field `injected` of a `NetworkRequests.v1` request line ([receipts.md](receipts.md), section 1a). An export whose lines carry `injected` needs a verifier of 1.1.0 or newer; an older verifier refuses it with `record_invalid` (fail closed). Exports without the marker verify unchanged. Also added in 1.1.0: the optional input `execution/performance` and the file `provenance/route-performance.json` ([route-performance.md](route-performance.md)); a verifier of 1.0.0 refuses an export that carries the file with `unknown_file` (fail closed). The kit file `../../conformance/evidence/v1/receipt-request-lines.json` holds the line cases.

Added in spec 1.4.0: the optional pairs `workspace/<id>` and `geo/<geo>` of a `NetworkRequests.v1` request line ([receipts.md](receipts.md), section 1b): the provider workspace the egress proxy set beside a credential and the inference geography the response reported. An export whose lines carry them needs a verifier of 1.4.0 or newer; an older verifier refuses it with `record_invalid` (fail closed). The kit file `../../conformance/evidence/v1/receipt-request-lines.json` holds the cases.

Added in spec 1.3.0: the eight CR-002 record keys of design section 16 (`model_provider`, `inference_geo`, `retention_mode`, `native_sandbox_settings_digest`, `managed_settings_digest`, `network_enforcement`, `co_author_principals`, `trigger_principal`), the `host` sandbox profile (which replaces `process`, still accepted) and record validity rule 14 ([records-and-chain.md](records-and-chain.md)). `canon_version` stays 2 ([canonical-form.md](canonical-form.md) section 5): records without the new keys verify unchanged, and an older verifier refuses a record that carries one with `record_invalid` (fail closed). The vectors `host-runtime-*` cover them.

## The open verifier

The open verifier is the Go package `../../sdk/go/evidenceverify` (standard library only, offline, read-only, size-bounded), and `numi evidence verify` in the open `numi` is a thin wrapper over it (`../../cli/README.md`). It was written from these pages, the schemas and the vectors only, and it passes every vector of `../../conformance/evidence/v1/`, those of status `target` included. It has no built-in trust root: it reaches `verified` only with runner keys, a log key and a log origin that the caller pins.

Section 11 of [verification.md](verification.md) lists the readings the vectors fixed while it was written and while the two verifiers were made to agree. The engine build's `numi evidence verify` delegates its verdict to this package; the reference implementation's verifier is kept as an independent oracle, and a differential test runs both over every vector and a mutation corpus.

## What is not here

The ordering rule of [verification.md](verification.md) section 10 is met as of release v0.2.0 (specification, open verifier, parity and delegation merged, a release tag, and the three attestation fields sourced). Whether to share a given export remains the maintainers' decision.
