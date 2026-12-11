package provider

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"testing/fstest"
)

// report builds a JSON report with the given suites and stats.
func report(suites, stats string) []byte {
	return []byte(`{"config":{"rootDir":"/work/tests"},"suites":[` + suites + `],"errors":[],"stats":` + stats + `}`)
}

func suite(specs string) string {
	return `{"title":"a.spec.ts","file":"a.spec.ts","specs":[` + specs + `]}`
}

func spec(status, attachments string) string {
	return `{"title":"t","file":"a.spec.ts","line":3,"tests":[{"projectName":"chromium","status":"` + status + `","annotations":[],"results":[{"status":"failed","errors":[],"attachments":[` + attachments + `]}]}]}`
}

const oneFailed = `{"expected":0,"unexpected":1,"flaky":0,"skipped":0}`

func TestParseReport_RefusesWhatIsNotAConsistentReport(t *testing.T) {
	deep := suite(spec("unexpected", ""))
	for range maxSuiteDepth {
		deep = `{"title":"d","file":"a.spec.ts","specs":[],"suites":[` + deep + `]}`
	}
	tests := map[string][]byte{
		"not JSON":                   []byte("Error: no tests"),
		"trailing data":              append(report(suite(spec("unexpected", "")), oneFailed), []byte(" {}")...),
		"no stats":                   []byte(`{"config":{"rootDir":"/work/tests"},"suites":[]}`),
		"a stat missing":             report("", `{"expected":0,"unexpected":0,"flaky":0}`),
		"stats that hide a failure":  report(suite(spec("unexpected", "")), `{"expected":1,"unexpected":0,"flaky":0,"skipped":0}`),
		"a status the format lacks":  report(suite(spec("passed", "")), oneFailed),
		"suites nested past the cap": report(deep, oneFailed),
	}
	for name, raw := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := parseReport(Output{Stdout: raw, Root: "/work"}); !errors.Is(err, errParse) {
				t.Errorf("parseReport(%s) error = %v, want errParse", name, err)
			}
		})
	}
}

func TestParseReport_ARunWithNoTestIsAFinding(t *testing.T) {
	got, err := parseReport(Output{Stdout: report("", `{"expected":0,"unexpected":0,"flaky":0,"skipped":0}`), Root: "/work"})
	if err != nil || len(got.findings) != 1 || got.findings[0].rule != "playwright/no-tests" || got.findings[0].severity != sevHigh {
		t.Errorf("parseReport(no tests) = %+v, %v, want one high playwright/no-tests finding", got, err)
	}
}

func TestParseReport_AFlakyTestCountsAsPassedAndIsAFinding(t *testing.T) {
	got, err := parseReport(Output{Stdout: report(suite(spec("flaky", "")), `{"expected":0,"unexpected":0,"flaky":1,"skipped":0}`), Root: "/work"})
	if err != nil || got.passed != 1 || got.failed != 0 || len(got.findings) != 1 || got.findings[0].rule != "playwright/test-flaky" {
		t.Errorf("parseReport(flaky) = %+v, %v, want one passed test and a playwright/test-flaky finding", got, err)
	}
}

func TestParseReport_Screenshots(t *testing.T) {
	files := fstest.MapFS{"t/shot.png": {Data: []byte("png")}, "t/big.png": {Data: make([]byte, maxScreenshotBytes+1)}}
	att := func(path, typ string) string {
		return fmt.Sprintf(`{"name":"screenshot","contentType":%q,"path":%q}`, typ, path)
	}
	tests := []struct {
		name    string
		atts    string
		want    int
		wantErr error
	}{
		{name: "a PNG in the output directory is digested", atts: att("/output/t/shot.png", "image/png"), want: 1},
		{name: "an attachment outside the output directory is ignored", atts: att("/work/tests/secret.png", "image/png"), want: 0},
		{name: "a parent segment is ignored", atts: att("/output/../work/x.png", "image/png"), want: 0},
		{name: "another content type is ignored", atts: att("/output/t/shot.png", "text/markdown"), want: 0},
		{name: "a screenshot the run did not write fails the call", atts: att("/output/t/missing.png", "image/png"), wantErr: ErrCrashed},
		{name: "a screenshot over the bound fails the call", atts: att("/output/t/big.png", "image/png"), wantErr: ErrTooLarge},
		{name: "more screenshots than the bound fails the call", atts: strings.TrimSuffix(strings.Repeat(att("/output/t/shot.png", "image/png")+",", maxScreenshots+1), ","), wantErr: ErrTooLarge},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseReport(Output{Stdout: report(suite(spec("unexpected", tt.atts)), oneFailed), Root: "/work", OutputDir: "/output", Files: files})
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Errorf("parseReport error = %v, want %v", err, tt.wantErr)
				}
				return
			}
			if err != nil || len(got.screenshots) != tt.want {
				t.Fatalf("parseReport = %+v, %v, want %d screenshots", got.screenshots, err, tt.want)
			}
			if tt.want == 1 && (got.screenshots[0].name != "t/shot.png" || !strings.HasPrefix(got.screenshots[0].sha256, "sha256:")) {
				t.Errorf("screenshot = %+v, want t/shot.png by digest", got.screenshots[0])
			}
		})
	}
}

func TestParseReport_APathOutsideTheCandidateHasNoLocation(t *testing.T) {
	raw := []byte(`{"config":{"rootDir":"/elsewhere/tests"},"suites":[` + suite(spec("unexpected", "")) + `],"errors":[],"stats":` + oneFailed + `}`)
	got, err := parseReport(Output{Stdout: raw, Root: "/work"})
	if err != nil || len(got.findings) != 1 || got.findings[0].path != "" {
		t.Errorf("parseReport(rootDir outside the candidate) = %+v, %v, want a finding with no location", got.findings, err)
	}
}

func TestNormalizeMessage_DropsColourAndBoundsTheText(t *testing.T) {
	if got := normalizeMessage("\x1b[2mexpect(\x1b[22m\x1b[31mlocator\x1b[39m)\x07"); got != "expect(locator)�" {
		t.Errorf("normalizeMessage = %q, want the text without colour and the bell replaced", got)
	}
	if got := normalizeMessage(strings.Repeat("é", 600)); len(got) > maxMessage {
		t.Errorf("normalizeMessage(1200 bytes) = %d bytes, want at most %d", len(got), maxMessage)
	}
}
