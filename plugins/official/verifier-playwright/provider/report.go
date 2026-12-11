package provider

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"strings"

	"github.com/numinance/numinance-spec/plugins/official/verifier-playwright/catalog"
	typesv1 "github.com/numinance/numinance-spec/sdk/go/gen/numinance/types/v1"
)

// errParse is the error of output that is not what the tool prints: the call ends FAILED, never SUCCEEDED with a guess.
var errParse = errors.New("the tool output cannot be parsed")

// maxSuiteDepth bounds the nesting of describe blocks the parser follows: a deeper report is refused, never read in part.
const maxSuiteDepth = 32

const (
	sevMedium = typesv1.FindingSeverity_FINDING_SEVERITY_MEDIUM
	sevHigh   = typesv1.FindingSeverity_FINDING_SEVERITY_HIGH
)

// The JSON report of Playwright Test (reporter "json", types/testReporter.d.ts JSONReport), reduced to what the check reads.
// Unknown fields are ignored: the report carries the whole resolved configuration, which changes between Playwright versions
// and says nothing the check uses.
type jsonReport struct {
	Config *struct {
		RootDir string `json:"rootDir"`
	} `json:"config"`
	Suites []jsonSuite `json:"suites"`
	Errors []jsonError `json:"errors"`
	Stats  *jsonStats  `json:"stats"`
}

type jsonStats struct {
	Expected   *uint32 `json:"expected"`
	Unexpected *uint32 `json:"unexpected"`
	Flaky      *uint32 `json:"flaky"`
	Skipped    *uint32 `json:"skipped"`
}

type jsonSuite struct {
	Title  string      `json:"title"`
	File   string      `json:"file"`
	Specs  []jsonSpec  `json:"specs"`
	Suites []jsonSuite `json:"suites"`
}

type jsonSpec struct {
	Title string     `json:"title"`
	File  string     `json:"file"`
	Line  int        `json:"line"`
	Tests []jsonTest `json:"tests"`
}

type jsonTest struct {
	ProjectName string           `json:"projectName"`
	Status      string           `json:"status"`
	Annotations []jsonAnnotation `json:"annotations"`
	Results     []jsonResult     `json:"results"`
}

type jsonAnnotation struct {
	Type     string        `json:"type"`
	Location *jsonLocation `json:"location"`
}

type jsonLocation struct {
	File string `json:"file"`
	Line int    `json:"line"`
}

type jsonResult struct {
	Status      string           `json:"status"`
	Errors      []jsonError      `json:"errors"`
	Attachments []jsonAttachment `json:"attachments"`
}

type jsonError struct {
	Message  string        `json:"message"`
	Location *jsonLocation `json:"location"`
}

type jsonAttachment struct {
	Name        string `json:"name"`
	Path        string `json:"path"`
	ContentType string `json:"contentType"`
}

// screenshot is one image the tool captured: its path relative to the output directory and the digest of its bytes.
type screenshot struct {
	name   string
	sha256 string
}

// parsed is what the check read from one report.
type parsed struct {
	findings    []finding
	passed      uint32
	failed      uint32
	screenshots []screenshot
}

// directiveTypes are the annotations that switch a test off or invert its outcome. The candidate sets them in its own test
// code, and Playwright has no flag to ignore them, so each is reported as a finding (verifier.proto, Configuration).
//
//nolint:gochecknoglobals // a constant table
var directiveTypes = map[string]string{"skip": "playwright-skip", "fixme": "playwright-fixme", "fail": "playwright-fail"}

// parseReport reads a Playwright JSON report. The report is untrusted: it is decoded once with no trailing data, its counts
// must agree with the tests it lists, and a report that does not is refused. A screenshot is read through out.Files only inside
// the output directory, at most maxScreenshotBytes each and maxScreenshots in all.
func parseReport(out Output) (parsed, error) {
	var r jsonReport
	dec := json.NewDecoder(bytes.NewReader(out.Stdout))
	if err := dec.Decode(&r); err != nil {
		return parsed{}, fmt.Errorf("%w: %w", errParse, err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return parsed{}, fmt.Errorf("%w: trailing data", errParse)
	}
	if r.Config == nil || r.Stats == nil || r.Stats.Expected == nil || r.Stats.Unexpected == nil || r.Stats.Flaky == nil || r.Stats.Skipped == nil {
		return parsed{}, fmt.Errorf("%w: not a Playwright JSON report", errParse)
	}
	p := parsed{}
	testDir := relativeTo(out.Root, r.Config.RootDir)
	var counts [4]uint32 // expected, unexpected, flaky, skipped
	var walk func(s jsonSuite, depth int) error
	walk = func(s jsonSuite, depth int) error {
		if depth > maxSuiteDepth {
			return fmt.Errorf("%w: suites nested deeper than %d", errParse, maxSuiteDepth)
		}
		for _, sp := range s.Specs {
			if err := p.spec(out, testDir, s, sp, &counts); err != nil {
				return err
			}
		}
		for _, c := range s.Suites {
			if err := walk(c, depth+1); err != nil {
				return err
			}
		}
		return nil
	}
	for _, s := range r.Suites {
		if err := walk(s, 1); err != nil {
			return parsed{}, err
		}
	}
	if counts != [4]uint32{*r.Stats.Expected, *r.Stats.Unexpected, *r.Stats.Flaky, *r.Stats.Skipped} {
		return parsed{}, fmt.Errorf("%w: the stats do not count the tests the report lists", errParse)
	}
	for _, e := range r.Errors {
		p.findings = append(p.findings, finding{rule: catalog.RuleRunError, severity: sevHigh, message: e.Message})
	}
	p.passed, p.failed = counts[0]+counts[2], counts[1]
	if counts[0]+counts[1]+counts[2] == 0 {
		p.findings = append(p.findings, finding{rule: catalog.RuleNoTests, severity: sevHigh, message: "the run ran no test, so it verified nothing"})
	}
	return p, nil
}

// spec reads the tests of one spec into findings, counts and screenshots.
func (p *parsed) spec(out Output, testDir string, s jsonSuite, sp jsonSpec, counts *[4]uint32) error {
	file := sp.File
	if file == "" {
		file = s.File
	}
	loc := joinPath(testDir, file)
	for _, t := range sp.Tests {
		title := sp.Title
		if t.ProjectName != "" {
			title += " [" + t.ProjectName + "]"
		}
		switch t.Status {
		case "expected":
			counts[0]++
		case "unexpected":
			counts[1]++
			p.findings = append(p.findings, finding{rule: catalog.RuleTestFailed, severity: sevHigh, path: loc, start: uintOf(sp.Line), end: uintOf(sp.Line), message: title + ": " + firstError(t)})
		case "flaky":
			counts[2]++
			p.findings = append(p.findings, finding{rule: catalog.RuleTestFlaky, severity: sevMedium, path: loc, start: uintOf(sp.Line), end: uintOf(sp.Line), message: title + ": failed, then passed on a retry"})
		case "skipped":
			counts[3]++
		default:
			return fmt.Errorf("%w: a test status the report format does not have", errParse)
		}
		for _, a := range t.Annotations {
			name, ok := directiveTypes[a.Type]
			if !ok {
				continue
			}
			at, line := loc, sp.Line
			if a.Location != nil {
				at, line = relativeTo(out.Root, a.Location.File), a.Location.Line
			}
			p.findings = append(p.findings, finding{
				rule: "numinance.directive/" + name, severity: sevMedium, path: at, start: uintOf(line), end: uintOf(line),
				message: fmt.Sprintf("%s: the candidate marks the test %s, which Playwright cannot be told to ignore", title, a.Type),
			})
		}
		for _, r := range t.Results {
			for _, a := range r.Attachments {
				if err := p.attach(out, a); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// attach records a PNG screenshot the tool wrote inside the output directory. An attachment of another type, without a path or
// outside the output directory is not a screenshot of this run and is ignored; one that cannot be read, or is over a bound, fails
// the call, because a receipt that silently leaves out an image would misstate what was captured.
func (p *parsed) attach(out Output, a jsonAttachment) error {
	if a.ContentType != "image/png" || a.Path == "" || out.Files == nil || out.OutputDir == "" {
		return nil
	}
	name, ok := strings.CutPrefix(a.Path, strings.TrimSuffix(out.OutputDir, "/")+"/")
	if !ok || !fs.ValidPath(name) || len(name) > 256 {
		return nil
	}
	if len(p.screenshots) == maxScreenshots {
		return fmt.Errorf("%w: more than %d screenshots", ErrTooLarge, maxScreenshots)
	}
	f, err := out.Files.Open(name)
	if err != nil {
		return fmt.Errorf("%w: screenshot: %w", ErrCrashed, err)
	}
	defer func() { _ = f.Close() }()
	if st, err := f.Stat(); err != nil || !st.Mode().IsRegular() {
		return fmt.Errorf("%w: a screenshot is not a regular file", ErrCrashed)
	}
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(f, maxScreenshotBytes+1))
	if err != nil {
		return fmt.Errorf("%w: screenshot: %w", ErrCrashed, err)
	}
	if n > maxScreenshotBytes {
		return fmt.Errorf("%w: a screenshot is over %d bytes", ErrTooLarge, maxScreenshotBytes)
	}
	p.screenshots = append(p.screenshots, screenshot{name: name, sha256: "sha256:" + hex.EncodeToString(h.Sum(nil))})
	return nil
}

// firstError is the first error message of the last result of a test, the one that decided its status.
func firstError(t jsonTest) string {
	for i := len(t.Results) - 1; i >= 0; i-- {
		for _, e := range t.Results[i].Errors {
			if strings.TrimSpace(e.Message) != "" {
				return e.Message
			}
		}
	}
	return "the test did not have the expected outcome"
}

// relativeTo makes an absolute path the tool printed relative to the candidate root; "" when it is not under it.
func relativeTo(root, p string) string {
	if root == "" {
		return ""
	}
	if p == root {
		return "."
	}
	rel, ok := strings.CutPrefix(p, strings.TrimSuffix(root, "/")+"/")
	if !ok {
		return ""
	}
	return rel
}

// joinPath joins the test directory and a spec file relative to it; "" when the test directory is not inside the candidate.
func joinPath(testDir, file string) string {
	if testDir == "" || file == "" {
		return ""
	}
	return path.Join(testDir, file)
}

func uintOf(n int) uint32 {
	if n < 0 || n > 1<<31 {
		return 0
	}
	return uint32(n) //nolint:gosec // bounded above
}
