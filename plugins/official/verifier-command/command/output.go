package command

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	verifierv1 "github.com/numinance/numinance-spec/sdk/go/gen/numinance/ports/verifier/v1"
	typesv1 "github.com/numinance/numinance-spec/sdk/go/gen/numinance/types/v1"
)

// MaxOutputBytes bounds what a command may print or report; more is refused, never truncated to continue.
const MaxOutputBytes = 8 << 20

// ErrOutput is the error of output the provider cannot accept: a crash (a signal, a non-zero exit with nothing to show for it,
// a report with no test), a report that does not parse or declares a DOCTYPE or an entity. The call ends FAILED.
var ErrOutput = errors.New("the command's output is not a result")

// ErrTimeout is the error of a command that did not end within its template's timeout_seconds; the call ends TIMEOUT.
var ErrTimeout = errors.New("the command did not end within its timeout")

// ErrTooLarge is the error of output over MaxOutputBytes; the call ends LIMIT_EXCEEDED.
var ErrTooLarge = errors.New("the command's output is over the limit")

// Result is what a command produced: its exit status, standard output and, for an output_path template, the report file.
type Result struct {
	ExitCode int
	Stdout   []byte
	Report   []byte
}

// Raw is the output the parser reads: the report file when the template names one, else standard output.
func (r Result) Raw(cmd Command) []byte {
	if len(cmd.Output) > 0 {
		return r.Report
	}
	return r.Stdout
}

// Parsed is the findings of one run and the test counts of its report (nil when the shape counts no tests).
type Parsed struct {
	Findings                 []Finding
	TestsPassed, TestsFailed *uint32
}

// ParseOutput reads a result in the declared output shape. Findings are results, not failures; a crash is ErrOutput.
func ParseOutput(check string, shape verifierv1.OutputShape, cmd Command, r Result) (Parsed, error) {
	if r.ExitCode < 0 {
		return Parsed{}, fmt.Errorf("%w: a signal ended the command", ErrOutput)
	}
	switch shape {
	case verifierv1.OutputShape_OUTPUT_SHAPE_EXIT_CODE:
		if r.ExitCode == 0 {
			return Parsed{}, nil
		}
		return Parsed{Findings: []Finding{{
			Rule: check + "/exit-status", Severity: typesv1.FindingSeverity_FINDING_SEVERITY_HIGH,
			Message: "the command exited with status " + strconv.Itoa(r.ExitCode),
		}}}, nil
	case verifierv1.OutputShape_OUTPUT_SHAPE_JUNIT_XML:
		p, err := parseJUnit(check, r.Raw(cmd))
		if err != nil {
			return Parsed{}, err
		}
		if r.ExitCode != 0 && len(p.Findings) == 0 {
			return Parsed{}, fmt.Errorf("%w: a non-zero exit with no failed test", ErrOutput)
		}
		return p, nil
	}
	return Parsed{}, fmt.Errorf("%w: no such output shape", ErrOutput)
}

// parseJUnit reads a JUnit XML report. encoding/xml expands no external entity and includes nothing; a DOCTYPE or a processing
// instruction other than the XML declaration is refused outright, and a report with no test case verified nothing.
func parseJUnit(check string, out []byte) (Parsed, error) {
	if len(out) > MaxOutputBytes {
		return Parsed{}, fmt.Errorf("%w: the report is over the limit", ErrOutput)
	}
	dec := xml.NewDecoder(bytes.NewReader(out))
	dec.Strict = true
	var (
		found          []Finding
		cases, failed  uint32
		current        *Finding
		inCase, marked bool
		depth          int
		text           strings.Builder
	)
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return Parsed{}, fmt.Errorf("%w: %w", ErrOutput, err)
		}
		switch t := tok.(type) {
		case xml.Directive:
			return Parsed{}, fmt.Errorf("%w: a DOCTYPE or entity declaration", ErrOutput)
		case xml.ProcInst:
			if t.Target != "xml" {
				return Parsed{}, fmt.Errorf("%w: a processing instruction", ErrOutput)
			}
		case xml.StartElement:
			depth++
			if depth > 64 {
				return Parsed{}, fmt.Errorf("%w: nested too deep", ErrOutput)
			}
			switch t.Name.Local {
			case "testcase":
				inCase, marked = true, false
				cases++
				current = &Finding{Path: attr(t, "file"), Start: lineAttr(t), Message: strings.TrimSpace(attr(t, "classname") + " " + attr(t, "name"))}
				current.End = current.Start
			case "failure", "error":
				if inCase && !marked {
					marked = true
					failed++
					current.Rule = check + "/test-" + map[string]string{"failure": "failed", "error": "error"}[t.Name.Local]
					current.Severity = typesv1.FindingSeverity_FINDING_SEVERITY_HIGH
					if m := attr(t, "message"); m != "" {
						current.Message += ": " + m
					}
					text.Reset()
				}
			}
		case xml.CharData:
			if marked && text.Len() < maxMessage {
				text.Write(t)
			}
		case xml.EndElement:
			depth--
			if t.Name.Local == "testcase" && inCase {
				if marked {
					if extra := strings.TrimSpace(text.String()); extra != "" {
						current.Message += "\n" + extra
					}
					found = append(found, *current)
				}
				inCase = false
			}
		}
	}
	if cases == 0 {
		return Parsed{}, fmt.Errorf("%w: the report holds no test case", ErrOutput)
	}
	passed := cases - failed
	return Parsed{Findings: found, TestsPassed: &passed, TestsFailed: &failed}, nil
}

func attr(t xml.StartElement, name string) string {
	for _, a := range t.Attr {
		if a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}

func lineAttr(t xml.StartElement) uint32 {
	n, err := strconv.ParseUint(attr(t, "line"), 10, 32)
	if err != nil {
		return 0
	}
	return uint32(n)
}
