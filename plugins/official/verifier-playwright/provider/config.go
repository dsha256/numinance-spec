package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"time"
)

// The one check of the provider.
const checkPlaywright = "playwright"

// Limits of one call: what the provider reads and runs is untrusted and bounded before use.
const (
	maxConfigBytes     = 64 << 10
	maxSettingsBytes   = 32 << 10
	maxCandidateBytes  = 64 << 20
	maxOutputBytes     = 8 << 20
	maxScreenshots     = 32
	maxScreenshotBytes = 8 << 20
	defaultTimeout     = 5 * time.Minute
	maxTimeout         = 10 * time.Minute
)

// Errors the Run handler maps to a status of the port.
var (
	// ErrUnavailable: the check cannot start (tool not installed, nested sandbox not available, no recording).
	ErrUnavailable = errors.New("the check cannot start")
	// ErrCrashed: the check crashed, timed out or cannot complete.
	ErrCrashed = errors.New("the check did not complete")
	// ErrTooLarge: the tool output or a screenshot is over the limit; it is never truncated to continue.
	ErrTooLarge = errors.New("the tool output is over the limit")
	// ErrCandidate: the candidate artifact is not one the provider accepts.
	ErrCandidate = errors.New("the candidate artifact is not acceptable")
)

// Config is the configuration a config_ref names: the only configuration the check honours. Settings is the text of the
// Playwright configuration file (an ES module); the provider writes it under a name of its own, so no configuration file of the
// candidate is read.
type Config struct {
	Check          string `json:"check"`
	Settings       string `json:"settings"`
	TimeoutSeconds int    `json:"timeout_seconds,omitempty"`
}

// ParseConfig decodes and validates config bytes: strict fields, bounded sizes.
func ParseConfig(b []byte) (Config, error) {
	var c Config
	if len(b) > maxConfigBytes {
		return c, fmt.Errorf("config is %d bytes, the limit is %d", len(b), maxConfigBytes)
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		return c, fmt.Errorf("config: %w", err)
	}
	if dec.More() {
		return c, errors.New("config: trailing data")
	}
	if len(c.Settings) > maxSettingsBytes || c.TimeoutSeconds < 0 || time.Duration(c.TimeoutSeconds)*time.Second > maxTimeout {
		return c, errors.New("config: settings or timeout out of bounds")
	}
	return c, nil
}

// Timeout is the bound of the tool run.
func (c Config) Timeout() time.Duration {
	if c.TimeoutSeconds == 0 {
		return defaultTimeout
	}
	return time.Duration(c.TimeoutSeconds) * time.Second
}

// Call is one run as the Run handler asks the Runner for it.
type Call struct {
	Config Config
	// CandidateDigest is the sha256 digest ("sha256:...") of the candidate artifact the host verified.
	CandidateDigest string
	// Fetch returns the candidate artifact bytes; a replaying Runner never calls it.
	Fetch func(context.Context) ([]byte, error)
}

// Output is what a run produced.
type Output struct {
	// Stdout is the JSON report Playwright wrote, at most maxOutputBytes.
	Stdout []byte
	// ExitCode is the tool's exit status.
	ExitCode int
	// Root is the directory the candidate tree was in when the tool ran; the parser makes report paths relative to it.
	Root string
	// OutputDir is the directory the tool wrote its attachments to; Files is rooted at it, and an attachment outside it is ignored.
	OutputDir string
	// Files reads the attachments the tool wrote (the screenshots); nil when there are none to read.
	Files fs.FS
	// Replayed is true when a recorded output stood in for the tool.
	Replayed bool
}

// Runner runs the check on a candidate. ExecRunner runs Playwright in a nested sandbox; the replay Runner (package replay)
// serves recorded output for the seeded-defect tests.
type Runner interface {
	Run(ctx context.Context, c Call) (Output, error)
}
