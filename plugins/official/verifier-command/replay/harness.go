package replay

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"path"
	"sync"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/types/known/structpb"

	"github.com/numinance/numinance-spec/plugins/official/verifier-command/command"
	"github.com/numinance/numinance-spec/plugins/official/verifier-command/provider"
	"github.com/numinance/numinance-spec/plugins/official/verifier-command/remote"
	verifierv1 "github.com/numinance/numinance-spec/sdk/go/gen/numinance/ports/verifier/v1"
	typesv1 "github.com/numinance/numinance-spec/sdk/go/gen/numinance/types/v1"
)

// Host is a HostService in memory: it resolves what was put into it by digest, records every evidence payload and every
// credential intent asked for, and answers an intent with a handle only when Handles names it.
type Host struct {
	mu      sync.Mutex
	blobs   map[string][]byte
	Handles map[string]string
	Emitted []*structpb.Struct
	Asked   []string
}

var _ provider.Host = (*Host)(nil)

// NewHost returns an empty host.
func NewHost() *Host { return &Host{blobs: map[string][]byte{}, Handles: map[string]string{}} }

// Put stores b and returns its reference.
func (h *Host) Put(name string, b []byte) *typesv1.Reference {
	sum := sha256.Sum256(b)
	d := "sha256:" + hex.EncodeToString(sum[:])
	h.mu.Lock()
	h.blobs[d] = b
	h.mu.Unlock()
	return &typesv1.Reference{ArtifactRef: name, Sha256: &typesv1.Digest{Value: d}, ArtifactType: "config"}
}

// Resolve implements provider.Host.
func (h *Host) Resolve(_ context.Context, _ string, ref *typesv1.Reference, limit int) ([]byte, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	b, ok := h.blobs[ref.GetSha256().GetValue()]
	if !ok {
		return nil, errors.New("not found")
	}
	if len(b) > limit {
		return nil, errors.New("over the limit")
	}
	return b, nil
}

// Emit implements provider.Host.
func (h *Host) Emit(_ context.Context, _, _, _ string, p *structpb.Struct) (string, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.Emitted = append(h.Emitted, p)
	return "ev_replay", nil
}

// Credential implements provider.Host.
func (h *Host) Credential(_ context.Context, _, intent string) (string, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.Asked = append(h.Asked, intent)
	if v, ok := h.Handles[intent]; ok {
		return v, nil
	}
	return "", errors.New("the intent is not granted")
}

// Template is the recordings' template: a JUnit-reporting test runner that runs candidate code, with a TEST_ID slot the test
// selection fills.
func Template() *verifierv1.CommandTemplate {
	lit := func(s string) *verifierv1.TemplateArgument {
		return &verifierv1.TemplateArgument{Kind: &verifierv1.TemplateArgument_Literal{Literal: s}}
	}
	return &verifierv1.CommandTemplate{
		Program: "pytest",
		Args: []*verifierv1.TemplateArgument{
			lit("-q"), lit("-p"), lit("no:cacheprovider"), lit("--runxfail"), lit("--junitxml"),
			{Kind: &verifierv1.TemplateArgument_OutputPath{OutputPath: true}},
			{Kind: &verifierv1.TemplateArgument_Slot{Slot: "tests"}},
		},
		EnvAllow:          []string{"TZ"},
		Slots:             []*verifierv1.Slot{{Name: "tests", Type: verifierv1.SlotType_SLOT_TYPE_TEST_ID, MaxValues: 256}},
		TimeoutSeconds:    600,
		Output:            verifierv1.OutputShape_OUTPUT_SHAPE_JUNIT_XML,
		RunsCandidateCode: true,
	}
}

// Config is the config of the recordings' check over t, run remotely on machine when it is not empty.
func Config(t *verifierv1.CommandTemplate, machine string) *verifierv1.CommandConfig {
	c := &verifierv1.CommandConfig{
		Check: Check, Template: t,
		TestSelection: &verifierv1.TestSelection{
			Slot:         "tests",
			Rules:        []*verifierv1.TestSelectionRule{{PathPrefixes: []string{"shop/"}, Tests: []string{SeededFile}}},
			ChangedPaths: []string{"shop/pricing.py"},
		},
	}
	if machine != "" {
		c.Remote = &verifierv1.RemoteTarget{Machine: machine}
	}
	return c
}

// ConfigRef stores c in h and returns its reference.
func ConfigRef(h *Host, c *verifierv1.CommandConfig) *typesv1.Reference {
	b, _ := protojson.MarshalOptions{UseProtoNames: true}.Marshal(c) // a config this package built always marshals
	return h.Put("config/"+c.GetCheck(), b)
}

// Approve returns the approved set holding t.
func Approve(ts ...*verifierv1.CommandTemplate) command.Approved {
	a := command.Approved{}
	for _, t := range ts {
		d, _ := command.TemplateDigest(t) // a template this package built always marshals
		a[d] = true
	}
	return a
}

// The fake machine and worktrees of the remote harness.
const (
	MachineID   = "test-box"
	MachineHost = "test-box.example.com"
	WorktreeDir = "/work"
	Commit      = "1111111111111111111111111111111111111111"
	OtherCommit = "2222222222222222222222222222222222222222"
)

// Endpoints resolves the one handle the host issues for the fake machine; anything else is refused.
type Endpoints struct {
	// Endpoint overrides what the handle resolves to, for a test of a handle that leads elsewhere.
	Endpoint *remote.Endpoint
}

// Resolve implements remote.Endpoints.
func (e Endpoints) Resolve(_ context.Context, handle string) (remote.Endpoint, func(), error) {
	if handle != "handle-"+MachineID {
		return remote.Endpoint{}, nil, errors.New("unknown handle")
	}
	if e.Endpoint != nil {
		return *e.Endpoint, func() {}, nil
	}
	return remote.Endpoint{Host: MachineHost, Port: 22, User: "numinance", IdentityFile: "/run/broker/key", KnownHostsFile: "/run/broker/known_hosts"}, func() {}, nil
}

// GitDirs is the directory under WorktreeDir that holds the git directory the host created for each fake worktree.
const GitDirs = WorktreeDir + "/.git-dirs"

// Pointer stores the candidate pointer of a worktree at a commit and returns its reference; the git directory is the host's,
// outside the worktree.
func Pointer(h *Host, worktree, commit string) *typesv1.Reference {
	gitDir := GitDirs + "/" + path.Base(worktree)
	b, _ := json.Marshal(remote.Pointer{Version: 1, Worktree: worktree, GitDir: gitDir, Commit: commit}) // a pointer this package built always marshals
	return h.Put("candidate/"+worktree, b)
}

// Worktrees are the fake worktrees: one clean per recording, a dirty one and one whose head moved.
func Worktrees() remote.FakeWorktree {
	w := remote.FakeWorktree{Trees: map[string]remote.FakeTree{}}
	for name := range recordings {
		w.Trees[WorktreeDir+"/"+name] = remote.FakeTree{Head: Commit, Files: Tree(name)}
	}
	w.Trees[WorktreeDir+"/dirty"] = remote.FakeTree{Head: Commit, Dirty: true, Files: Tree(Seeded)}
	w.Trees[WorktreeDir+"/moved"] = remote.FakeTree{Head: OtherCommit, Files: Tree(Seeded)}
	return w
}

// Machine is the fake remote test machine.
func Machine() remote.Machine {
	return remote.Machine{ID: MachineID, Host: MachineHost, Port: 22, Dir: "/srv/numinance"}
}

// RemoteServer returns the remote-command verifier over the fake machine and worktrees, the host it uses and the machine.
func RemoteServer(approved command.Approved) (*provider.Server, *Host, *remote.Fake, error) {
	h := NewHost()
	h.Handles[Machine().Intent()] = "handle-" + MachineID
	fake := FakeRemote()
	s, err := provider.New(provider.Options{
		ID: provider.RemotePluginID, Digest: "sha256:" + hex.EncodeToString(make([]byte, 32)), Approved: approved, Host: h,
		Remote: &provider.Remote{
			Machine: Machine(), Root: WorktreeDir, Worktree: Worktrees(), Endpoints: Endpoints{},
			Transport: func(remote.Endpoint) remote.Transport { return fake },
		},
	})
	return s, h, fake, err
}

// CommandServer returns the command verifier over the recordings and the host it uses.
func CommandServer(approved command.Approved) (*provider.Server, *Host, error) {
	h := NewHost()
	s, err := provider.New(provider.Options{ID: provider.CommandPluginID, Digest: "sha256:" + hex.EncodeToString(make([]byte, 32)), Approved: approved, Host: h, Local: Runner{}})
	return s, h, err
}
