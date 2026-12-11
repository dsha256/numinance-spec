// Package replay serves recorded, redacted Playwright output to the verifier-playwright provider, so the seeded-defect tests and
// the conformance kit need no browser, no Node and no network (ADR 0015, replay mode). A recording is the JSON report, the exit
// status and the screenshots of one run on one candidate of testdata/candidates, written by testdata/record.sh. It is keyed by
// the digest of the candidate artifact the host verified; a candidate with no recording is UNAVAILABLE, never a pass.
package replay

import (
	"context"
	"crypto/sha256"
	"embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"testing/fstest"

	"github.com/numinance/numinance-spec/plugins/official/verifier-playwright/provider"
	typesv1 "github.com/numinance/numinance-spec/sdk/go/gen/numinance/types/v1"
)

//go:embed recordings
var recordings embed.FS

// The directories the recordings name: record.sh rewrites the work directory to Root and the output directory to OutputDir.
const (
	Root      = "/work"
	OutputDir = "/output"
)

// Runner is a provider.Runner over the embedded recordings.
type Runner struct{}

var _ provider.Runner = Runner{}

type meta struct {
	Check     string `json:"check"`
	Candidate string `json:"candidate"`
	ExitCode  int    `json:"exit_code"`
}

// Run implements provider.Runner. The recorded report is Playwright's own; the provider parses it as it would a live one.
func (Runner) Run(_ context.Context, c provider.Call) (provider.Output, error) {
	sum, ok := strings.CutPrefix(c.CandidateDigest, "sha256:")
	if !ok || len(sum) != 64 {
		return provider.Output{}, fmt.Errorf("%w: not a candidate digest", provider.ErrUnavailable)
	}
	dir := "recordings/" + sum
	raw, err := recordings.ReadFile(dir + "/" + c.Config.Check + ".json")
	if err != nil {
		return provider.Output{}, fmt.Errorf("%w: no recording of this check for this candidate", provider.ErrUnavailable)
	}
	var m meta
	if err := json.Unmarshal(raw, &m); err != nil || m.Check != c.Config.Check {
		return provider.Output{}, fmt.Errorf("%w: the recording is damaged", provider.ErrUnavailable)
	}
	out, err := recordings.ReadFile(dir + "/" + c.Config.Check + ".out")
	if err != nil {
		return provider.Output{}, fmt.Errorf("%w: the recording has no output", provider.ErrUnavailable)
	}
	files, err := screenshots(dir + "/output")
	if err != nil {
		return provider.Output{}, fmt.Errorf("%w: the recording's screenshots cannot be read", provider.ErrUnavailable)
	}
	return provider.Output{Stdout: out, ExitCode: m.ExitCode, Root: Root, OutputDir: OutputDir, Files: files, Replayed: true}, nil
}

// screenshots decodes the base64 text files of dir (name.png.b64) into an in-memory tree of name.png. Recordings hold the images
// as text because neutral roots of this repository carry no binary file.
func screenshots(dir string) (fs.FS, error) {
	out := fstest.MapFS{}
	err := fs.WalkDir(recordings, dir, func(p string, d fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) && p == dir {
			return nil // a recording with no screenshots
		}
		if err != nil || d.IsDir() {
			return err
		}
		name, ok := strings.CutSuffix(p, ".b64")
		if !ok {
			return nil
		}
		raw, err := recordings.ReadFile(p)
		if err != nil {
			return err
		}
		img, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(raw)))
		if err != nil {
			return err
		}
		out[strings.TrimPrefix(name, dir+"/")] = &fstest.MapFile{Data: img}
		return nil
	})
	return out, err
}

// Candidate names of the recordings, the labels testdata/record.sh hashes. Crashing and Malformed are written by hand.
const (
	Clean     = "clean"
	Seeded    = "seeded"
	Skipped   = "skipped"
	Crashing  = "crashing"
	Malformed = "malformed"
)

// CandidateRef is the reference of the named candidate: its digest is the one a recording is keyed by (the sha256 of
// "kit-candidate:" and the name).
func CandidateRef(name string) *typesv1.Reference {
	sum := sha256.Sum256([]byte("kit-candidate:" + name))
	return &typesv1.Reference{ArtifactRef: "candidate/" + name, Sha256: &typesv1.Digest{Value: "sha256:" + hex.EncodeToString(sum[:])}, ArtifactType: "candidate"}
}
