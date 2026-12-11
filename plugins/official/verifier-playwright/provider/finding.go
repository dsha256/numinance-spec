package provider

import (
	"crypto/sha256"
	"encoding/hex"
	"regexp"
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

// finding is one violation the parser read from the report, before normalisation.
type finding struct {
	rule     string
	severity typesv1.FindingSeverity
	path     string // relative to the candidate root, or empty for a finding about the whole candidate
	start    uint32
	end      uint32
	message  string
}

// ansiRe matches an ANSI control sequence (CSI): ESC, '[', parameters, intermediates and one final byte.
var ansiRe = regexp.MustCompile(`\x1b\[[0-9;?]*[\x20-\x2f]*[\x40-\x7e]`)

// printable is the set of the port: Unicode categories L, M, N, P, S and U+0020, plus U+0009 and U+000A in a message.
func printable(r rune) bool {
	return r == ' ' || unicode.In(r, unicode.L, unicode.M, unicode.N, unicode.P, unicode.S)
}

// normalizeMessage drops the colour sequences Playwright writes, replaces every other character the port does not allow with
// U+FFFD and shortens the text at a character boundary to the bound. An empty result becomes a fixed text, because a message is
// required.
func normalizeMessage(s string) string {
	s = ansiRe.ReplaceAllString(s, "")
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '\t' || r == '\n' || printable(r):
			b.WriteRune(r)
		default:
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
		return "the check reported no message"
	}
	return out
}

// validPath reports whether p is a candidate-relative path of the port's shape: '/'-separated, printable, no leading '/', no
// backslash, no empty, '.' or '..' segment. A finding whose path is not is reported without a location rather than a wrong one.
func validPath(p string) bool {
	if p == "" || strings.ContainsRune(p, '\\') || strings.HasPrefix(p, "/") || len(p) > maxMessage {
		return false
	}
	for seg := range strings.SplitSeq(p, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return false
		}
		for _, r := range seg {
			if !printable(r) {
				return false
			}
		}
	}
	return true
}

// fingerprint is a stable identity of a finding across runs on related candidates: the check, the rule, the file and the
// message, never the line. It is 64 printable ASCII characters.
func fingerprint(f finding) string {
	h := sha256.New()
	for _, part := range []string{checkPlaywright, f.rule, f.path, f.message} {
		_, _ = h.Write([]byte(part))
		_, _ = h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))
}

// buildResponse normalises, merges by fingerprint, orders most severe first and counts: unique fingerprints, items ordered by
// severity, the summary counting every merged finding, and the 1024 most severe items when there are more.
func buildResponse(in []finding) *verifierv1.RunResponse {
	seen := map[string]bool{}
	var items []*verifierv1.Finding
	for _, f := range in {
		if len(f.rule) > maxRuleID {
			f.rule = f.rule[:maxRuleID]
		}
		f.message = normalizeMessage(f.message)
		if !validPath(f.path) {
			f.path, f.start, f.end = "", 0, 0
		}
		fp := fingerprint(f)
		if seen[fp] {
			continue
		}
		seen[fp] = true
		item := &verifierv1.Finding{RuleId: f.rule, Severity: f.severity, Message: f.message, Fingerprint: fp}
		if f.path != "" {
			loc := &verifierv1.Location{Path: f.path, StartLine: f.start, EndLine: f.end}
			if loc.StartLine == 0 {
				loc.EndLine = 0
			} else if loc.EndLine < loc.StartLine {
				loc.EndLine = loc.StartLine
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
		if c := int(a.GetLocation().GetStartLine()) - int(b.GetLocation().GetStartLine()); c != 0 {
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
