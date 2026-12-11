package command

import (
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	verifierv1 "github.com/numinance/numinance-spec/sdk/go/gen/numinance/ports/verifier/v1"
	typesv1 "github.com/numinance/numinance-spec/sdk/go/gen/numinance/types/v1"
)

// Bounds of the verifier port (verifier.proto, Bounds).
const (
	maxItems   = 1024
	maxMessage = 1024
	maxRuleID  = 256
)

// Finding is one violation read from a command's output, before normalisation.
type Finding struct {
	Rule     string
	Severity typesv1.FindingSeverity
	// Path is relative to the tree root, or empty for a finding about the candidate as a whole.
	Path       string
	Start, End uint32
	Message    string
}

func digestArgv(argv []string) string {
	h := sha256.New()
	for _, a := range argv {
		_, _ = h.Write([]byte(a))
		_, _ = h.Write([]byte{0})
	}
	return "sha256:" + hex.EncodeToString(h.Sum(nil))
}

func printable(r rune) bool {
	return r == ' ' || unicode.In(r, unicode.L, unicode.M, unicode.N, unicode.P, unicode.S)
}

// normalizeMessage replaces every character the port does not allow with U+FFFD and shortens the text at a character boundary.
func normalizeMessage(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r == '\t' || r == '\n' || printable(r) {
			b.WriteRune(r)
		} else {
			b.WriteRune(utf8.RuneError)
		}
	}
	out := b.String()
	if len(out) > maxMessage {
		cut := maxMessage
		for cut > 0 && !utf8.RuneStart(out[cut]) {
			cut--
		}
		out = out[:cut]
	}
	if strings.TrimSpace(out) == "" {
		return "the command reported no message"
	}
	return out
}

func fingerprint(check string, f Finding) string {
	h := sha256.New()
	for _, part := range []string{check, f.Rule, f.Path, f.Message} {
		_, _ = h.Write([]byte(part))
		_, _ = h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))
}

// BuildResponse normalises the findings, merges them by fingerprint (check, rule, path and message, never the line), orders them
// most severe first, counts them and keeps the 1024 most severe items.
func BuildResponse(check string, in []Finding) *verifierv1.RunResponse {
	seen := map[string]bool{}
	var items []*verifierv1.Finding
	for _, f := range in {
		if len(f.Rule) > maxRuleID {
			f.Rule = f.Rule[:maxRuleID]
		}
		f.Message = normalizeMessage(f.Message)
		if f.Path != "" && !CleanPath(f.Path) {
			f.Path = ""
		}
		fp := fingerprint(check, f)
		if seen[fp] {
			continue
		}
		seen[fp] = true
		item := &verifierv1.Finding{RuleId: f.Rule, Severity: f.Severity, Message: f.Message, Fingerprint: fp}
		if f.Path != "" {
			loc := &verifierv1.Location{Path: f.Path, StartLine: f.Start, EndLine: max(f.End, f.Start)}
			if loc.StartLine == 0 {
				loc.EndLine = 0
			}
			item.Location = loc
		}
		items = append(items, item)
	}
	slices.SortStableFunc(items, func(a, b *verifierv1.Finding) int {
		if c := int(b.GetSeverity()) - int(a.GetSeverity()); c != 0 {
			return c
		}
		if c := strings.Compare(a.GetLocation().GetPath(), b.GetLocation().GetPath()); c != 0 {
			return c
		}
		return strings.Compare(a.GetRuleId(), b.GetRuleId())
	})
	counts := map[typesv1.FindingSeverity]uint64{}
	for _, it := range items {
		counts[it.GetSeverity()]++
	}
	var summary verifierv1.FindingsSummary
	for sev := typesv1.FindingSeverity_FINDING_SEVERITY_CRITICAL; sev >= typesv1.FindingSeverity_FINDING_SEVERITY_INFO; sev-- {
		if n := counts[sev]; n > 0 {
			summary.Counts = append(summary.Counts, &verifierv1.SeverityCount{Severity: sev, Count: n})
		}
	}
	if len(items) > maxItems {
		items = items[:maxItems]
	}
	return &verifierv1.RunResponse{Items: items, Summary: &summary}
}
