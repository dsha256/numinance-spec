package annotationlint

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
	"google.golang.org/protobuf/types/descriptorpb"

	// Every generated package registers its descriptors on import. A new
	// package under sdk/go/gen must be added here; TestRegistry_CoversProtoTree
	// fails when one is missing.
	_ "github.com/numinance/numinance-spec/sdk/go/gen/numinance/annotations/v1"
	_ "github.com/numinance/numinance-spec/sdk/go/gen/numinance/controlplane/v1"
	_ "github.com/numinance/numinance-spec/sdk/go/gen/numinance/events/v1"
	_ "github.com/numinance/numinance-spec/sdk/go/gen/numinance/evidence/v1"
	_ "github.com/numinance/numinance-spec/sdk/go/gen/numinance/kinds/v1"
	_ "github.com/numinance/numinance-spec/sdk/go/gen/numinance/plugin/v1"
	_ "github.com/numinance/numinance-spec/sdk/go/gen/numinance/ports/authorexecutor/v1"
	_ "github.com/numinance/numinance-spec/sdk/go/gen/numinance/ports/ciexecutor/v1"
	_ "github.com/numinance/numinance-spec/sdk/go/gen/numinance/ports/evidencestore/v1"
	_ "github.com/numinance/numinance-spec/sdk/go/gen/numinance/ports/knowledge/v1"
	_ "github.com/numinance/numinance-spec/sdk/go/gen/numinance/ports/messaging/v1"
	_ "github.com/numinance/numinance-spec/sdk/go/gen/numinance/ports/sandboxprovider/v1"
	_ "github.com/numinance/numinance-spec/sdk/go/gen/numinance/ports/scm/v1"
	_ "github.com/numinance/numinance-spec/sdk/go/gen/numinance/ports/ticketing/v1"
	_ "github.com/numinance/numinance-spec/sdk/go/gen/numinance/ports/transparencylog/v1"
	_ "github.com/numinance/numinance-spec/sdk/go/gen/numinance/ports/verifier/v1"
	_ "github.com/numinance/numinance-spec/sdk/go/gen/numinance/runner/v1"
	_ "github.com/numinance/numinance-spec/sdk/go/gen/numinance/types/v1"
)

// registeredNuminanceSet returns the descriptors of every numinance/ proto file
// registered by the generated packages, without their third-party imports
// (the equivalent of buf build --exclude-imports).
func registeredNuminanceSet(t *testing.T) *descriptorpb.FileDescriptorSet {
	t.Helper()
	set := new(descriptorpb.FileDescriptorSet)
	protoregistry.GlobalFiles.RangeFiles(func(fd protoreflect.FileDescriptor) bool {
		if strings.HasPrefix(fd.Path(), "numinance/") {
			set.File = append(set.File, protodesc.ToFileDescriptorProto(fd))
		}
		return true
	})
	return set
}

func TestCheck_RegisteredDescriptors_RealTreeIsClean(t *testing.T) {
	set := registeredNuminanceSet(t)
	if len(set.GetFile()) < 20 {
		t.Fatalf("registry holds %d numinance files, want at least 20: generated packages not linked", len(set.GetFile()))
	}
	services := 0
	for _, f := range set.GetFile() {
		services += len(f.GetService())
	}
	if services == 0 {
		t.Fatal("registry holds no service; the check would pass vacuously")
	}
	for _, v := range Check(set) {
		t.Errorf("violation: %s", v)
	}
}

func TestCheck_RegisteredDescriptors_UnannotatedRPCFails(t *testing.T) {
	set := registeredNuminanceSet(t)
	// Fixture: a registered-shaped file whose only RPC has no action option.
	bad := withService(file("numinance.fixture.v1"), method("Bare", nil))
	bad.Name = proto.String("numinance/fixture/v1/x.proto")
	set.File = append(set.File, bad)
	got := Check(set)
	var found bool
	for _, v := range got {
		if v.File == bad.GetName() && v.Rule == RuleActionRequired {
			found = true
		}
	}
	if !found {
		t.Errorf("Check(real tree + unannotated RPC) = %v, want %s on %s", got, RuleActionRequired, bad.GetName())
	}
}

// TestRegistry_CoversProtoTree keeps the check honest: a .proto file under
// numinance-spec/proto whose generated package is not linked above would be
// skipped silently.
func TestRegistry_CoversProtoTree(t *testing.T) {
	root := filepath.Join("..", "..", "..", "..", "proto")
	registered := map[string]bool{}
	for _, f := range registeredNuminanceSet(t).GetFile() {
		registered[f.GetName()] = true
	}
	err := fs.WalkDir(os.DirFS(root), "numinance", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && strings.HasSuffix(path, ".proto") && !registered[path] {
			t.Errorf("%s is not registered: import its generated package in registry_test.go", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
