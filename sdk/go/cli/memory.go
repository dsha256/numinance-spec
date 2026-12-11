package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const memoryUsage = `usage: numi memory list [flags]

Lists the repository memory: the entries in .numinance/memory/ of a checkout, one markdown file each, with their state.
An entry is live until its lifetime ends (from the later of created and confirmed; an own expires only shortens it),
expired after, and invalid when it is not the entry format. Memory is advisory and untrusted, and changes only by pull
request. Exits 3 when an entry is invalid.

  --repo DIR        the checkout (default .)
  --ttl-days N      the lifetime of an entry in days (default 90, at most 365)
  --json            print one JSON object
`

// Bounds and format of a repository memory entry. They match the engine's reader (internal/knowledge/domain/memory.go), which
// this open build cannot import.
const (
	memoryDir           = ".numinance/memory"
	memoryDefaultTTL    = 90
	memoryMaxTTL        = 365
	memoryMaxEntryBytes = 16 << 10
	memoryMaxFiles      = 256
	memoryMaxValue      = 256
	memoryClockSkew     = 24 * time.Hour
)

var memoryIDRe = regexp.MustCompile(`^mem_[0-9a-f]{32}$`)

// memoryRow is one listed entry. Reason names the rule an invalid entry breaks, never its text.
type memoryRow struct {
	File        string `json:"file"`
	State       string `json:"state"`
	ID          string `json:"id,omitempty"`
	Created     string `json:"created,omitempty"`
	Expires     string `json:"expires,omitempty"`
	ConfirmedBy string `json:"confirmed_by,omitempty"`
	// Summary is the first line of the body, escaped by clean: untrusted text, printed between double quotes only.
	Summary string `json:"summary,omitempty"`
	Reason  string `json:"reason,omitempty"`
}

// RunMemory runs "numi memory ...": args are the arguments after "memory": "list" and "propose".
func RunMemory(_ context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 && args[0] == "propose" {
		return proposeMemory(args[1:], stdout, stderr)
	}
	if len(args) == 0 || args[0] != "list" {
		_, _ = fmt.Fprint(stderr, memoryUsage+"\n"+memoryProposeUsage)
		return ExitUsage
	}
	fl := flag.NewFlagSet("numi memory list", flag.ContinueOnError)
	fl.SetOutput(io.Discard)
	repo := fl.String("repo", ".", "")
	ttlDays := fl.Int("ttl-days", memoryDefaultTTL, "")
	asJSON := fl.Bool("json", false, "")
	if err := fl.Parse(args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			_, _ = fmt.Fprint(stdout, memoryUsage)
			return ExitOK
		}
		_, _ = fmt.Fprintf(stderr, "numi memory list: %s\n%s", clean(err.Error(), maxMessageRunes), memoryUsage)
		return ExitUsage
	}
	if fl.NArg() != 0 || *ttlDays < 1 || *ttlDays > memoryMaxTTL {
		_, _ = fmt.Fprintf(stderr, "numi memory list: unexpected arguments or a lifetime outside 1 to %d days\n%s", memoryMaxTTL, memoryUsage)
		return ExitUsage
	}
	rows, err := listMemory(*repo, time.Duration(*ttlDays)*24*time.Hour, time.Now().UTC())
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "numi memory list: %s\n", printable(err))
		return exitOf(err)
	}
	invalid := 0
	for _, r := range rows {
		if r.State == "invalid" {
			invalid++
		}
	}
	if *asJSON {
		if err := json.NewEncoder(stdout).Encode(map[string]any{"ok": invalid == 0, "entries": rows}); err != nil {
			_, _ = fmt.Fprintf(stderr, "numi memory list: the report cannot be encoded: %v\n", err)
			return ExitInternal
		}
	} else {
		printMemory(stdout, rows)
	}
	if invalid > 0 {
		return ExitInvalid
	}
	return ExitOK
}

func printMemory(w io.Writer, rows []memoryRow) {
	if len(rows) == 0 {
		_, _ = fmt.Fprintln(w, "no repository memory entries")
		return
	}
	for _, r := range rows {
		if r.State == "invalid" {
			_, _ = fmt.Fprintf(w, "INVALID  %s: %s\n", quote(r.File), r.Reason)
			continue
		}
		by := ""
		if r.ConfirmedBy != "" {
			by = " confirmed by " + quote(r.ConfirmedBy)
		}
		_, _ = fmt.Fprintf(w, "%-8s %s %s expires %s%s: %s\n", strings.ToUpper(r.State), r.ID, quote(r.File), r.Expires, by, `"`+r.Summary+`"`)
	}
}

// listMemory reads the memory directory of repo. A missing directory is no entries.
func listMemory(repo string, ttl time.Duration, now time.Time) ([]memoryRow, error) {
	dir := filepath.Join(repo, filepath.FromSlash(memoryDir))
	for _, p := range []string{filepath.Join(repo, ".numinance"), dir} {
		st, err := os.Lstat(p)
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		if err != nil || !st.IsDir() {
			return nil, safeErrorf(KindInvalid, "%s is not a directory", quote(p))
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, safeErrorf(KindUnavailable, "the memory directory %s cannot be read", quote(dir))
	}
	var rows []memoryRow
	seen := map[string]bool{}
	for _, e := range entries {
		if len(rows) == memoryMaxFiles {
			break
		}
		if !e.Type().IsRegular() || !strings.HasSuffix(e.Name(), ".md") {
			continue
		}
		r := memoryRow{File: e.Name()}
		b, err := readBounded(filepath.Join(dir, e.Name()), memoryMaxEntryBytes)
		if err != nil {
			r.State, r.Reason = "invalid", "unreadable, or over 16384 bytes"
			rows = append(rows, r)
			continue
		}
		r = parseMemoryRow(r, b, ttl, now)
		if r.State != "invalid" && seen[r.ID] {
			r.State, r.Reason = "invalid", "the id of an earlier entry"
		}
		seen[r.ID] = true
		rows = append(rows, r)
	}
	slices.SortStableFunc(rows, func(a, b memoryRow) int { return strings.Compare(a.File, b.File) })
	return rows, nil
}

// parseMemoryRow parses one entry with the engine's rules: a flat front matter of the keys id, created, expires, confirmed and
// confirmed_by, then a non-empty body.
func parseMemoryRow(r memoryRow, b []byte, ttl time.Duration, now time.Time) memoryRow {
	bad := func(reason string) memoryRow { r.State, r.Reason = "invalid", reason; return r }
	if !utf8.Valid(b) {
		return bad("not UTF-8 text")
	}
	text := strings.ReplaceAll(string(b), "\r\n", "\n")
	rest, ok := strings.CutPrefix(text, "---\n")
	if !ok {
		return bad("no front matter")
	}
	front, body, ok := strings.Cut(rest, "\n---\n")
	if !ok {
		if front, ok = strings.CutSuffix(rest, "\n---"); !ok {
			return bad("the front matter does not end")
		}
	}
	values := map[string]string{}
	for line := range strings.SplitSeq(front, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		key, raw, ok := strings.Cut(line, ":")
		if !ok || !slices.Contains([]string{"id", "created", "expires", "confirmed", "confirmed_by"}, key) {
			return bad("a key other than id, created, expires, confirmed, confirmed_by")
		}
		if _, dup := values[key]; dup {
			return bad("a key named twice")
		}
		v := strings.TrimSpace(raw)
		if strings.HasPrefix(v, `"`) {
			u, err := strconv.Unquote(v)
			if err != nil {
				return bad("a malformed quoted value")
			}
			v = u
		}
		if len(v) > memoryMaxValue || strings.IndexFunc(v, func(c rune) bool {
			return c != ' ' && !unicode.In(c, unicode.L, unicode.M, unicode.N, unicode.P, unicode.S)
		}) >= 0 {
			return bad("a value that is not one printable line")
		}
		values[key] = v
	}
	if !memoryIDRe.MatchString(values["id"]) {
		return bad("the id is not mem_ and 32 lower case hex digits")
	}
	r.ID, r.ConfirmedBy = values["id"], values["confirmed_by"]
	created, ok := memoryTime(values["created"])
	if !ok || created.IsZero() {
		return bad("no created date, or not RFC 3339 or YYYY-MM-DD")
	}
	expires, ok1 := memoryTime(values["expires"])
	confirmed, ok2 := memoryTime(values["confirmed"])
	if !ok1 || !ok2 {
		return bad("a date that is not RFC 3339 or YYYY-MM-DD")
	}
	if confirmed.IsZero() != (r.ConfirmedBy == "") {
		return bad("confirmed and confirmed_by are not named together")
	}
	if !expires.IsZero() && !expires.After(created) {
		return bad("expires is not after created")
	}
	anchor := created
	if confirmed.After(anchor) {
		anchor = confirmed
	}
	if anchor.After(now.Add(memoryClockSkew)) {
		return bad("dated in the future")
	}
	end := anchor.Add(ttl)
	if !expires.IsZero() && expires.Before(end) {
		end = expires
	}
	summary := ""
	for l := range strings.SplitSeq(body, "\n") {
		if s := strings.TrimSpace(l); s != "" {
			summary = s
			break
		}
	}
	if summary == "" {
		return bad("no body")
	}
	r.Created, r.Expires, r.Summary = created.Format(time.RFC3339), end.Format(time.RFC3339), clean(summary, maxFieldRunes)
	r.State = "live"
	if !now.Before(end) {
		r.State = "expired"
	}
	return r
}

// memoryTime parses an RFC 3339 time or a date; an empty value is the zero time.
func memoryTime(v string) (time.Time, bool) {
	if v == "" {
		return time.Time{}, true
	}
	for _, layout := range []string{time.RFC3339, time.DateOnly} {
		if t, err := time.Parse(layout, v); err == nil {
			return t.UTC(), true
		}
	}
	return time.Time{}, false
}
