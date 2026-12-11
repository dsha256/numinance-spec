// The scm port: reads a source repository and its pull requests, and opens, updates, comments on and merges pull requests. Any code host that has repositories, branches, pull requests, status checks and branch protection can implement every core verb (GitHub, GitLab, Bitbucket, Gitea); a vendor feature beyond them is a capability `scm.<feature>` negotiated at handshake, added in a later minor; there is no VendorCall in 1.0.0, because the host refuses a provider that does not declare every side-effecting RPC of its port, and an escape hatch no provider implements is a PRIVILEGED capability that does nothing.
// Callers: the release context calls the write verbs, the profile and policy side read the base revision at intake through GetRepository, and the knowledge side may read files and trees and, since 1.3.0, the reviews and the changed files of a pull request (ListReviews, ListChangedFiles) to decide whether a repository-memory pull request was approved by an authorised reviewer at its head. The host decides every call, on the exact request bytes, against the grant of the identity named in ActionContext: OpenPullRequest, UpdatePullRequest, CommentOnPullRequest and CreateBranch, and since 1.3.0 MarkReadyForReview, ReplyToReviewComment and UpdateBranch, under the author-agent identity of the Change, MergePullRequest under the release-pipeline identity only. A call that comes from an identity that is neither, and a MergePullRequest from the author of the Change (the same principal or the same run_id as any author run), is refused by the policy floors before Invoke; the provider never decides who may merge. The port is never a model tool, and no tool_groups or scopes are declared.
// Authority: every request names its repository in `repository`, which the Engine marks as the resource of the call (RFC-0002): a call on a repository outside the acting grant's resource scope is denied before dispatch. A provider holds no credential of its own: it asks the host for a credential handle for the intent its manifest declares and sends the handle to the egress proxy, never a raw token. A provider never reports an effect it did not make, and reconciles a retry before it acts: the host's idempotency key names the operation, and a replay answers the first result (an open pull request for the same head and base is returned, not opened again; a merge already done is answered as done).
// Untrusted answers: every title, body, branch name, label, URL, check name, check output, commit message, review comment, comment author and file content that the host holds comes from the code host and is untrusted data, whoever wrote it on the host. A review comment stays untrusted even when its author is a reviewer the profile authorises: only such comments, or comments from allow-listed bot identities matched by the host's stable author_id and never by a display name, trigger the review-comment loop, and their text never becomes an instruction (design section 12). The release context size-limits it, validates it against this file, stores it by digest and labels and delimits it as untrusted wherever it reaches a prompt, a ticket or a pull request, never as instructions. Nothing a provider answers changes policy, a grant, a tool list or an approval. A merge decision never rests on a field of a response that a pull request author controls (the text of a body or a comment).
// Protected paths: branch protection is the second line behind the mount. GetBranchProtection reports what the host enforces so that the release context can refuse to merge a pull request whose base branch has no required review or no required check; the provider reports the host's state and never changes it, and no verb of this port edits protection, a workflow file or a ruleset.
// Payloads: requests carry ids, names and bounded text; files are returned inline only up to max_bytes (a repository file is not a Reference because the scm host is the store). No verb returns a diff.
// Status codes: INVALID_ARGUMENT for a request that breaks a bound; NOT_FOUND for a repository, revision, branch, file or pull request the host hides or lacks; PERMISSION_DENIED when the host refuses the credential openly; ALREADY_EXISTS for a CreateBranch whose name is taken at another revision; FAILED_PRECONDITION for a pull request that is not mergeable, not open or whose head moved from head_revision, and for a merge the base branch's protection refuses; RESOURCE_EXHAUSTED when the host rate-limits the call; UNAVAILABLE for a host that cannot be reached or a transient failure the caller may retry. A provider never invents a result: an outage is an error, never an empty answer.
// Evidence: OpenPullRequest declares one record type, pr-ref: a provider emits exactly one per call that opened or found the pull request, through HostService.EmitEvidence, a compact receipt of the pull request's reference (repository, number, head and base revisions, never the title or body). A call that ends SUCCEEDED without it is PARTIAL. The other verbs declare no evidence in 1.0.0: the merge's record is the host's capability record, and the release context writes its own facts as events.
// Bounds: every string is at most 1024 bytes unless stated; over-limit input is rejected, never truncated by the host; enums are closed, and zero and unknown numbers are rejected; a field unknown to the host's descriptor copy is rejected (plugin/v1 Invoke strict decoding), so a provider sends a field added in a later minor only when HandshakeRequest.spec_version is at least that minor or behind a negotiated capability. Printable means Unicode categories L, M, N, P, S and U+0020. A rejection names an index-based field path and the violated bound, never the offending value.
// Formats: repository is the repository's full name `<owner>/<name>`, matching ^[A-Za-z0-9][A-Za-z0-9._-]{0,99}/[A-Za-z0-9._-]{1,100}$ with no '.' or '..' name segment. A revision is a full commit id: 40 or 64 lowercase hexadecimal characters; a branch name or a tag never stands for a revision, because it moves. A branch name is valid under git check-ref-format --branch, 1 to 255 bytes, printable ASCII. A path is relative to the repository root, '/'-separated, printable, with no leading '/', no '\' and no empty, '.' or '..' segment.
// Since 1.3.0 (CR-002, design sections 6, 7 and 10): the draft flag of OpenPullRequest, so a draft pull request opens at the first checkpoint of Implementing; MarkReadyForReview; ListReviewComments and ReplyToReviewComment for the review-comment loop; ListCheckRuns, GetMergeability and UpdateBranch for the self-heal loop; ListReviews and ListChangedFiles, the reads of the reviews a pull request holds and of the files it changes, for the review-comment loop and the repository-memory approval (design sections 10, 12 and 14). Every host that has pull requests, review comments, reviews, changed-file lists, check runs and branch updates can implement them (GitHub, GitLab, Bitbucket, Gitea), so they are core verbs. A host that does not report which commit a review was of answers an empty revision, and a caller that needs an approval of a given head never counts such a review. A provider built against an earlier minor declares no entry for the 1.3.0 write verbs, and the host refuses to install a provider that does not declare every side-effecting RPC of its port; such a provider is upgraded before a 1.3.0 host installs it.
// Every element is since 1.0.0 unless its own annotation states a later since; every element added by the 1.3.0 paragraph above is since 1.3.0.

// @generated by protoc-gen-es v2.16.0 with parameter "target=ts"
// @generated from file numinance/ports/scm/v1/scm.proto (package numinance.ports.scm.v1, syntax proto3)
/* eslint-disable */

import type { GenEnum, GenFile, GenMessage, GenService } from "@bufbuild/protobuf/codegenv2";
import { enumDesc, fileDesc, messageDesc, serviceDesc } from "@bufbuild/protobuf/codegenv2";
import type { Timestamp } from "@bufbuild/protobuf/wkt";
import { file_google_protobuf_timestamp } from "@bufbuild/protobuf/wkt";
import { file_numinance_annotations_v1_annotations } from "../../../annotations/v1/annotations_pb";
import type { Message } from "@bufbuild/protobuf";

/**
 * Describes the file numinance/ports/scm/v1/scm.proto.
 */
export const file_numinance_ports_scm_v1_scm: GenFile = /*@__PURE__*/
  fileDesc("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MC4wImMKGVVwZGF0ZVB1bGxSZXF1ZXN0UmVzcG9uc2USRgoMcHVsbF9yZXF1ZXN0GAEgASgLMiMubnVtaW5hbmNlLnBvcnRzLnNjbS52MS5QdWxsUmVxdWVzdEILkrUYBwoFMS4wLjAieAobQ29tbWVudE9uUHVsbFJlcXVlc3RSZXF1ZXN0EiEKCnJlcG9zaXRvcnkYASABKAlCDZK1GAkKBTEuMC4wMAESGwoGbnVtYmVyGAIgASgEQguStRgHCgUxLjAuMBIZCgRib2R5GAMgASgJQguStRgHCgUxLjAuMCI/ChxDb21tZW50T25QdWxsUmVxdWVzdFJlc3BvbnNlEh8KCmNvbW1lbnRfaWQYASABKAlCC5K1GAcKBTEuMC4wIl0KG0dldFB1bGxSZXF1ZXN0U3RhdHVzUmVxdWVzdBIhCgpyZXBvc2l0b3J5GAEgASgJQg2StRgJCgUxLjAuMDABEhsKBm51bWJlchgCIAEoBEILkrUYBwoFMS4wLjAizgIKCENoZWNrUnVuEhkKBG5hbWUYASABKAlCC5K1GAcKBTEuMC4wEkgKCmNvbmNsdXNpb24YAiABKA4yJy5udW1pbmFuY2UucG9ydHMuc2NtLnYxLkNoZWNrQ29uY2x1c2lvbkILkrUYBwoFMS4wLjASIQoMY2hlY2tfcnVuX2lkGAMgASgJQguStRgHCgUxLjMuMBI7CgpzdGFydGVkX2F0GAQgASgLMhouZ29vZ2xlLnByb3RvYnVmLlRpbWVzdGFtcEILkrUYBwoFMS4zLjASPQoMY29tcGxldGVkX2F0GAUgASgLMhouZ29vZ2xlLnByb3RvYnVmLlRpbWVzdGFtcEILkrUYBwoFMS4zLjASHAoHc3VtbWFyeRgGIAEoCUILkrUYBwoFMS4zLjASIAoLZGV0YWlsc191cmwYByABKAlCC5K1GAcKBTEuMy4wItsCChxHZXRQdWxsUmVxdWVzdFN0YXR1c1Jlc3BvbnNlEkYKDHB1bGxfcmVxdWVzdBgBIAEoCzIjLm51bWluYW5jZS5wb3J0cy5zY20udjEuUHVsbFJlcXVlc3RCC5K1GAcKBTEuMC4wEkcKDG1lcmdlYWJpbGl0eRgCIAEoDjIkLm51bWluYW5jZS5wb3J0cy5zY20udjEuTWVyZ2VhYmlsaXR5QguStRgHCgUxLjAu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dG9yeRgBIAEoCUINkrUYCQoFMS4zLjAwARIbCgZudW1iZXIYAiABKARCC5K1GAcKBTEuMy4wEh4KCXBhZ2Vfc2l6ZRgDIAEoDUILkrUYBwoFMS4zLjASHwoKcGFnZV90b2tlbhgEIAEoCUILkrUYBwoFMS4zLjAilgEKC0NoYW5nZWRGaWxlEhkKBHBhdGgYASABKAlCC5K1GAcKBTEuMy4wEkgKC2NoYW5nZV9raW5kGAIgASgOMiYubnVtaW5hbmNlLnBvcnRzLnNjbS52MS5GaWxlQ2hhbmdlS2luZEILkrUYBwoFMS4zLjASIgoNcHJldmlvdXNfcGF0aBgDIAEoCUILkrUYBwoFMS4zLjAipQEKGExpc3RDaGFuZ2VkRmlsZXNSZXNwb25zZRI/CgVmaWxlcxgBIAMoCzIjLm51bWluYW5jZS5wb3J0cy5zY20udjEuQ2hhbmdlZEZpbGVCC5K1GAcKBTEuMy4wEiIKDWhlYWRfcmV2aXNpb24YAiABKAlCC5K1GAcKBTEuMy4wEiQKD25leHRfcGFnZV90b2tlbhgDIAEoCUILkrUYBwoFMS4zLjAqkQEKEFB1bGxSZXF1ZXN0U3RhdGUSIgoeUFVMTF9SRVFVRVNUX1NUQVRFX1VOU1BFQ0lGSUVEEAASGwoXUFVMTF9SRVFVRVNUX1NUQVRFX09QRU4QARIdChlQVUxMX1JFUVVFU1RfU1RBVEVfQ0xPU0VEEAISHQoZUFVMTF9SRVFVRVNUX1NUQVRFX01FUkdFRBADKoABCgxNZXJnZWFiaWxpdHkSHAoYTUVSR0VBQklMSVRZX1VOU1BFQ0lGSUVEEAASGgoWTUVSR0VBQklMSVRZX01FUkdFQUJMRRABEhwKGE1FUkdFQUJJTElUWV9DT05GTElDVElORxACEhgKFE1FUkdFQUJJTElUWV9VTktOT1dOEAMqewoSVXBkYXRlQnJhbmNoTWV0aG9kEiQKIFVQREFURV9CUkFOQ0hfTUVUSE9EX1VOU1BFQ0lGSUVEEAASHgoaVVBEQVRFX0JSQU5DSF9NRVRIT0RfTUVSR0UQARIfChtVUERBVEVfQlJBTkNIX01FVEhPRF9SRUJBU0UQAiqiAQoLUmV2aWV3U3RhdGUSHAoYUkVWSUVXX1NUQVRFX1VOU1BFQ0lGSUVEEAASGQoVUkVWSUVXX1NUQVRFX0FQUFJPVkVEEAESIgoeUkVWSUVXX1NUQVRFX0NIQU5HRVNfUkVRVUVTVEVEEAISGgoWUkVWSUVXX1NUQVRFX0NPTU1FTlRFRBADEhoKFlJFVklFV19TVEFURV9ESVNNSVNTRUQQBCpdCgxSZXZpZXdlcktpbmQSHQoZUkVWSUVXRVJfS0lORF9VTlNQRUNJRklFRBAAEhcKE1JFVklFV0VSX0tJTkRfSFVNQU4QARIVChFSRVZJRVdFUl9LSU5EX0JPVBACKsYBCg5GaWxlQ2hhbmdlS2luZBIgChxGSUxFX0NIQU5HRV9LSU5EX1VOU1BFQ0lGSUVEEAASGgoWRklMRV9DSEFOR0VfS0lORF9BRERFRBABEh0KGUZJTEVfQ0hBTkdFX0tJTkRfTU9ESUZJRUQQAhIcChhGSUxFX0NIQU5HRV9LSU5EX1JFTU9WRUQQAxIcChhGSUxFX0NIQU5HRV9LSU5EX1JFTkFNRUQQBBIbChdGSUxFX0NIQU5HRV9LSU5EX0NPUElFRBAFKqsBCg9DaGVja0NvbmNsdXNpb24SIAocQ0hFQ0tfQ09OQ0xVU0lPTl9VTlNQRUNJRklFRBAAEhwKGENIRUNLX0NPTkNMVVNJT05fUEVORElORxABEhwKGENIRUNLX0NPTkNMVVNJT05fU1VDQ0VTUxACEhwKGENIRUNLX0NPTkNMVVNJT05fRkFJTFVSRRADEhwKGENIRUNLX0NPTkNMVVNJT05fTkVVVFJBTBAEMvgfCgpTY21TZXJ2aWNlEsgBCg1HZXRSZXBvc2l0b3J5EiwubnVtaW5hbmNlLnBvcnRzLnNjbS52MS5HZXRSZXBvc2l0b3J5UmVxdWVzdBotLm51bWluYW5jZS5wb3J0cy5zY20udjEuR2V0UmVwb3NpdG9yeVJlc3BvbnNlIlqKtRhWCAEQARgBQgUxLjAuMEpHUmV0dXJucyB0aGUgZGVmYXVsdCBicmFuY2ggb2YgYSByZXBvc2l0b3J5IGFuZCB0aGUgY29tbWl0IGl0IHBvaW50cyB0by4SrAEKB0dldFRyZWUSJi5udW1pbmFuY2UucG9ydHMuc2NtLnYxLkdldFRyZWVSZXF1ZXN0GicubnVtaW5hbmNlLnBvcnRzLnNjbS52MS5HZXRUcmVlUmVzcG9uc2UiUIq1GEwIARABGAFCBTEuMC4wSj1MaXN0cyB0aGUgZW50cmllcyBvZiBhIGRpcmVjdG9yeSBvZiBhIHJlcG9zaXRvcnkgYXQgYSBjb21taXQuEqsBCgdHZXRGaWxlEiYubnVtaW5hbmNlLnBvcnRzLnNjbS52MS5HZXRGaWxlUmVxdWVzdBonLm51bWluYW5jZS5wb3J0cy5zY20udjEuR2V0RmlsZVJlc3BvbnNlIk+KtRhLCAEQARgBQgUxLjAuMEo8UmV0dXJucyB0aGUgY29udGVudCBvZiBvbmUgZmlsZSBvZiBhIHJlcG9zaXRvcnkgYXQgYSBjb21taXQuEqEBCgxMaXN0QnJhbmNoZXMSKy5udW1pbmFuY2UucG9ydHMuc2NtLnYxLkxpc3RCcmFuY2hlc1JlcXVlc3QaLC5udW1pbmFuY2UucG9ydHMuc2NtLnYxLkxpc3RCcmFuY2hlc1Jlc3BvbnNlIjaKtRgyCAEQARgBQgUxLjAuMEojTGlzdHMgdGhlIGJyYW5jaGVzIG9mIGEgcmVwb3NpdG9yeS4SsQEKDENyZWF0ZUJyYW5jaBIrLm51bWluYW5jZS5wb3J0cy5zY20udjEuQ3JlYXRlQnJhbmNoUmVxdWVzdBosLm51bWluYW5jZS5wb3J0cy5zY20udjEuQ3JlYXRlQnJhbmNoUmVzcG9uc2UiRoq1GEIIAhABGAFCBTEuMC4wSjNDcmVhdGVzIGEgYnJhbmNoIG9mIGEgcmVwb3NpdG9yeSBhdCBhIGdpdmVuIGNvbW1pdC4SzQEKE0dldEJyYW5jaFByb3RlY3Rpb24SMi5udW1pbmFuY2UucG9ydHMuc2NtLnYxLkdldEJyYW5jaFByb3RlY3Rpb25SZXF1ZXN0GjMubnVtaW5hbmNlLnBvcnRzLnNjbS52MS5HZXRCcmFuY2hQcm90ZWN0aW9uUmVzcG9uc2UiTYq1GEkIARABGAFCBTEuMC4wSjpSZXBvcnRzIHRoZSBicmFuY2ggcHJvdGVjdGlvbiBvZiBhIGJyYW5jaCBvZiBhIHJlcG9zaXRvcnkuEuQBCg9PcGVuUHVsbFJlcXVlc3QSLi5udW1pbmFuY2UucG9ydHMuc2NtLnYxLk9wZW5QdWxsUmVxdWVzdFJlcXVlc3QaLy5udW1pbmFuY2UucG9ydHMuc2NtLnYxLk9wZW5QdWxsUmVxdWVzdFJlc3BvbnNlInCKtRhsCAMQARgBIAEqHFNjbVNlcnZpY2UuVXBkYXRlUHVsbFJlcXVlc3QyBnByLXJlZkIFMS4wLjBKNU9wZW5zIGEgcHVsbCByZXF1ZXN0IGZvciBhIHZlcmlmaWVkIGNhbmRpZGF0ZSBicmFuY2guEsUBChFVcGRhdGVQdWxsUmVxdWVzdBIwLm51bWluYW5jZS5wb3J0cy5zY20udjEuVXBkYXRlUHVsbFJlcXVlc3RSZXF1ZXN0GjEubnVtaW5hbmNlLnBvcnRzLnNjbS52MS5VcGRhdGVQdWxsUmVxdWVzdFJlc3BvbnNlIkuKtRhHCAIQARgBQgUxLjAuMEo4RWRpdHMgdGhlIHRpdGxlIG9yIGJvZHkgb2YgYSBwdWxsIHJlcXVlc3QsIG9yIGNsb3NlcyBpdC4SuQEKFENvbW1lbnRPblB1bGxSZXF1ZXN0EjMubnVtaW5hbmNlLnBvcnRzLnNjbS52MS5Db21tZW50T25QdWxsUmVxdWVzdFJlcXVlc3QaNC5udW1pbmFuY2UucG9ydHMuc2NtLnYxLkNvbW1lbnRPblB1bGxSZXF1ZXN0UmVzcG9uc2UiNoq1GDIIAhABGAFCBTEuMC4wSiNBZGRzIG9uZSBjb21tZW50IHRvIGEgcHVsbCByZXF1ZXN0LhLOAQoUR2V0UHVsbFJlcXVlc3RTdGF0dXMSMy5udW1pbmFuY2UucG9ydHMuc2NtLnYxLkdldFB1bGxSZXF1ZXN0U3RhdHVzUmVxdWVzdBo0Lm51bWluYW5jZS5wb3J0cy5zY20udjEuR2V0UHVsbFJlcXVlc3RTdGF0dXNSZXNwb25zZSJLirUYRwgBEAEYAUIFMS4wLjBKOFJldHVybnMgdGhlIHN0YXRlLCBjaGVja3MgYW5kIHJldmlld3Mgb2YgYSBwdWxsIHJlcXVlc3QuEuEBChBNZXJnZVB1bGxSZXF1ZXN0Ei8ubnVtaW5hbmNlLnBvcnRzLnNjbS52MS5NZXJnZVB1bGxSZXF1ZXN0UmVxdWVzdBowLm51bWluYW5jZS5wb3J0cy5zY20udjEuTWVyZ2VQdWxsUmVxdWVzdFJlc3BvbnNlImqKtRhmCAUQARgBIAEqH1NjbVNlcnZpY2UuQ29tbWVudE9uUHVsbFJlcXVlc3RCBTEuMC4wSjRNZXJnZXMgYSB2ZXJpZmllZCBwdWxsIHJlcXVlc3QgaW50byBpdHMgYmFzZSBicmFuY2guErUBCgpTZWFyY2hDb2RlEikubnVtaW5hbmNlLnBvcnRzLnNjbS52MS5TZWFyY2hDb2RlUmVxdWVzdBoqLm51bWluYW5jZS5wb3J0cy5zY20udjEuU2VhcmNoQ29kZVJlc3BvbnNlIlCKtRhMCAEQARgBQgUxLjAuMEo9U2VhcmNoZXMgdGhlIGNvZGUgb2YgYSByZXBvc2l0b3J5IGFuZCByZXR1cm5zIG1hdGNoaW5nIHBhdGhzLhLRAQoSTWFya1JlYWR5Rm9yUmV2aWV3EjEubnVtaW5hbmNlLnBvcnRzLnNjbS52MS5NYXJrUmVhZHlGb3JSZXZpZXdSZXF1ZXN0GjIubnVtaW5hbmNlLnBvcnRzLnNjbS52MS5NYXJrUmVhZHlGb3JSZXZpZXdSZXNwb25zZSJUirUYUAgDEAEYASABQgUxLjMuMEo/TWFya3MgYSBkcmFmdCBwdWxsIHJlcXVlc3QgcmVhZHkgZm9yIHJldmlldyBhdCBhIHZlcmlmaWVkIGhlYWQuEtUBChJMaXN0UmV2aWV3Q29tbWVudHMSMS5udW1pbmFuY2UucG9ydHMuc2NtLnYxLkxpc3RSZXZpZXdDb21tZW50c1JlcXVlc3QaMi5udW1pbmFuY2UucG9ydHMuc2NtLnYxLkxpc3RSZXZpZXdDb21tZW50c1Jlc3BvbnNlIliKtRhUCAEQARgBQgUxLjMuMEpFTGlzdHMgdGhlIHJldmlldyBjb21tZW50cyBvZiBhIHB1bGwgcmVxdWVzdCwgb3B0aW9uYWxseSBzaW5jZSBhIHRpbWUuEtQBChRSZXBseVRvUmV2aWV3Q29tbWVudBIzLm51bWluYW5jZS5wb3J0cy5zY20udjEuUmVwbHlUb1Jldmlld0NvbW1lbnRSZXF1ZXN0GjQubnVtaW5hbmNlLnBvcnRzLnNjbS52MS5SZXBseVRvUmV2aWV3Q29tbWVudFJlc3BvbnNlIlGKtRhNCAIQARgBQgUxLjMuMEo+UmVwbGllcyBpbiB0aGUgdGhyZWFkIG9mIG9uZSByZXZpZXcgY29tbWVudCBvZiBhIHB1bGwgcmVxdWVzdC4StAEKDUxpc3RDaGVja1J1bnMSLC5udW1pbmFuY2UucG9ydHMuc2NtLnYxLkxpc3RDaGVja1J1bnNSZXF1ZXN0Gi0ubnVtaW5hbmNlLnBvcnRzLnNjbS52MS5MaXN0Q2hlY2tSdW5zUmVzcG9uc2UiRoq1GEIIARABGAFCBTEuMy4wSjNMaXN0cyB0aGUgY2hlY2sgcnVucyBvZiBvbmUgY29tbWl0IG9mIGEgcmVwb3NpdG9yeS4S3wEKD0dldE1lcmdlYWJpbGl0eRIuLm51bWluYW5jZS5wb3J0cy5zY20udjEuR2V0TWVyZ2VhYmlsaXR5UmVxdWVzdBovLm51bWluYW5jZS5wb3J0cy5zY20udjEuR2V0TWVyZ2VhYmlsaXR5UmVzcG9uc2Uia4q1GGcIARABGAFCBTEuMy4wSlhSZXBvcnRzIHdoZXRoZXIgYSBwdWxsIHJlcXVlc3QgY2FuIGJlIG1lcmdlZCBhbmQgd2hldGhlciBpdCBpcyB1cCB0byBkYXRlIHdpdGggaXRzIGJhc2UuEtwBCgxVcGRhdGVCcmFuY2gSKy5udW1pbmFuY2UucG9ydHMuc2NtLnYxLlVwZGF0ZUJyYW5jaFJlcXVlc3QaLC5udW1pbmFuY2UucG9ydHMuc2NtLnYxLlVwZGF0ZUJyYW5jaFJlc3BvbnNlInGKtRhtCAMQARgBQgUxLjMuMEpeVXBkYXRlcyB0aGUgaGVhZCBicmFuY2ggb2YgYSBwdWxsIHJlcXVlc3Qgd2l0aCBpdHMgYmFzZSBieSBtZXJnZSBvciByZWJhc2UgYXQgYSB2ZXJpZmllZCBoZWFkLhLUAQoLTGlzdFJldmlld3MSKi5udW1pbmFuY2UucG9ydHMuc2NtLnYxLkxpc3RSZXZpZXdzUmVxdWVzdBorLm51bWluYW5jZS5wb3J0cy5zY20udjEuTGlzdFJldmlld3NSZXNwb25zZSJsirUYaAgBEAEYAUIFMS4zLjBKWUxpc3RzIHRoZSBzdWJtaXR0ZWQgcmV2aWV3cyBvZiBhIHB1bGwgcmVxdWVzdDogcmV2aWV3ZXIsIHN0YXRlLCByZXZpZXdlZCBjb21taXQgYW5kIHRpbWUuEu8BChBMaXN0Q2hhbmdlZEZpbGVzEi8ubnVtaW5hbmNlLnBvcnRzLnNjbS52MS5MaXN0Q2hhbmdlZEZpbGVzUmVxdWVzdBowLm51bWluYW5jZS5wb3J0cy5zY20udjEuTGlzdENoYW5nZWRGaWxlc1Jlc3BvbnNlIniKtRh0CAEQARgBQgUxLjMuMEplTGlzdHMgdGhlIHBhdGhzIGEgcHVsbCByZXF1ZXN0IGNoYW5nZXMsIHdpdGggdGhlIGNoYW5nZSBraW5kIGFuZCB0aGUgaGVhZCBjb21taXQgdGhlIGxpc3QgYXBwbGllcyB0by5C7gEKGmNvbS5udW1pbmFuY2UucG9ydHMuc2NtLnYxQghTY21Qcm90b1ABWktnaXRodWIuY29tL251bWluYW5jZS9udW1pbmFuY2Utc3BlYy9zZGsvZ28vZ2VuL251bWluYW5jZS9wb3J0cy9zY20vdjE7c2NtdjGiAgNOUFOqAhZOdW1pbmFuY2UuUG9ydHMuU2NtLlYxygIWTnVtaW5hbmNlXFBvcnRzXFNjbVxWMeICIk51bWluYW5jZVxQb3J0c1xTY21cVjFcR1BCTWV0YWRhdGHqAhlOdW1pbmFuY2U6OlBvcnRzOjpTY206OlYxYgZwcm90bzM", [file_google_protobuf_timestamp, file_numinance_annotations_v1_annotations]);

/**
 * GetRepositoryRequest names the repository.
 *
 * @generated from message numinance.ports.scm.v1.GetRepositoryRequest
 */
export type GetRepositoryRequest = Message<"numinance.ports.scm.v1.GetRepositoryRequest"> & {
  /**
   * Required: the repository's full name, in the grammar of the file comment (Formats). Marked as the resource of the call.
   *
   * @generated from field: string repository = 1;
   */
  repository: string;
};

/**
 * Describes the message numinance.ports.scm.v1.GetRepositoryRequest.
 * Use `create(GetRepositoryRequestSchema)` to create a new message.
 */
export const GetRepositoryRequestSchema: GenMessage<GetRepositoryRequest> = /*@__PURE__*/
  messageDesc(file_numinance_ports_scm_v1_scm, 0);

/**
 * GetRepositoryResponse is the host's answer; every field is a claim.
 *
 * @generated from message numinance.ports.scm.v1.GetRepositoryResponse
 */
export type GetRepositoryResponse = Message<"numinance.ports.scm.v1.GetRepositoryResponse"> & {
  /**
   * The repository's default branch name.
   *
   * @generated from field: string default_branch = 1;
   */
  defaultBranch: string;

  /**
   * The full commit id the default branch points to at the time of the call.
   *
   * @generated from field: string default_branch_head = 2;
   */
  defaultBranchHead: string;

  /**
   * True when the repository is private to its organisation.
   *
   * @generated from field: bool private = 3;
   */
  private: boolean;

  /**
   * True when the host has archived the repository (read-only).
   *
   * @generated from field: bool archived = 4;
   */
  archived: boolean;
};

/**
 * Describes the message numinance.ports.scm.v1.GetRepositoryResponse.
 * Use `create(GetRepositoryResponseSchema)` to create a new message.
 */
export const GetRepositoryResponseSchema: GenMessage<GetRepositoryResponse> = /*@__PURE__*/
  messageDesc(file_numinance_ports_scm_v1_scm, 1);

/**
 * GetTreeRequest names a directory at a revision.
 *
 * @generated from message numinance.ports.scm.v1.GetTreeRequest
 */
export type GetTreeRequest = Message<"numinance.ports.scm.v1.GetTreeRequest"> & {
  /**
   * Required, as in GetRepositoryRequest. Marked as the resource of the call.
   *
   * @generated from field: string repository = 1;
   */
  repository: string;

  /**
   * Required: a full commit id.
   *
   * @generated from field: string revision = 2;
   */
  revision: string;

  /**
   * The directory, in the path grammar; empty for the repository root.
   *
   * @generated from field: string path = 3;
   */
  path: string;

  /**
   * True to list the whole subtree.
   *
   * @generated from field: bool recursive = 4;
   */
  recursive: boolean;

  /**
   * Required, 1 to 1024: the most entries to return.
   *
   * @generated from field: uint32 max_entries = 5;
   */
  maxEntries: number;
};

/**
 * Describes the message numinance.ports.scm.v1.GetTreeRequest.
 * Use `create(GetTreeRequestSchema)` to create a new message.
 */
export const GetTreeRequestSchema: GenMessage<GetTreeRequest> = /*@__PURE__*/
  messageDesc(file_numinance_ports_scm_v1_scm, 2);

/**
 * TreeEntry is one entry of a tree.
 *
 * @generated from message numinance.ports.scm.v1.TreeEntry
 */
export type TreeEntry = Message<"numinance.ports.scm.v1.TreeEntry"> & {
  /**
   * The path from the repository root, in the path grammar.
   *
   * @generated from field: string path = 1;
   */
  path: string;

  /**
   * True when the entry is a directory.
   *
   * @generated from field: bool directory = 2;
   */
  directory: boolean;

  /**
   * The object id of the entry on the host: 40 or 64 lowercase hexadecimal characters.
   *
   * @generated from field: string object_id = 3;
   */
  objectId: string;

  /**
   * Size in bytes of a file; 0 for a directory.
   *
   * @generated from field: uint64 size = 4;
   */
  size: bigint;
};

/**
 * Describes the message numinance.ports.scm.v1.TreeEntry.
 * Use `create(TreeEntrySchema)` to create a new message.
 */
export const TreeEntrySchema: GenMessage<TreeEntry> = /*@__PURE__*/
  messageDesc(file_numinance_ports_scm_v1_scm, 3);

/**
 * GetTreeResponse lists a tree.
 *
 * @generated from message numinance.ports.scm.v1.GetTreeResponse
 */
export type GetTreeResponse = Message<"numinance.ports.scm.v1.GetTreeResponse"> & {
  /**
   * At most max_entries entries, ordered by path.
   *
   * @generated from field: repeated numinance.ports.scm.v1.TreeEntry entries = 1;
   */
  entries: TreeEntry[];

  /**
   * True when the host holds more entries than were returned.
   *
   * @generated from field: bool truncated = 2;
   */
  truncated: boolean;
};

/**
 * Describes the message numinance.ports.scm.v1.GetTreeResponse.
 * Use `create(GetTreeResponseSchema)` to create a new message.
 */
export const GetTreeResponseSchema: GenMessage<GetTreeResponse> = /*@__PURE__*/
  messageDesc(file_numinance_ports_scm_v1_scm, 4);

/**
 * GetFileRequest names a file at a revision.
 *
 * @generated from message numinance.ports.scm.v1.GetFileRequest
 */
export type GetFileRequest = Message<"numinance.ports.scm.v1.GetFileRequest"> & {
  /**
   * Required, as in GetRepositoryRequest. Marked as the resource of the call.
   *
   * @generated from field: string repository = 1;
   */
  repository: string;

  /**
   * Required: a full commit id.
   *
   * @generated from field: string revision = 2;
   */
  revision: string;

  /**
   * Required: the file, in the path grammar.
   *
   * @generated from field: string path = 3;
   */
  path: string;

  /**
   * Required, 1 to 262144: the most content bytes to return.
   *
   * @generated from field: uint32 max_bytes = 4;
   */
  maxBytes: number;
};

/**
 * Describes the message numinance.ports.scm.v1.GetFileRequest.
 * Use `create(GetFileRequestSchema)` to create a new message.
 */
export const GetFileRequestSchema: GenMessage<GetFileRequest> = /*@__PURE__*/
  messageDesc(file_numinance_ports_scm_v1_scm, 5);

/**
 * GetFileResponse is a file's head.
 *
 * @generated from message numinance.ports.scm.v1.GetFileResponse
 */
export type GetFileResponse = Message<"numinance.ports.scm.v1.GetFileResponse"> & {
  /**
   * The object id of the file on the host.
   *
   * @generated from field: string object_id = 1;
   */
  objectId: string;

  /**
   * The size in bytes of the whole file.
   *
   * @generated from field: uint64 size = 2;
   */
  size: bigint;

  /**
   * The first min(size, max_bytes) bytes; untrusted.
   *
   * @generated from field: bytes content = 3;
   */
  content: Uint8Array;

  /**
   * True when size is above max_bytes.
   *
   * @generated from field: bool truncated = 4;
   */
  truncated: boolean;
};

/**
 * Describes the message numinance.ports.scm.v1.GetFileResponse.
 * Use `create(GetFileResponseSchema)` to create a new message.
 */
export const GetFileResponseSchema: GenMessage<GetFileResponse> = /*@__PURE__*/
  messageDesc(file_numinance_ports_scm_v1_scm, 6);

/**
 * ListBranchesRequest asks for one page of branches.
 *
 * @generated from message numinance.ports.scm.v1.ListBranchesRequest
 */
export type ListBranchesRequest = Message<"numinance.ports.scm.v1.ListBranchesRequest"> & {
  /**
   * Required, as in GetRepositoryRequest. Marked as the resource of the call.
   *
   * @generated from field: string repository = 1;
   */
  repository: string;

  /**
   * Required, 1 to 256: the most branches to return.
   *
   * @generated from field: uint32 page_size = 2;
   */
  pageSize: number;

  /**
   * The token a previous answer returned, at most 1024 printable bytes; empty for the first page.
   *
   * @generated from field: string page_token = 3;
   */
  pageToken: string;
};

/**
 * Describes the message numinance.ports.scm.v1.ListBranchesRequest.
 * Use `create(ListBranchesRequestSchema)` to create a new message.
 */
export const ListBranchesRequestSchema: GenMessage<ListBranchesRequest> = /*@__PURE__*/
  messageDesc(file_numinance_ports_scm_v1_scm, 7);

/**
 * Branch is a branch and the commit it points to.
 *
 * @generated from message numinance.ports.scm.v1.Branch
 */
export type Branch = Message<"numinance.ports.scm.v1.Branch"> & {
  /**
   * The branch name, in the branch grammar.
   *
   * @generated from field: string name = 1;
   */
  name: string;

  /**
   * The full commit id the branch points to.
   *
   * @generated from field: string head_revision = 2;
   */
  headRevision: string;
};

/**
 * Describes the message numinance.ports.scm.v1.Branch.
 * Use `create(BranchSchema)` to create a new message.
 */
export const BranchSchema: GenMessage<Branch> = /*@__PURE__*/
  messageDesc(file_numinance_ports_scm_v1_scm, 8);

/**
 * ListBranchesResponse is one page of branches.
 *
 * @generated from message numinance.ports.scm.v1.ListBranchesResponse
 */
export type ListBranchesResponse = Message<"numinance.ports.scm.v1.ListBranchesResponse"> & {
  /**
   * At most page_size branches.
   *
   * @generated from field: repeated numinance.ports.scm.v1.Branch branches = 1;
   */
  branches: Branch[];

  /**
   * The token of the next page; empty at the last page. Opaque and untrusted.
   *
   * @generated from field: string next_page_token = 2;
   */
  nextPageToken: string;
};

/**
 * Describes the message numinance.ports.scm.v1.ListBranchesResponse.
 * Use `create(ListBranchesResponseSchema)` to create a new message.
 */
export const ListBranchesResponseSchema: GenMessage<ListBranchesResponse> = /*@__PURE__*/
  messageDesc(file_numinance_ports_scm_v1_scm, 9);

/**
 * CreateBranchRequest names the branch and its start.
 *
 * @generated from message numinance.ports.scm.v1.CreateBranchRequest
 */
export type CreateBranchRequest = Message<"numinance.ports.scm.v1.CreateBranchRequest"> & {
  /**
   * Required, as in GetRepositoryRequest. Marked as the resource of the call.
   *
   * @generated from field: string repository = 1;
   */
  repository: string;

  /**
   * Required: the new branch's name.
   *
   * @generated from field: string name = 2;
   */
  name: string;

  /**
   * Required: the full commit id the branch starts at.
   *
   * @generated from field: string from_revision = 3;
   */
  fromRevision: string;
};

/**
 * Describes the message numinance.ports.scm.v1.CreateBranchRequest.
 * Use `create(CreateBranchRequestSchema)` to create a new message.
 */
export const CreateBranchRequestSchema: GenMessage<CreateBranchRequest> = /*@__PURE__*/
  messageDesc(file_numinance_ports_scm_v1_scm, 10);

/**
 * CreateBranchResponse is the created or existing branch.
 *
 * @generated from message numinance.ports.scm.v1.CreateBranchResponse
 */
export type CreateBranchResponse = Message<"numinance.ports.scm.v1.CreateBranchResponse"> & {
  /**
   * The branch as the host holds it after the call.
   *
   * @generated from field: numinance.ports.scm.v1.Branch branch = 1;
   */
  branch?: Branch | undefined;
};

/**
 * Describes the message numinance.ports.scm.v1.CreateBranchResponse.
 * Use `create(CreateBranchResponseSchema)` to create a new message.
 */
export const CreateBranchResponseSchema: GenMessage<CreateBranchResponse> = /*@__PURE__*/
  messageDesc(file_numinance_ports_scm_v1_scm, 11);

/**
 * GetBranchProtectionRequest names a branch.
 *
 * @generated from message numinance.ports.scm.v1.GetBranchProtectionRequest
 */
export type GetBranchProtectionRequest = Message<"numinance.ports.scm.v1.GetBranchProtectionRequest"> & {
  /**
   * Required, as in GetRepositoryRequest. Marked as the resource of the call.
   *
   * @generated from field: string repository = 1;
   */
  repository: string;

  /**
   * Required: the branch.
   *
   * @generated from field: string branch = 2;
   */
  branch: string;
};

/**
 * Describes the message numinance.ports.scm.v1.GetBranchProtectionRequest.
 * Use `create(GetBranchProtectionRequestSchema)` to create a new message.
 */
export const GetBranchProtectionRequestSchema: GenMessage<GetBranchProtectionRequest> = /*@__PURE__*/
  messageDesc(file_numinance_ports_scm_v1_scm, 12);

/**
 * GetBranchProtectionResponse is the protection in force on a branch; every field is the host's claim.
 *
 * @generated from message numinance.ports.scm.v1.GetBranchProtectionResponse
 */
export type GetBranchProtectionResponse = Message<"numinance.ports.scm.v1.GetBranchProtectionResponse"> & {
  /**
   * True when the host protects the branch at all.
   *
   * @generated from field: bool protected = 1;
   */
  protected: boolean;

  /**
   * The number of approving reviews the host requires before a merge; 0 when none.
   *
   * @generated from field: uint32 required_reviews = 2;
   */
  requiredReviews: number;

  /**
   * The names of the checks that must pass before a merge, at most 64, unique, each at most 256 bytes.
   *
   * @generated from field: repeated string required_checks = 3;
   */
  requiredChecks: string[];

  /**
   * True when the rules bind repository administrators as well.
   *
   * @generated from field: bool enforce_admins = 4;
   */
  enforceAdmins: boolean;

  /**
   * True when the host allows a force push to the branch.
   *
   * @generated from field: bool allow_force_push = 5;
   */
  allowForcePush: boolean;
};

/**
 * Describes the message numinance.ports.scm.v1.GetBranchProtectionResponse.
 * Use `create(GetBranchProtectionResponseSchema)` to create a new message.
 */
export const GetBranchProtectionResponseSchema: GenMessage<GetBranchProtectionResponse> = /*@__PURE__*/
  messageDesc(file_numinance_ports_scm_v1_scm, 13);

/**
 * OpenPullRequestRequest is one pull request to open.
 *
 * @generated from message numinance.ports.scm.v1.OpenPullRequestRequest
 */
export type OpenPullRequestRequest = Message<"numinance.ports.scm.v1.OpenPullRequestRequest"> & {
  /**
   * Required, as in GetRepositoryRequest. Marked as the resource of the call.
   *
   * @generated from field: string repository = 1;
   */
  repository: string;

  /**
   * Required: the branch that holds the candidate.
   *
   * @generated from field: string head_branch = 2;
   */
  headBranch: string;

  /**
   * Required: the full commit id of the candidate; head_branch must point at it.
   *
   * @generated from field: string head_revision = 3;
   */
  headRevision: string;

  /**
   * Required: the branch the pull request merges into.
   *
   * @generated from field: string base_branch = 4;
   */
  baseBranch: string;

  /**
   * Required: 1 to 256 printable bytes. Text the Engine composes from the Change; rendered as data on the host.
   *
   * @generated from field: string title = 5;
   */
  title: string;

  /**
   * At most 16384 bytes of printable characters, U+0009 and U+000A. The Engine composes it from references and labels any untrusted quotation; never an instruction.
   *
   * @generated from field: string body = 6;
   */
  body: string;

  /**
   * True to open the pull request as a draft, which the host does not offer for merge until MarkReadyForReview. A replay that finds an open pull request for the same head and base answers it as it is, draft or not.
   *
   * @generated from field: bool draft = 7;
   */
  draft: boolean;
};

/**
 * Describes the message numinance.ports.scm.v1.OpenPullRequestRequest.
 * Use `create(OpenPullRequestRequestSchema)` to create a new message.
 */
export const OpenPullRequestRequestSchema: GenMessage<OpenPullRequestRequest> = /*@__PURE__*/
  messageDesc(file_numinance_ports_scm_v1_scm, 14);

/**
 * PullRequest is a pull request as the host reports it.
 *
 * @generated from message numinance.ports.scm.v1.PullRequest
 */
export type PullRequest = Message<"numinance.ports.scm.v1.PullRequest"> & {
  /**
   * The host's number of the pull request, at least 1 and at most 2^53-1.
   *
   * @generated from field: uint64 number = 1;
   */
  number: bigint;

  /**
   * The pull request's state.
   *
   * @generated from field: numinance.ports.scm.v1.PullRequestState state = 2;
   */
  state: PullRequestState;

  /**
   * The branch that holds the candidate.
   *
   * @generated from field: string head_branch = 3;
   */
  headBranch: string;

  /**
   * The full commit id of the head now.
   *
   * @generated from field: string head_revision = 4;
   */
  headRevision: string;

  /**
   * The branch the pull request merges into.
   *
   * @generated from field: string base_branch = 5;
   */
  baseBranch: string;

  /**
   * The address of the pull request on the host: an absolute https URL of at most 1024 bytes, for people; untrusted, and never fetched by the Engine.
   *
   * @generated from field: string url = 6;
   */
  url: string;

  /**
   * True when the pull request is a draft.
   *
   * @generated from field: bool draft = 7;
   */
  draft: boolean;
};

/**
 * Describes the message numinance.ports.scm.v1.PullRequest.
 * Use `create(PullRequestSchema)` to create a new message.
 */
export const PullRequestSchema: GenMessage<PullRequest> = /*@__PURE__*/
  messageDesc(file_numinance_ports_scm_v1_scm, 15);

/**
 * OpenPullRequestResponse is the opened or found pull request.
 *
 * @generated from message numinance.ports.scm.v1.OpenPullRequestResponse
 */
export type OpenPullRequestResponse = Message<"numinance.ports.scm.v1.OpenPullRequestResponse"> & {
  /**
   * The pull request.
   *
   * @generated from field: numinance.ports.scm.v1.PullRequest pull_request = 1;
   */
  pullRequest?: PullRequest | undefined;

  /**
   * True when an open pull request for the same head and base already existed and nothing was opened.
   *
   * @generated from field: bool existing = 2;
   */
  existing: boolean;
};

/**
 * Describes the message numinance.ports.scm.v1.OpenPullRequestResponse.
 * Use `create(OpenPullRequestResponseSchema)` to create a new message.
 */
export const OpenPullRequestResponseSchema: GenMessage<OpenPullRequestResponse> = /*@__PURE__*/
  messageDesc(file_numinance_ports_scm_v1_scm, 16);

/**
 * UpdatePullRequestRequest names the fields to change.
 *
 * @generated from message numinance.ports.scm.v1.UpdatePullRequestRequest
 */
export type UpdatePullRequestRequest = Message<"numinance.ports.scm.v1.UpdatePullRequestRequest"> & {
  /**
   * Required, as in GetRepositoryRequest. Marked as the resource of the call.
   *
   * @generated from field: string repository = 1;
   */
  repository: string;

  /**
   * Required: the pull request's number.
   *
   * @generated from field: uint64 number = 2;
   */
  number: bigint;

  /**
   * The new title, 1 to 256 printable bytes; empty leaves it as it is.
   *
   * @generated from field: string title = 3;
   */
  title: string;

  /**
   * The new body, at most 16384 bytes; empty leaves it as it is.
   *
   * @generated from field: string body = 4;
   */
  body: string;

  /**
   * The new state: unspecified leaves it, CLOSED closes it; OPEN and MERGED are rejected.
   *
   * @generated from field: numinance.ports.scm.v1.PullRequestState state = 5;
   */
  state: PullRequestState;
};

/**
 * Describes the message numinance.ports.scm.v1.UpdatePullRequestRequest.
 * Use `create(UpdatePullRequestRequestSchema)` to create a new message.
 */
export const UpdatePullRequestRequestSchema: GenMessage<UpdatePullRequestRequest> = /*@__PURE__*/
  messageDesc(file_numinance_ports_scm_v1_scm, 17);

/**
 * UpdatePullRequestResponse is the pull request after the update.
 *
 * @generated from message numinance.ports.scm.v1.UpdatePullRequestResponse
 */
export type UpdatePullRequestResponse = Message<"numinance.ports.scm.v1.UpdatePullRequestResponse"> & {
  /**
   * The pull request.
   *
   * @generated from field: numinance.ports.scm.v1.PullRequest pull_request = 1;
   */
  pullRequest?: PullRequest | undefined;
};

/**
 * Describes the message numinance.ports.scm.v1.UpdatePullRequestResponse.
 * Use `create(UpdatePullRequestResponseSchema)` to create a new message.
 */
export const UpdatePullRequestResponseSchema: GenMessage<UpdatePullRequestResponse> = /*@__PURE__*/
  messageDesc(file_numinance_ports_scm_v1_scm, 18);

/**
 * CommentOnPullRequestRequest is one comment.
 *
 * @generated from message numinance.ports.scm.v1.CommentOnPullRequestRequest
 */
export type CommentOnPullRequestRequest = Message<"numinance.ports.scm.v1.CommentOnPullRequestRequest"> & {
  /**
   * Required, as in GetRepositoryRequest. Marked as the resource of the call.
   *
   * @generated from field: string repository = 1;
   */
  repository: string;

  /**
   * Required: the pull request's number.
   *
   * @generated from field: uint64 number = 2;
   */
  number: bigint;

  /**
   * Required: 1 to 16384 bytes of printable characters, U+0009 and U+000A.
   *
   * @generated from field: string body = 3;
   */
  body: string;
};

/**
 * Describes the message numinance.ports.scm.v1.CommentOnPullRequestRequest.
 * Use `create(CommentOnPullRequestRequestSchema)` to create a new message.
 */
export const CommentOnPullRequestRequestSchema: GenMessage<CommentOnPullRequestRequest> = /*@__PURE__*/
  messageDesc(file_numinance_ports_scm_v1_scm, 19);

/**
 * CommentOnPullRequestResponse names the comment.
 *
 * @generated from message numinance.ports.scm.v1.CommentOnPullRequestResponse
 */
export type CommentOnPullRequestResponse = Message<"numinance.ports.scm.v1.CommentOnPullRequestResponse"> & {
  /**
   * The host's id of the comment, at most 128 printable bytes; opaque.
   *
   * @generated from field: string comment_id = 1;
   */
  commentId: string;
};

/**
 * Describes the message numinance.ports.scm.v1.CommentOnPullRequestResponse.
 * Use `create(CommentOnPullRequestResponseSchema)` to create a new message.
 */
export const CommentOnPullRequestResponseSchema: GenMessage<CommentOnPullRequestResponse> = /*@__PURE__*/
  messageDesc(file_numinance_ports_scm_v1_scm, 20);

/**
 * GetPullRequestStatusRequest names a pull request.
 *
 * @generated from message numinance.ports.scm.v1.GetPullRequestStatusRequest
 */
export type GetPullRequestStatusRequest = Message<"numinance.ports.scm.v1.GetPullRequestStatusRequest"> & {
  /**
   * Required, as in GetRepositoryRequest. Marked as the resource of the call.
   *
   * @generated from field: string repository = 1;
   */
  repository: string;

  /**
   * Required: the pull request's number.
   *
   * @generated from field: uint64 number = 2;
   */
  number: bigint;
};

/**
 * Describes the message numinance.ports.scm.v1.GetPullRequestStatusRequest.
 * Use `create(GetPullRequestStatusRequestSchema)` to create a new message.
 */
export const GetPullRequestStatusRequestSchema: GenMessage<GetPullRequestStatusRequest> = /*@__PURE__*/
  messageDesc(file_numinance_ports_scm_v1_scm, 21);

/**
 * CheckRun is one status check on the head of a pull request.
 *
 * @generated from message numinance.ports.scm.v1.CheckRun
 */
export type CheckRun = Message<"numinance.ports.scm.v1.CheckRun"> & {
  /**
   * The check's name, 1 to 256 printable bytes; untrusted.
   *
   * @generated from field: string name = 1;
   */
  name: string;

  /**
   * The check's outcome.
   *
   * @generated from field: numinance.ports.scm.v1.CheckConclusion conclusion = 2;
   */
  conclusion: CheckConclusion;

  /**
   * The host's id of the check run, at most 128 printable bytes; opaque. Set by ListCheckRuns; may be empty in GetPullRequestStatus.
   *
   * @generated from field: string check_run_id = 3;
   */
  checkRunId: string;

  /**
   * When the check run started; unset when it has not.
   *
   * @generated from field: google.protobuf.Timestamp started_at = 4;
   */
  startedAt?: Timestamp | undefined;

  /**
   * When the check run completed; unset while it is pending.
   *
   * @generated from field: google.protobuf.Timestamp completed_at = 5;
   */
  completedAt?: Timestamp | undefined;

  /**
   * The check's own summary, at most 4096 bytes of printable characters, U+0009 and U+000A; untrusted. Set by ListCheckRuns only.
   *
   * @generated from field: string summary = 6;
   */
  summary: string;

  /**
   * The address of the check's details on the host: an absolute https URL of at most 1024 bytes, for people; untrusted, and never fetched by the Engine.
   *
   * @generated from field: string details_url = 7;
   */
  detailsUrl: string;
};

/**
 * Describes the message numinance.ports.scm.v1.CheckRun.
 * Use `create(CheckRunSchema)` to create a new message.
 */
export const CheckRunSchema: GenMessage<CheckRun> = /*@__PURE__*/
  messageDesc(file_numinance_ports_scm_v1_scm, 22);

/**
 * GetPullRequestStatusResponse is the state of a pull request; every field is the host's claim.
 *
 * @generated from message numinance.ports.scm.v1.GetPullRequestStatusResponse
 */
export type GetPullRequestStatusResponse = Message<"numinance.ports.scm.v1.GetPullRequestStatusResponse"> & {
  /**
   * The pull request as the host holds it now.
   *
   * @generated from field: numinance.ports.scm.v1.PullRequest pull_request = 1;
   */
  pullRequest?: PullRequest | undefined;

  /**
   * Whether the host can merge it.
   *
   * @generated from field: numinance.ports.scm.v1.Mergeability mergeability = 2;
   */
  mergeability: Mergeability;

  /**
   * The checks of the head, at most 256, unique by name.
   *
   * @generated from field: repeated numinance.ports.scm.v1.CheckRun checks = 3;
   */
  checks: CheckRun[];

  /**
   * The number of distinct reviewers whose latest review approves the head.
   *
   * @generated from field: uint32 approvals = 4;
   */
  approvals: number;

  /**
   * True when a reviewer's latest review requests changes.
   *
   * @generated from field: bool changes_requested = 5;
   */
  changesRequested: boolean;

  /**
   * The merge commit's full id when state is MERGED; empty otherwise.
   *
   * @generated from field: string merge_revision = 6;
   */
  mergeRevision: string;
};

/**
 * Describes the message numinance.ports.scm.v1.GetPullRequestStatusResponse.
 * Use `create(GetPullRequestStatusResponseSchema)` to create a new message.
 */
export const GetPullRequestStatusResponseSchema: GenMessage<GetPullRequestStatusResponse> = /*@__PURE__*/
  messageDesc(file_numinance_ports_scm_v1_scm, 23);

/**
 * MergePullRequestRequest is one merge.
 *
 * @generated from message numinance.ports.scm.v1.MergePullRequestRequest
 */
export type MergePullRequestRequest = Message<"numinance.ports.scm.v1.MergePullRequestRequest"> & {
  /**
   * Required, as in GetRepositoryRequest. Marked as the resource of the call.
   *
   * @generated from field: string repository = 1;
   */
  repository: string;

  /**
   * Required: the pull request's number.
   *
   * @generated from field: uint64 number = 2;
   */
  number: bigint;

  /**
   * Required: the full commit id of the head the caller verified; a moved head is FAILED_PRECONDITION.
   *
   * @generated from field: string expected_head_revision = 3;
   */
  expectedHeadRevision: string;

  /**
   * Required: the branch the pull request was opened into; a pull request that now merges into another branch is FAILED_PRECONDITION, so the merge is into the base whose protection was read.
   *
   * @generated from field: string expected_base_branch = 4;
   */
  expectedBaseBranch: string;
};

/**
 * Describes the message numinance.ports.scm.v1.MergePullRequestRequest.
 * Use `create(MergePullRequestRequestSchema)` to create a new message.
 */
export const MergePullRequestRequestSchema: GenMessage<MergePullRequestRequest> = /*@__PURE__*/
  messageDesc(file_numinance_ports_scm_v1_scm, 24);

/**
 * MergePullRequestResponse is the merge outcome.
 *
 * @generated from message numinance.ports.scm.v1.MergePullRequestResponse
 */
export type MergePullRequestResponse = Message<"numinance.ports.scm.v1.MergePullRequestResponse"> & {
  /**
   * The full commit id of the merge on the base branch; empty for a dry run.
   *
   * @generated from field: string merge_revision = 1;
   */
  mergeRevision: string;

  /**
   * True when the pull request was already merged by an earlier call and nothing was merged now.
   *
   * @generated from field: bool already_merged = 2;
   */
  alreadyMerged: boolean;

  /**
   * The time the host merged it; unset for a dry run.
   *
   * @generated from field: google.protobuf.Timestamp merged_at = 3;
   */
  mergedAt?: Timestamp | undefined;

  /**
   * The full commit id of the head the merge was of; equal to expected_head_revision, and empty for a dry run. The caller compares it: a merge already done at another head is not the release of the verified candidate.
   *
   * @generated from field: string head_revision = 4;
   */
  headRevision: string;
};

/**
 * Describes the message numinance.ports.scm.v1.MergePullRequestResponse.
 * Use `create(MergePullRequestResponseSchema)` to create a new message.
 */
export const MergePullRequestResponseSchema: GenMessage<MergePullRequestResponse> = /*@__PURE__*/
  messageDesc(file_numinance_ports_scm_v1_scm, 25);

/**
 * SearchCodeRequest is one search.
 *
 * @generated from message numinance.ports.scm.v1.SearchCodeRequest
 */
export type SearchCodeRequest = Message<"numinance.ports.scm.v1.SearchCodeRequest"> & {
  /**
   * Required, as in GetRepositoryRequest. Marked as the resource of the call.
   *
   * @generated from field: string repository = 1;
   */
  repository: string;

  /**
   * Required: the search text, 1 to 256 printable bytes.
   *
   * @generated from field: string query = 2;
   */
  query: string;

  /**
   * Required, 1 to 100: the most paths to return.
   *
   * @generated from field: uint32 max_results = 3;
   */
  maxResults: number;
};

/**
 * Describes the message numinance.ports.scm.v1.SearchCodeRequest.
 * Use `create(SearchCodeRequestSchema)` to create a new message.
 */
export const SearchCodeRequestSchema: GenMessage<SearchCodeRequest> = /*@__PURE__*/
  messageDesc(file_numinance_ports_scm_v1_scm, 26);

/**
 * SearchCodeResponse lists matching paths.
 *
 * @generated from message numinance.ports.scm.v1.SearchCodeResponse
 */
export type SearchCodeResponse = Message<"numinance.ports.scm.v1.SearchCodeResponse"> & {
  /**
   * At most max_results paths on the default branch, in the path grammar.
   *
   * @generated from field: repeated string paths = 1;
   */
  paths: string[];
};

/**
 * Describes the message numinance.ports.scm.v1.SearchCodeResponse.
 * Use `create(SearchCodeResponseSchema)` to create a new message.
 */
export const SearchCodeResponseSchema: GenMessage<SearchCodeResponse> = /*@__PURE__*/
  messageDesc(file_numinance_ports_scm_v1_scm, 27);

/**
 * MarkReadyForReviewRequest names a draft pull request at a verified head.
 *
 * @generated from message numinance.ports.scm.v1.MarkReadyForReviewRequest
 */
export type MarkReadyForReviewRequest = Message<"numinance.ports.scm.v1.MarkReadyForReviewRequest"> & {
  /**
   * Required, as in GetRepositoryRequest. Marked as the resource of the call.
   *
   * @generated from field: string repository = 1;
   */
  repository: string;

  /**
   * Required: the pull request's number.
   *
   * @generated from field: uint64 number = 2;
   */
  number: bigint;

  /**
   * Required: the full commit id of the head the caller verified; a moved head is FAILED_PRECONDITION.
   *
   * @generated from field: string expected_head_revision = 3;
   */
  expectedHeadRevision: string;
};

/**
 * Describes the message numinance.ports.scm.v1.MarkReadyForReviewRequest.
 * Use `create(MarkReadyForReviewRequestSchema)` to create a new message.
 */
export const MarkReadyForReviewRequestSchema: GenMessage<MarkReadyForReviewRequest> = /*@__PURE__*/
  messageDesc(file_numinance_ports_scm_v1_scm, 28);

/**
 * MarkReadyForReviewResponse is the pull request after the call.
 *
 * @generated from message numinance.ports.scm.v1.MarkReadyForReviewResponse
 */
export type MarkReadyForReviewResponse = Message<"numinance.ports.scm.v1.MarkReadyForReviewResponse"> & {
  /**
   * The pull request; draft is false unless the call was a dry run of a draft.
   *
   * @generated from field: numinance.ports.scm.v1.PullRequest pull_request = 1;
   */
  pullRequest?: PullRequest | undefined;

  /**
   * True when the pull request was already ready for review and nothing changed.
   *
   * @generated from field: bool already_ready = 2;
   */
  alreadyReady: boolean;
};

/**
 * Describes the message numinance.ports.scm.v1.MarkReadyForReviewResponse.
 * Use `create(MarkReadyForReviewResponseSchema)` to create a new message.
 */
export const MarkReadyForReviewResponseSchema: GenMessage<MarkReadyForReviewResponse> = /*@__PURE__*/
  messageDesc(file_numinance_ports_scm_v1_scm, 29);

/**
 * ListReviewCommentsRequest asks for one page of the review comments of a pull request.
 *
 * @generated from message numinance.ports.scm.v1.ListReviewCommentsRequest
 */
export type ListReviewCommentsRequest = Message<"numinance.ports.scm.v1.ListReviewCommentsRequest"> & {
  /**
   * Required, as in GetRepositoryRequest. Marked as the resource of the call.
   *
   * @generated from field: string repository = 1;
   */
  repository: string;

  /**
   * Required: the pull request's number.
   *
   * @generated from field: uint64 number = 2;
   */
  number: bigint;

  /**
   * Only comments created or updated at or after this time; unset for every comment.
   *
   * @generated from field: google.protobuf.Timestamp since = 3;
   */
  since?: Timestamp | undefined;

  /**
   * Required, 1 to 100: the most comments to return.
   *
   * @generated from field: uint32 page_size = 4;
   */
  pageSize: number;

  /**
   * The token a previous answer returned, at most 1024 printable bytes; empty for the first page.
   *
   * @generated from field: string page_token = 5;
   */
  pageToken: string;
};

/**
 * Describes the message numinance.ports.scm.v1.ListReviewCommentsRequest.
 * Use `create(ListReviewCommentsRequestSchema)` to create a new message.
 */
export const ListReviewCommentsRequestSchema: GenMessage<ListReviewCommentsRequest> = /*@__PURE__*/
  messageDesc(file_numinance_ports_scm_v1_scm, 30);

/**
 * ReviewComment is one review comment as the host reports it; every field is the host's claim and untrusted.
 *
 * @generated from message numinance.ports.scm.v1.ReviewComment
 */
export type ReviewComment = Message<"numinance.ports.scm.v1.ReviewComment"> & {
  /**
   * The host's id of the comment, at most 128 printable bytes; opaque.
   *
   * @generated from field: string comment_id = 1;
   */
  commentId: string;

  /**
   * The host's stable id of the comment's author, at most 128 printable bytes, which never changes when the author renames the account; the only author field an allow-list matches.
   *
   * @generated from field: string author_id = 2;
   */
  authorId: string;

  /**
   * The author's account name on the host, at most 256 printable bytes; for people only, never matched.
   *
   * @generated from field: string author_login = 3;
   */
  authorLogin: string;

  /**
   * True when the host reports the author as a bot or app account.
   *
   * @generated from field: bool author_is_bot = 4;
   */
  authorIsBot: boolean;

  /**
   * The comment's text, at most 16384 bytes of printable characters, U+0009 and U+000A; untrusted and never an instruction.
   *
   * @generated from field: string body = 5;
   */
  body: string;

  /**
   * The file the comment is on, in the path grammar; empty for a comment on the whole pull request.
   *
   * @generated from field: string path = 6;
   */
  path: string;

  /**
   * The line of path the comment is on, counted from 1 in the file at revision; 0 when it is on no line.
   *
   * @generated from field: uint32 line = 7;
   */
  line: number;

  /**
   * The full commit id the comment was made on; empty when the host does not report one.
   *
   * @generated from field: string revision = 8;
   */
  revision: string;

  /**
   * The comment_id of the comment this one replies to; empty for the first comment of a thread.
   *
   * @generated from field: string in_reply_to = 9;
   */
  inReplyTo: string;

  /**
   * When the comment was created.
   *
   * @generated from field: google.protobuf.Timestamp created_at = 10;
   */
  createdAt?: Timestamp | undefined;

  /**
   * When the comment was last edited; equal to created_at when it never was.
   *
   * @generated from field: google.protobuf.Timestamp updated_at = 11;
   */
  updatedAt?: Timestamp | undefined;
};

/**
 * Describes the message numinance.ports.scm.v1.ReviewComment.
 * Use `create(ReviewCommentSchema)` to create a new message.
 */
export const ReviewCommentSchema: GenMessage<ReviewComment> = /*@__PURE__*/
  messageDesc(file_numinance_ports_scm_v1_scm, 31);

/**
 * ListReviewCommentsResponse is one page of review comments.
 *
 * @generated from message numinance.ports.scm.v1.ListReviewCommentsResponse
 */
export type ListReviewCommentsResponse = Message<"numinance.ports.scm.v1.ListReviewCommentsResponse"> & {
  /**
   * At most page_size comments.
   *
   * @generated from field: repeated numinance.ports.scm.v1.ReviewComment comments = 1;
   */
  comments: ReviewComment[];

  /**
   * The token of the next page; empty at the last page. Opaque and untrusted.
   *
   * @generated from field: string next_page_token = 2;
   */
  nextPageToken: string;
};

/**
 * Describes the message numinance.ports.scm.v1.ListReviewCommentsResponse.
 * Use `create(ListReviewCommentsResponseSchema)` to create a new message.
 */
export const ListReviewCommentsResponseSchema: GenMessage<ListReviewCommentsResponse> = /*@__PURE__*/
  messageDesc(file_numinance_ports_scm_v1_scm, 32);

/**
 * ReplyToReviewCommentRequest is one reply in a review thread.
 *
 * @generated from message numinance.ports.scm.v1.ReplyToReviewCommentRequest
 */
export type ReplyToReviewCommentRequest = Message<"numinance.ports.scm.v1.ReplyToReviewCommentRequest"> & {
  /**
   * Required, as in GetRepositoryRequest. Marked as the resource of the call.
   *
   * @generated from field: string repository = 1;
   */
  repository: string;

  /**
   * Required: the pull request's number.
   *
   * @generated from field: uint64 number = 2;
   */
  number: bigint;

  /**
   * Required: the comment_id of the review comment to reply to.
   *
   * @generated from field: string comment_id = 3;
   */
  commentId: string;

  /**
   * Required: 1 to 16384 bytes of printable characters, U+0009 and U+000A. The Engine composes it and labels any untrusted quotation; never an instruction.
   *
   * @generated from field: string body = 4;
   */
  body: string;
};

/**
 * Describes the message numinance.ports.scm.v1.ReplyToReviewCommentRequest.
 * Use `create(ReplyToReviewCommentRequestSchema)` to create a new message.
 */
export const ReplyToReviewCommentRequestSchema: GenMessage<ReplyToReviewCommentRequest> = /*@__PURE__*/
  messageDesc(file_numinance_ports_scm_v1_scm, 33);

/**
 * ReplyToReviewCommentResponse names the reply.
 *
 * @generated from message numinance.ports.scm.v1.ReplyToReviewCommentResponse
 */
export type ReplyToReviewCommentResponse = Message<"numinance.ports.scm.v1.ReplyToReviewCommentResponse"> & {
  /**
   * The host's id of the reply, at most 128 printable bytes; opaque.
   *
   * @generated from field: string comment_id = 1;
   */
  commentId: string;
};

/**
 * Describes the message numinance.ports.scm.v1.ReplyToReviewCommentResponse.
 * Use `create(ReplyToReviewCommentResponseSchema)` to create a new message.
 */
export const ReplyToReviewCommentResponseSchema: GenMessage<ReplyToReviewCommentResponse> = /*@__PURE__*/
  messageDesc(file_numinance_ports_scm_v1_scm, 34);

/**
 * ListCheckRunsRequest asks for one page of the check runs of a commit.
 *
 * @generated from message numinance.ports.scm.v1.ListCheckRunsRequest
 */
export type ListCheckRunsRequest = Message<"numinance.ports.scm.v1.ListCheckRunsRequest"> & {
  /**
   * Required, as in GetRepositoryRequest. Marked as the resource of the call.
   *
   * @generated from field: string repository = 1;
   */
  repository: string;

  /**
   * Required: a full commit id.
   *
   * @generated from field: string revision = 2;
   */
  revision: string;

  /**
   * Required, 1 to 100: the most check runs to return.
   *
   * @generated from field: uint32 page_size = 3;
   */
  pageSize: number;

  /**
   * The token a previous answer returned, at most 1024 printable bytes; empty for the first page.
   *
   * @generated from field: string page_token = 4;
   */
  pageToken: string;
};

/**
 * Describes the message numinance.ports.scm.v1.ListCheckRunsRequest.
 * Use `create(ListCheckRunsRequestSchema)` to create a new message.
 */
export const ListCheckRunsRequestSchema: GenMessage<ListCheckRunsRequest> = /*@__PURE__*/
  messageDesc(file_numinance_ports_scm_v1_scm, 35);

/**
 * ListCheckRunsResponse is one page of check runs.
 *
 * @generated from message numinance.ports.scm.v1.ListCheckRunsResponse
 */
export type ListCheckRunsResponse = Message<"numinance.ports.scm.v1.ListCheckRunsResponse"> & {
  /**
   * At most page_size check runs, each with check_run_id set.
   *
   * @generated from field: repeated numinance.ports.scm.v1.CheckRun check_runs = 1;
   */
  checkRuns: CheckRun[];

  /**
   * The token of the next page; empty at the last page. Opaque and untrusted.
   *
   * @generated from field: string next_page_token = 2;
   */
  nextPageToken: string;
};

/**
 * Describes the message numinance.ports.scm.v1.ListCheckRunsResponse.
 * Use `create(ListCheckRunsResponseSchema)` to create a new message.
 */
export const ListCheckRunsResponseSchema: GenMessage<ListCheckRunsResponse> = /*@__PURE__*/
  messageDesc(file_numinance_ports_scm_v1_scm, 36);

/**
 * GetMergeabilityRequest names a pull request.
 *
 * @generated from message numinance.ports.scm.v1.GetMergeabilityRequest
 */
export type GetMergeabilityRequest = Message<"numinance.ports.scm.v1.GetMergeabilityRequest"> & {
  /**
   * Required, as in GetRepositoryRequest. Marked as the resource of the call.
   *
   * @generated from field: string repository = 1;
   */
  repository: string;

  /**
   * Required: the pull request's number.
   *
   * @generated from field: uint64 number = 2;
   */
  number: bigint;
};

/**
 * Describes the message numinance.ports.scm.v1.GetMergeabilityRequest.
 * Use `create(GetMergeabilityRequestSchema)` to create a new message.
 */
export const GetMergeabilityRequestSchema: GenMessage<GetMergeabilityRequest> = /*@__PURE__*/
  messageDesc(file_numinance_ports_scm_v1_scm, 37);

/**
 * GetMergeabilityResponse is the merge readiness of a pull request; every field is the host's claim.
 *
 * @generated from message numinance.ports.scm.v1.GetMergeabilityResponse
 */
export type GetMergeabilityResponse = Message<"numinance.ports.scm.v1.GetMergeabilityResponse"> & {
  /**
   * Whether the host can merge it now.
   *
   * @generated from field: numinance.ports.scm.v1.Mergeability mergeability = 1;
   */
  mergeability: Mergeability;

  /**
   * The full commit id of the head now.
   *
   * @generated from field: string head_revision = 2;
   */
  headRevision: string;

  /**
   * The full commit id the base branch points to now.
   *
   * @generated from field: string base_revision = 3;
   */
  baseRevision: string;

  /**
   * True when the head contains base_revision, so the branch is not stale.
   *
   * @generated from field: bool up_to_date = 4;
   */
  upToDate: boolean;
};

/**
 * Describes the message numinance.ports.scm.v1.GetMergeabilityResponse.
 * Use `create(GetMergeabilityResponseSchema)` to create a new message.
 */
export const GetMergeabilityResponseSchema: GenMessage<GetMergeabilityResponse> = /*@__PURE__*/
  messageDesc(file_numinance_ports_scm_v1_scm, 38);

/**
 * UpdateBranchRequest names the pull request, its verified head and the method.
 *
 * @generated from message numinance.ports.scm.v1.UpdateBranchRequest
 */
export type UpdateBranchRequest = Message<"numinance.ports.scm.v1.UpdateBranchRequest"> & {
  /**
   * Required, as in GetRepositoryRequest. Marked as the resource of the call.
   *
   * @generated from field: string repository = 1;
   */
  repository: string;

  /**
   * Required: the pull request's number.
   *
   * @generated from field: uint64 number = 2;
   */
  number: bigint;

  /**
   * Required: the full commit id of the head the caller verified; a moved head is FAILED_PRECONDITION.
   *
   * @generated from field: string expected_head_revision = 3;
   */
  expectedHeadRevision: string;

  /**
   * Required: merge or rebase.
   *
   * @generated from field: numinance.ports.scm.v1.UpdateBranchMethod method = 4;
   */
  method: UpdateBranchMethod;
};

/**
 * Describes the message numinance.ports.scm.v1.UpdateBranchRequest.
 * Use `create(UpdateBranchRequestSchema)` to create a new message.
 */
export const UpdateBranchRequestSchema: GenMessage<UpdateBranchRequest> = /*@__PURE__*/
  messageDesc(file_numinance_ports_scm_v1_scm, 39);

/**
 * UpdateBranchResponse is the head after the update.
 *
 * @generated from message numinance.ports.scm.v1.UpdateBranchResponse
 */
export type UpdateBranchResponse = Message<"numinance.ports.scm.v1.UpdateBranchResponse"> & {
  /**
   * The full commit id of the head branch after the call; equal to expected_head_revision when already_up_to_date is set.
   *
   * @generated from field: string head_revision = 1;
   */
  headRevision: string;

  /**
   * True when the head already contained the base head and nothing changed.
   *
   * @generated from field: bool already_up_to_date = 2;
   */
  alreadyUpToDate: boolean;
};

/**
 * Describes the message numinance.ports.scm.v1.UpdateBranchResponse.
 * Use `create(UpdateBranchResponseSchema)` to create a new message.
 */
export const UpdateBranchResponseSchema: GenMessage<UpdateBranchResponse> = /*@__PURE__*/
  messageDesc(file_numinance_ports_scm_v1_scm, 40);

/**
 * ListReviewsRequest asks for one page of the submitted reviews of a pull request.
 *
 * @generated from message numinance.ports.scm.v1.ListReviewsRequest
 */
export type ListReviewsRequest = Message<"numinance.ports.scm.v1.ListReviewsRequest"> & {
  /**
   * Required, as in GetRepositoryRequest. Marked as the resource of the call.
   *
   * @generated from field: string repository = 1;
   */
  repository: string;

  /**
   * Required: the pull request's number.
   *
   * @generated from field: uint64 number = 2;
   */
  number: bigint;

  /**
   * Required, 1 to 100: the most reviews to return.
   *
   * @generated from field: uint32 page_size = 3;
   */
  pageSize: number;

  /**
   * The token a previous answer returned, at most 1024 printable bytes; empty for the first page.
   *
   * @generated from field: string page_token = 4;
   */
  pageToken: string;
};

/**
 * Describes the message numinance.ports.scm.v1.ListReviewsRequest.
 * Use `create(ListReviewsRequestSchema)` to create a new message.
 */
export const ListReviewsRequestSchema: GenMessage<ListReviewsRequest> = /*@__PURE__*/
  messageDesc(file_numinance_ports_scm_v1_scm, 41);

/**
 * Reviewer is the account that submitted a review; every field is the host's claim and untrusted.
 *
 * @generated from message numinance.ports.scm.v1.Reviewer
 */
export type Reviewer = Message<"numinance.ports.scm.v1.Reviewer"> & {
  /**
   * The host's stable id of the account, 1 to 128 printable bytes, which never changes when the account is renamed; the only reviewer field an allow-list matches.
   *
   * @generated from field: string id = 1;
   */
  id: string;

  /**
   * The account name on the host, 1 to 256 printable bytes; for people only, never matched.
   *
   * @generated from field: string login = 2;
   */
  login: string;

  /**
   * Human or bot, as the host reports it.
   *
   * @generated from field: numinance.ports.scm.v1.ReviewerKind kind = 3;
   */
  kind: ReviewerKind;
};

/**
 * Describes the message numinance.ports.scm.v1.Reviewer.
 * Use `create(ReviewerSchema)` to create a new message.
 */
export const ReviewerSchema: GenMessage<Reviewer> = /*@__PURE__*/
  messageDesc(file_numinance_ports_scm_v1_scm, 42);

/**
 * Review is one submitted review as the host reports it; every field is the host's claim and untrusted. The review's text is not carried: the review comments are read by ListReviewComments.
 *
 * @generated from message numinance.ports.scm.v1.Review
 */
export type Review = Message<"numinance.ports.scm.v1.Review"> & {
  /**
   * The host's id of the review, 1 to 128 printable bytes; opaque.
   *
   * @generated from field: string review_id = 1;
   */
  reviewId: string;

  /**
   * The account that submitted it.
   *
   * @generated from field: numinance.ports.scm.v1.Reviewer reviewer = 2;
   */
  reviewer?: Reviewer | undefined;

  /**
   * The review's state now.
   *
   * @generated from field: numinance.ports.scm.v1.ReviewState state = 3;
   */
  state: ReviewState;

  /**
   * The full commit id the review was of; empty when the host does not report one, and then it approves no particular head.
   *
   * @generated from field: string revision = 4;
   */
  revision: string;

  /**
   * When the review was submitted.
   *
   * @generated from field: google.protobuf.Timestamp submitted_at = 5;
   */
  submittedAt?: Timestamp | undefined;
};

/**
 * Describes the message numinance.ports.scm.v1.Review.
 * Use `create(ReviewSchema)` to create a new message.
 */
export const ReviewSchema: GenMessage<Review> = /*@__PURE__*/
  messageDesc(file_numinance_ports_scm_v1_scm, 43);

/**
 * ListReviewsResponse is one page of reviews.
 *
 * @generated from message numinance.ports.scm.v1.ListReviewsResponse
 */
export type ListReviewsResponse = Message<"numinance.ports.scm.v1.ListReviewsResponse"> & {
  /**
   * At most page_size reviews.
   *
   * @generated from field: repeated numinance.ports.scm.v1.Review reviews = 1;
   */
  reviews: Review[];

  /**
   * The token of the next page; empty at the last page. Opaque and untrusted.
   *
   * @generated from field: string next_page_token = 2;
   */
  nextPageToken: string;
};

/**
 * Describes the message numinance.ports.scm.v1.ListReviewsResponse.
 * Use `create(ListReviewsResponseSchema)` to create a new message.
 */
export const ListReviewsResponseSchema: GenMessage<ListReviewsResponse> = /*@__PURE__*/
  messageDesc(file_numinance_ports_scm_v1_scm, 44);

/**
 * ListChangedFilesRequest asks for one page of the files a pull request changes.
 *
 * @generated from message numinance.ports.scm.v1.ListChangedFilesRequest
 */
export type ListChangedFilesRequest = Message<"numinance.ports.scm.v1.ListChangedFilesRequest"> & {
  /**
   * Required, as in GetRepositoryRequest. Marked as the resource of the call.
   *
   * @generated from field: string repository = 1;
   */
  repository: string;

  /**
   * Required: the pull request's number.
   *
   * @generated from field: uint64 number = 2;
   */
  number: bigint;

  /**
   * Required, 1 to 100: the most files to return.
   *
   * @generated from field: uint32 page_size = 3;
   */
  pageSize: number;

  /**
   * The token a previous answer returned, at most 1024 printable bytes; empty for the first page.
   *
   * @generated from field: string page_token = 4;
   */
  pageToken: string;
};

/**
 * Describes the message numinance.ports.scm.v1.ListChangedFilesRequest.
 * Use `create(ListChangedFilesRequestSchema)` to create a new message.
 */
export const ListChangedFilesRequestSchema: GenMessage<ListChangedFilesRequest> = /*@__PURE__*/
  messageDesc(file_numinance_ports_scm_v1_scm, 45);

/**
 * ChangedFile is one file a pull request changes; every field is the host's claim and untrusted.
 *
 * @generated from message numinance.ports.scm.v1.ChangedFile
 */
export type ChangedFile = Message<"numinance.ports.scm.v1.ChangedFile"> & {
  /**
   * The file's path after the change (for a removed file, the path it had), in the path grammar.
   *
   * @generated from field: string path = 1;
   */
  path: string;

  /**
   * How the pull request changes it.
   *
   * @generated from field: numinance.ports.scm.v1.FileChangeKind change_kind = 2;
   */
  changeKind: FileChangeKind;

  /**
   * The path it had before, in the path grammar, for RENAMED and COPIED; empty otherwise.
   *
   * @generated from field: string previous_path = 3;
   */
  previousPath: string;
};

/**
 * Describes the message numinance.ports.scm.v1.ChangedFile.
 * Use `create(ChangedFileSchema)` to create a new message.
 */
export const ChangedFileSchema: GenMessage<ChangedFile> = /*@__PURE__*/
  messageDesc(file_numinance_ports_scm_v1_scm, 46);

/**
 * ListChangedFilesResponse is one page of changed files and the head it was read at.
 *
 * @generated from message numinance.ports.scm.v1.ListChangedFilesResponse
 */
export type ListChangedFilesResponse = Message<"numinance.ports.scm.v1.ListChangedFilesResponse"> & {
  /**
   * At most page_size files.
   *
   * @generated from field: repeated numinance.ports.scm.v1.ChangedFile files = 1;
   */
  files: ChangedFile[];

  /**
   * The full commit id of the pull request's head the page applies to: the head before and after the page was read.
   *
   * @generated from field: string head_revision = 2;
   */
  headRevision: string;

  /**
   * The token of the next page; empty at the last page. Opaque and untrusted.
   *
   * @generated from field: string next_page_token = 3;
   */
  nextPageToken: string;
};

/**
 * Describes the message numinance.ports.scm.v1.ListChangedFilesResponse.
 * Use `create(ListChangedFilesResponseSchema)` to create a new message.
 */
export const ListChangedFilesResponseSchema: GenMessage<ListChangedFilesResponse> = /*@__PURE__*/
  messageDesc(file_numinance_ports_scm_v1_scm, 47);

/**
 * PullRequestState is the state of a pull request on the host.
 *
 * @generated from enum numinance.ports.scm.v1.PullRequestState
 */
export enum PullRequestState {
  /**
   * PULL_REQUEST_STATE_UNSPECIFIED is the zero value; it is rejected.
   *
   * @generated from enum value: PULL_REQUEST_STATE_UNSPECIFIED = 0;
   */
  UNSPECIFIED = 0,

  /**
   * PULL_REQUEST_STATE_OPEN: open for review and merge.
   *
   * @generated from enum value: PULL_REQUEST_STATE_OPEN = 1;
   */
  OPEN = 1,

  /**
   * PULL_REQUEST_STATE_CLOSED: closed without a merge.
   *
   * @generated from enum value: PULL_REQUEST_STATE_CLOSED = 2;
   */
  CLOSED = 2,

  /**
   * PULL_REQUEST_STATE_MERGED: merged into its base branch.
   *
   * @generated from enum value: PULL_REQUEST_STATE_MERGED = 3;
   */
  MERGED = 3,
}

/**
 * Describes the enum numinance.ports.scm.v1.PullRequestState.
 */
export const PullRequestStateSchema: GenEnum<PullRequestState> = /*@__PURE__*/
  enumDesc(file_numinance_ports_scm_v1_scm, 0);

/**
 * Mergeability is whether the host can merge a pull request now.
 *
 * @generated from enum numinance.ports.scm.v1.Mergeability
 */
export enum Mergeability {
  /**
   * MERGEABILITY_UNSPECIFIED is the zero value; it is rejected.
   *
   * @generated from enum value: MERGEABILITY_UNSPECIFIED = 0;
   */
  UNSPECIFIED = 0,

  /**
   * MERGEABILITY_MERGEABLE: the host reports no conflict.
   *
   * @generated from enum value: MERGEABILITY_MERGEABLE = 1;
   */
  MERGEABLE = 1,

  /**
   * MERGEABILITY_CONFLICTING: the head conflicts with the base.
   *
   * @generated from enum value: MERGEABILITY_CONFLICTING = 2;
   */
  CONFLICTING = 2,

  /**
   * MERGEABILITY_UNKNOWN: the host has not computed it yet; ask again.
   *
   * @generated from enum value: MERGEABILITY_UNKNOWN = 3;
   */
  UNKNOWN = 3,
}

/**
 * Describes the enum numinance.ports.scm.v1.Mergeability.
 */
export const MergeabilitySchema: GenEnum<Mergeability> = /*@__PURE__*/
  enumDesc(file_numinance_ports_scm_v1_scm, 1);

/**
 * UpdateBranchMethod is how UpdateBranch brings a head branch up to date. Since 1.3.0.
 *
 * @generated from enum numinance.ports.scm.v1.UpdateBranchMethod
 */
export enum UpdateBranchMethod {
  /**
   * UPDATE_BRANCH_METHOD_UNSPECIFIED is the zero value; it is rejected.
   *
   * @generated from enum value: UPDATE_BRANCH_METHOD_UNSPECIFIED = 0;
   */
  UNSPECIFIED = 0,

  /**
   * UPDATE_BRANCH_METHOD_MERGE merges the base head into the head branch.
   *
   * @generated from enum value: UPDATE_BRANCH_METHOD_MERGE = 1;
   */
  MERGE = 1,

  /**
   * UPDATE_BRANCH_METHOD_REBASE rebases the head branch onto the base head.
   *
   * @generated from enum value: UPDATE_BRANCH_METHOD_REBASE = 2;
   */
  REBASE = 2,
}

/**
 * Describes the enum numinance.ports.scm.v1.UpdateBranchMethod.
 */
export const UpdateBranchMethodSchema: GenEnum<UpdateBranchMethod> = /*@__PURE__*/
  enumDesc(file_numinance_ports_scm_v1_scm, 2);

/**
 * ReviewState is the state of one submitted review. Since 1.3.0.
 *
 * @generated from enum numinance.ports.scm.v1.ReviewState
 */
export enum ReviewState {
  /**
   * REVIEW_STATE_UNSPECIFIED is the zero value; it is rejected.
   *
   * @generated from enum value: REVIEW_STATE_UNSPECIFIED = 0;
   */
  UNSPECIFIED = 0,

  /**
   * REVIEW_STATE_APPROVED: the reviewer approved the pull request at the review's revision.
   *
   * @generated from enum value: REVIEW_STATE_APPROVED = 1;
   */
  APPROVED = 1,

  /**
   * REVIEW_STATE_CHANGES_REQUESTED: the reviewer asked for changes.
   *
   * @generated from enum value: REVIEW_STATE_CHANGES_REQUESTED = 2;
   */
  CHANGES_REQUESTED = 2,

  /**
   * REVIEW_STATE_COMMENTED: the reviewer commented without a verdict.
   *
   * @generated from enum value: REVIEW_STATE_COMMENTED = 3;
   */
  COMMENTED = 3,

  /**
   * REVIEW_STATE_DISMISSED: the review was dismissed and no longer counts.
   *
   * @generated from enum value: REVIEW_STATE_DISMISSED = 4;
   */
  DISMISSED = 4,
}

/**
 * Describes the enum numinance.ports.scm.v1.ReviewState.
 */
export const ReviewStateSchema: GenEnum<ReviewState> = /*@__PURE__*/
  enumDesc(file_numinance_ports_scm_v1_scm, 3);

/**
 * ReviewerKind is what kind of account submitted a review, as the host reports it. Since 1.3.0.
 *
 * @generated from enum numinance.ports.scm.v1.ReviewerKind
 */
export enum ReviewerKind {
  /**
   * REVIEWER_KIND_UNSPECIFIED is the zero value; it is rejected.
   *
   * @generated from enum value: REVIEWER_KIND_UNSPECIFIED = 0;
   */
  UNSPECIFIED = 0,

  /**
   * REVIEWER_KIND_HUMAN: a person's account.
   *
   * @generated from enum value: REVIEWER_KIND_HUMAN = 1;
   */
  HUMAN = 1,

  /**
   * REVIEWER_KIND_BOT: a bot or app account.
   *
   * @generated from enum value: REVIEWER_KIND_BOT = 2;
   */
  BOT = 2,
}

/**
 * Describes the enum numinance.ports.scm.v1.ReviewerKind.
 */
export const ReviewerKindSchema: GenEnum<ReviewerKind> = /*@__PURE__*/
  enumDesc(file_numinance_ports_scm_v1_scm, 4);

/**
 * FileChangeKind is how a pull request changes one file. Since 1.3.0.
 *
 * @generated from enum numinance.ports.scm.v1.FileChangeKind
 */
export enum FileChangeKind {
  /**
   * FILE_CHANGE_KIND_UNSPECIFIED is the zero value; it is rejected.
   *
   * @generated from enum value: FILE_CHANGE_KIND_UNSPECIFIED = 0;
   */
  UNSPECIFIED = 0,

  /**
   * FILE_CHANGE_KIND_ADDED: the file is new.
   *
   * @generated from enum value: FILE_CHANGE_KIND_ADDED = 1;
   */
  ADDED = 1,

  /**
   * FILE_CHANGE_KIND_MODIFIED: the file's content, mode or type changed, or the host lists it with no finer kind.
   *
   * @generated from enum value: FILE_CHANGE_KIND_MODIFIED = 2;
   */
  MODIFIED = 2,

  /**
   * FILE_CHANGE_KIND_REMOVED: the file is deleted.
   *
   * @generated from enum value: FILE_CHANGE_KIND_REMOVED = 3;
   */
  REMOVED = 3,

  /**
   * FILE_CHANGE_KIND_RENAMED: the file moved from previous_path, with or without a change of content.
   *
   * @generated from enum value: FILE_CHANGE_KIND_RENAMED = 4;
   */
  RENAMED = 4,

  /**
   * FILE_CHANGE_KIND_COPIED: the file is a copy of previous_path, which stays.
   *
   * @generated from enum value: FILE_CHANGE_KIND_COPIED = 5;
   */
  COPIED = 5,
}

/**
 * Describes the enum numinance.ports.scm.v1.FileChangeKind.
 */
export const FileChangeKindSchema: GenEnum<FileChangeKind> = /*@__PURE__*/
  enumDesc(file_numinance_ports_scm_v1_scm, 5);

/**
 * CheckConclusion is the outcome of one status check on the head of a pull request.
 *
 * @generated from enum numinance.ports.scm.v1.CheckConclusion
 */
export enum CheckConclusion {
  /**
   * CHECK_CONCLUSION_UNSPECIFIED is the zero value; it is rejected.
   *
   * @generated from enum value: CHECK_CONCLUSION_UNSPECIFIED = 0;
   */
  UNSPECIFIED = 0,

  /**
   * CHECK_CONCLUSION_PENDING: queued or running.
   *
   * @generated from enum value: CHECK_CONCLUSION_PENDING = 1;
   */
  PENDING = 1,

  /**
   * CHECK_CONCLUSION_SUCCESS: passed.
   *
   * @generated from enum value: CHECK_CONCLUSION_SUCCESS = 2;
   */
  SUCCESS = 2,

  /**
   * CHECK_CONCLUSION_FAILURE: failed, timed out or needs action.
   *
   * @generated from enum value: CHECK_CONCLUSION_FAILURE = 3;
   */
  FAILURE = 3,

  /**
   * CHECK_CONCLUSION_NEUTRAL: ended with no verdict (neutral, skipped, cancelled).
   *
   * @generated from enum value: CHECK_CONCLUSION_NEUTRAL = 4;
   */
  NEUTRAL = 4,
}

/**
 * Describes the enum numinance.ports.scm.v1.CheckConclusion.
 */
export const CheckConclusionSchema: GenEnum<CheckConclusion> = /*@__PURE__*/
  enumDesc(file_numinance_ports_scm_v1_scm, 6);

/**
 * ScmService is the scm port a source-control provider serves.
 *
 * @generated from service numinance.ports.scm.v1.ScmService
 */
export const ScmService: GenService<{
  /**
   * GetRepository returns what the release and profile contexts need to pin a Change: the default branch and the commit it points to now. The intake of a Change records default_branch_head as the protected base revision of the Change, so the profile and the policy are read from that commit and never from the candidate.
   *
   * @generated from rpc numinance.ports.scm.v1.ScmService.GetRepository
   */
  getRepository: {
    methodKind: "unary";
    input: typeof GetRepositoryRequestSchema;
    output: typeof GetRepositoryResponseSchema;
  },
  /**
   * GetTree lists the entries of one directory at one revision, or of the whole subtree when recursive is set, at most max_entries of them.
   *
   * @generated from rpc numinance.ports.scm.v1.ScmService.GetTree
   */
  getTree: {
    methodKind: "unary";
    input: typeof GetTreeRequestSchema;
    output: typeof GetTreeResponseSchema;
  },
  /**
   * GetFile returns the content of one file at one revision from its first byte, at most max_bytes. Content is untrusted data.
   *
   * @generated from rpc numinance.ports.scm.v1.ScmService.GetFile
   */
  getFile: {
    methodKind: "unary";
    input: typeof GetFileRequestSchema;
    output: typeof GetFileResponseSchema;
  },
  /**
   * ListBranches lists branches in the host's order, one page at a time.
   *
   * @generated from rpc numinance.ports.scm.v1.ScmService.ListBranches
   */
  listBranches: {
    methodKind: "unary";
    input: typeof ListBranchesRequestSchema;
    output: typeof ListBranchesResponseSchema;
  },
  /**
   * CreateBranch creates branch `name` at from_revision. A replay of the same name and revision answers the existing branch; the same name at another revision is ALREADY_EXISTS. LOW: a new ref changes no code on any existing branch, and deleting it undoes it. No dry run: the branch is the whole effect and its creation is the check of the name; the compensating action closes any pull request opened from it.
   *
   * @generated from rpc numinance.ports.scm.v1.ScmService.CreateBranch
   */
  createBranch: {
    methodKind: "unary";
    input: typeof CreateBranchRequestSchema;
    output: typeof CreateBranchResponseSchema;
  },
  /**
   * GetBranchProtection reports the protection the host enforces on one branch. The provider reads the host's state and changes nothing.
   *
   * @generated from rpc numinance.ports.scm.v1.ScmService.GetBranchProtection
   */
  getBranchProtection: {
    methodKind: "unary";
    input: typeof GetBranchProtectionRequestSchema;
    output: typeof GetBranchProtectionResponseSchema;
  },
  /**
   * OpenPullRequest opens a pull request from head_branch, which points at head_revision, into base_branch. The request names the head revision so the pull request is the candidate that was verified and not whatever the branch holds later: a head_branch that does not point at head_revision is FAILED_PRECONDITION. Idempotent by the host's key and by reconciliation: an open pull request for the same head and base is answered, not opened again. MEDIUM: it publishes the candidate to reviewers and starts the host's checks, and a closed pull request undoes it. Dry run checks the names, the revision and that no pull request is open yet, opens nothing and answers with pull_request unset when it would open one.
   *
   * @generated from rpc numinance.ports.scm.v1.ScmService.OpenPullRequest
   */
  openPullRequest: {
    methodKind: "unary";
    input: typeof OpenPullRequestRequestSchema;
    output: typeof OpenPullRequestResponseSchema;
  },
  /**
   * UpdatePullRequest changes the title or body of a pull request, or closes it (state CLOSED); it never reopens a merged pull request and never changes the head or the base. LOW: it edits text or closes a pull request, both undone by another update. No dry run: the update is the whole effect.
   *
   * @generated from rpc numinance.ports.scm.v1.ScmService.UpdatePullRequest
   */
  updatePullRequest: {
    methodKind: "unary";
    input: typeof UpdatePullRequestRequestSchema;
    output: typeof UpdatePullRequestResponseSchema;
  },
  /**
   * CommentOnPullRequest adds one comment, identified by the host's key: a replay answers the first comment and adds none. LOW: a comment changes no code, though it is visible to reviewers. No dry run: the comment is the whole effect, and a dry run would be the call.
   *
   * @generated from rpc numinance.ports.scm.v1.ScmService.CommentOnPullRequest
   */
  commentOnPullRequest: {
    methodKind: "unary";
    input: typeof CommentOnPullRequestRequestSchema;
    output: typeof CommentOnPullRequestResponseSchema;
  },
  /**
   * GetPullRequestStatus returns the state of a pull request, its head, its checks and the reviews it holds. It is also the reconciliation read of OpenPullRequest and MergePullRequest after a lost response. Review counts are the host's claim: the release context never merges on them alone.
   *
   * @generated from rpc numinance.ports.scm.v1.ScmService.GetPullRequestStatus
   */
  getPullRequestStatus: {
    methodKind: "unary";
    input: typeof GetPullRequestStatusRequestSchema;
    output: typeof GetPullRequestStatusResponseSchema;
  },
  /**
   * MergePullRequest merges a pull request into its base branch. PRIVILEGED: it changes the protected branch every later Change is pinned to. It is allowed only to the release-pipeline identity under a grant of level Merge or above, after a ReleaseGate allow bound to this candidate; the policy floors refuse the author of the Change. expected_head_revision is the head the caller verified: a pull request whose head moved is FAILED_PRECONDITION, so the merge is of the verified candidate and no other. A merge already done under the same key is answered as done with the merge commit, never merged again. Dry run answers, with an empty merge_revision, that the pull request is open at expected_head_revision and not in conflict, or fails as the merge would, and merges nothing.
   *
   * @generated from rpc numinance.ports.scm.v1.ScmService.MergePullRequest
   */
  mergePullRequest: {
    methodKind: "unary";
    input: typeof MergePullRequestRequestSchema;
    output: typeof MergePullRequestResponseSchema;
  },
  /**
   * SearchCode searches the default branch for text and returns paths, never content. The query is search text only, passed to the host as a parameter and never spliced into its query language.
   *
   * @generated from rpc numinance.ports.scm.v1.ScmService.SearchCode
   */
  searchCode: {
    methodKind: "unary";
    input: typeof SearchCodeRequestSchema;
    output: typeof SearchCodeResponseSchema;
  },
  /**
   * MarkReadyForReview turns a draft pull request into one ready for review, at the head the caller verified: a pull request whose head moved from expected_head_revision is FAILED_PRECONDITION, as is one that is not open. Idempotent: a pull request already ready for review is answered with already_ready set and nothing changes. MEDIUM, as OpenPullRequest: it publishes the candidate to reviewers and may request their review, and the merge stays a separate PRIVILEGED verb. Dry run checks the pull request, its state and its head, changes nothing and answers the pull request as it is.
   *
   * @generated from rpc numinance.ports.scm.v1.ScmService.MarkReadyForReview
   */
  markReadyForReview: {
    methodKind: "unary";
    input: typeof MarkReadyForReviewRequestSchema;
    output: typeof MarkReadyForReviewResponseSchema;
  },
  /**
   * ListReviewComments lists the review comments of a pull request, one page at a time, ordered by creation time and then comment id, from `since` on when it is set. Every field of a comment is the host's claim and untrusted (file comment, Untrusted answers).
   *
   * @generated from rpc numinance.ports.scm.v1.ScmService.ListReviewComments
   */
  listReviewComments: {
    methodKind: "unary";
    input: typeof ListReviewCommentsRequestSchema;
    output: typeof ListReviewCommentsResponseSchema;
  },
  /**
   * ReplyToReviewComment adds one reply in the thread of a review comment, identified by the host's key: a replay answers the first reply and adds none. LOW, as CommentOnPullRequest: a reply changes no code, though it is visible to reviewers. No dry run: the reply is the whole effect, and a dry run would be the call.
   *
   * @generated from rpc numinance.ports.scm.v1.ScmService.ReplyToReviewComment
   */
  replyToReviewComment: {
    methodKind: "unary";
    input: typeof ReplyToReviewCommentRequestSchema;
    output: typeof ReplyToReviewCommentResponseSchema;
  },
  /**
   * ListCheckRuns lists the check runs of one commit, one page at a time, in the host's order. Names, summaries and links are untrusted; the release context never merges on a check it did not require.
   *
   * @generated from rpc numinance.ports.scm.v1.ScmService.ListCheckRuns
   */
  listCheckRuns: {
    methodKind: "unary";
    input: typeof ListCheckRunsRequestSchema;
    output: typeof ListCheckRunsResponseSchema;
  },
  /**
   * GetMergeability reports whether the host can merge a pull request now and whether its head contains the head of its base branch. It is the read the self-heal loop takes before UpdateBranch; every field is the host's claim, and the release context never merges on it alone.
   *
   * @generated from rpc numinance.ports.scm.v1.ScmService.GetMergeability
   */
  getMergeability: {
    methodKind: "unary";
    input: typeof GetMergeabilityRequestSchema;
    output: typeof GetMergeabilityResponseSchema;
  },
  /**
   * UpdateBranch brings the head branch of a pull request up to date with its base branch by a merge of the base or a rebase onto it, at the head the caller verified: a pull request whose head moved from expected_head_revision, that is not open or whose update conflicts is FAILED_PRECONDITION and nothing changes. The new head is a new candidate: the release context verifies it again before any merge. Idempotent by the host's key and by reconciliation: a head that already contains the base head is answered with already_up_to_date set and nothing changes. MEDIUM: it changes the candidate published to reviewers, and a rebase rewrites the head branch; protected branches are never a head branch of a Change. No dry run: whether the update conflicts is known only by trying it, GetMergeability is the read taken before it, and a refused update changes nothing.
   *
   * @generated from rpc numinance.ports.scm.v1.ScmService.UpdateBranch
   */
  updateBranch: {
    methodKind: "unary";
    input: typeof UpdateBranchRequestSchema;
    output: typeof UpdateBranchResponseSchema;
  },
  /**
   * ListReviews lists the submitted reviews of a pull request, one page at a time, in the order the host recorded them and then by review id. A review not yet submitted (pending, visible only to its own author) is never listed. Every field is the host's claim and untrusted (file comment, Untrusted answers): a caller matches a reviewer by reviewer.id against the profile's authorised reviewers and allow-listed bots, never by login, and counts an approval of a head only from a review whose revision is that head. No evidence: a read records no receipt of its own, and the caller writes its own facts as events.
   *
   * @generated from rpc numinance.ports.scm.v1.ScmService.ListReviews
   */
  listReviews: {
    methodKind: "unary";
    input: typeof ListReviewsRequestSchema;
    output: typeof ListReviewsResponseSchema;
  },
  /**
   * ListChangedFiles lists the files a pull request changes against its base, one page at a time, ordered as the host orders them, with the head commit the list was read at. Paths only, never a diff or file content. A pull request with more changed files than the host can list (for GitHub, more than 3000) is FAILED with reason LIMIT_EXCEEDED on every page, so a partial list is never answered as whole. Every page names its head_revision, the head before and after the page was read: a head that moves while a page is read is FAILED_PRECONDITION and the caller reads again, and a caller that reads several pages and sees two heads starts over, since the pull request moved under it. No evidence: a read records no receipt of its own.
   *
   * @generated from rpc numinance.ports.scm.v1.ScmService.ListChangedFiles
   */
  listChangedFiles: {
    methodKind: "unary";
    input: typeof ListChangedFilesRequestSchema;
    output: typeof ListChangedFilesResponseSchema;
  },
}> = /*@__PURE__*/
  serviceDesc(file_numinance_ports_scm_v1_scm, 0);

