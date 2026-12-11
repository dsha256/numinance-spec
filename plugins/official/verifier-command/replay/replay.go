// Package replay serves recorded command output to the command verifiers, so the conformance kit and the V1-AO tests need no
// tool, no network and no remote machine (ADR 0015, replay mode). A recording is keyed by the digest of the candidate the host
// verified and by the check; a candidate with no recording is UNAVAILABLE, never a pass. FakeRemote answers a remote run from
// the same recordings, keyed by a marker file of the synced tree.
package replay

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"

	"github.com/numinance/numinance-spec/plugins/official/verifier-command/command"
	"github.com/numinance/numinance-spec/plugins/official/verifier-command/provider"
	"github.com/numinance/numinance-spec/plugins/official/verifier-command/remote"
	typesv1 "github.com/numinance/numinance-spec/sdk/go/gen/numinance/types/v1"
)

// Candidate names of the recordings.
const (
	Clean      = "clean"
	Seeded     = "seeded"
	Suppressed = "suppressed"
	Crashing   = "crashing"
	Malformed  = "malformed"
)

// Check is the check the recordings are of: a JUnit-reporting test run.
const Check = "unit-tests"

// SeededTest and SeededFile are the failing test of the seeded candidate.
const (
	SeededTest = "shop.pricing test_discount_never_negative"
	SeededFile = "shop/pricing_test.py"
)

type recording struct {
	exit   int
	report string
}

//nolint:gochecknoglobals // read-only table of recordings
var recordings = map[string]recording{
	Clean:  {0, `<?xml version="1.0" encoding="utf-8"?><testsuites><testsuite name="unit" tests="2"><testcase classname="shop.pricing" name="test_total" file="shop/pricing_test.py" line="4"/><testcase classname="shop.pricing" name="test_discount_never_negative" file="shop/pricing_test.py" line="9"/></testsuite></testsuites>`},
	Seeded: {1, `<?xml version="1.0" encoding="utf-8"?><testsuites><testsuite name="unit" tests="2" failures="1"><testcase classname="shop.pricing" name="test_total" file="shop/pricing_test.py" line="4"/><testcase classname="shop.pricing" name="test_discount_never_negative" file="shop/pricing_test.py" line="9"><failure message="assert -5 &gt;= 0">AssertionError</failure></testcase></testsuite></testsuites>`},
	// The suppressed candidate marks its failing test skipped in-tree; the template's runner is told to run skipped tests, so the
	// recorded report still fails it.
	Suppressed: {1, `<?xml version="1.0" encoding="utf-8"?><testsuites><testsuite name="unit" tests="1" failures="1"><testcase classname="shop.pricing" name="test_discount_never_negative" file="shop/pricing_test.py" line="9"><failure message="assert -5 &gt;= 0">AssertionError</failure></testcase></testsuite></testsuites>`},
	// The crashing candidate kills the runner partway: a non-zero exit and no failed test in what it wrote.
	Crashing:  {2, `<?xml version="1.0" encoding="utf-8"?><testsuites><testsuite name="unit" tests="1"><testcase classname="shop.pricing" name="test_total" file="shop/pricing_test.py" line="4"/></testsuite></testsuites>`},
	Malformed: {1, `<?xml version="1.0"?><!DOCTYPE r [<!ENTITY x "boom">]><testsuites><testsuite><testcase name="t">&x;</testcase></testsuite></testsuites>`},
}

// CandidateRef is the reference of the named candidate: the sha256 of "command-candidate:" and the name.
func CandidateRef(name string) *typesv1.Reference {
	sum := sha256.Sum256([]byte("command-candidate:" + name))
	return &typesv1.Reference{ArtifactRef: "candidate/" + name, Sha256: &typesv1.Digest{Value: "sha256:" + hex.EncodeToString(sum[:])}, ArtifactType: "candidate"}
}

func byDigest(digest string) (recording, bool) {
	for name, r := range recordings {
		if CandidateRef(name).GetSha256().GetValue() == digest {
			return r, true
		}
	}
	return recording{}, false
}

func (r recording) result(cmd command.Command) command.Result {
	res := command.Result{ExitCode: r.exit}
	if len(cmd.Output) > 0 {
		res.Report = []byte(r.report)
	} else {
		res.Stdout = []byte(r.report)
	}
	return res
}

// Runner is a provider.Runner over the recordings. It refuses what the real runner refuses before any tool would start: a
// template that runs candidate code is served, because the recordings stand in for the nested sandbox's run.
type Runner struct{}

var _ provider.Runner = Runner{}

// Run implements provider.Runner.
func (Runner) Run(_ context.Context, c provider.Call) (provider.Output, error) {
	r, ok := byDigest(c.CandidateDigest)
	if !ok || c.Check != Check {
		return provider.Output{}, fmt.Errorf("%w: no recording of this check for this candidate", provider.ErrUnavailable)
	}
	return provider.Output{Result: r.result(c.Command), Replayed: true}, nil
}

// MarkerFile is the file of a fake worktree that names the recording a remote run answers with.
const MarkerFile = ".recording"

// FakeRemote returns a fake remote machine that answers a run with the recording the synced tree's marker file names.
func FakeRemote() *remote.Fake {
	return &remote.Fake{Answer: func(files map[string]string, j remote.Job) (command.Result, error) {
		r, ok := recordings[strings.TrimSpace(files[MarkerFile])]
		if !ok {
			return command.Result{}, fmt.Errorf("%w: no recording for the synced tree", command.ErrOutput)
		}
		return r.result(j.Command), nil
	}}
}

// Tree returns the files of a fake worktree holding the named candidate.
func Tree(name string) map[string]string {
	return map[string]string{MarkerFile: name, SeededFile: "def test_total(): ...\n"}
}
