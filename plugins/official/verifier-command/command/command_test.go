package command_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	"github.com/numinance/numinance-spec/plugins/official/verifier-command/command"
	verifierv1 "github.com/numinance/numinance-spec/sdk/go/gen/numinance/ports/verifier/v1"
)

func lit(s string) *verifierv1.TemplateArgument {
	return &verifierv1.TemplateArgument{Kind: &verifierv1.TemplateArgument_Literal{Literal: s}}
}

func slot(s string) *verifierv1.TemplateArgument {
	return &verifierv1.TemplateArgument{Kind: &verifierv1.TemplateArgument_Slot{Slot: s}}
}

func good() *verifierv1.CommandConfig {
	return &verifierv1.CommandConfig{
		Check: "unit",
		Template: &verifierv1.CommandTemplate{
			Program: "go", Args: []*verifierv1.TemplateArgument{lit("test"), lit("-run"), slot("tests"), slot("pkg")},
			EnvAllow: []string{"GOFLAGS"},
			Slots: []*verifierv1.Slot{
				{Name: "tests", Type: verifierv1.SlotType_SLOT_TYPE_TEST_ID, MaxValues: 4},
				{Name: "pkg", Type: verifierv1.SlotType_SLOT_TYPE_PATH, MaxValues: 1},
				{Name: "mode", Type: verifierv1.SlotType_SLOT_TYPE_ENUM, Allowed: []string{"short", "long"}, MaxValues: 1},
			},
			TimeoutSeconds: 60, Output: verifierv1.OutputShape_OUTPUT_SHAPE_EXIT_CODE,
		},
		Arguments: []*verifierv1.SlotValue{{Name: "tests", Values: []string{"TestA", "pkg/x_test.py::test_b[1]"}}, {Name: "pkg", Values: []string{"internal/x"}}},
	}
}

func TestValidate_RefusesWhatTheSchemaRefuses(t *testing.T) {
	if err := command.Validate(good()); err != nil {
		t.Fatalf("Validate(good) = %v, want nil", err)
	}
	tests := map[string]func(c *verifierv1.CommandConfig){
		"a program that is a path":            func(c *verifierv1.CommandConfig) { c.Template.Program = "/bin/sh" },
		"a program that is a shell string":    func(c *verifierv1.CommandConfig) { c.Template.Program = "go test ./..." },
		"a timeout of zero":                   func(c *verifierv1.CommandConfig) { c.Template.TimeoutSeconds = 0 },
		"a timeout over an hour":              func(c *verifierv1.CommandConfig) { c.Template.TimeoutSeconds = 3601 },
		"no output shape":                     func(c *verifierv1.CommandConfig) { c.Template.Output = 0 },
		"a working dir that climbs out":       func(c *verifierv1.CommandConfig) { c.Template.WorkingDir = "../x" },
		"an absolute working dir":             func(c *verifierv1.CommandConfig) { c.Template.WorkingDir = "/tmp" },
		"a loader variable":                   func(c *verifierv1.CommandConfig) { c.Template.EnvAllow = []string{"LD_PRELOAD"} },
		"an agent socket":                     func(c *verifierv1.CommandConfig) { c.Template.EnvAllow = []string{"SSH_AUTH_SOCK"} },
		"a token":                             func(c *verifierv1.CommandConfig) { c.Template.EnvAllow = []string{"GITHUB_TOKEN"} },
		"PATH":                                func(c *verifierv1.CommandConfig) { c.Template.EnvAllow = []string{"PATH"} },
		"an argument for no slot":             func(c *verifierv1.CommandConfig) { c.Arguments[0].Name = "nope" },
		"two arguments for one slot":          func(c *verifierv1.CommandConfig) { c.Arguments[1].Name = "tests" },
		"more values than the slot takes":     func(c *verifierv1.CommandConfig) { c.Arguments[1].Values = []string{"a", "b"} },
		"a value that is an option":           func(c *verifierv1.CommandConfig) { c.Arguments[0].Values = []string{"-exec=rm"} },
		"a value with shell syntax":           func(c *verifierv1.CommandConfig) { c.Arguments[0].Values = []string{"TestA;rm -rf /"} },
		"a value with a command substitution": func(c *verifierv1.CommandConfig) { c.Arguments[0].Values = []string{"$(id)"} },
		"a path value that climbs out":        func(c *verifierv1.CommandConfig) { c.Arguments[1].Values = []string{"../../etc"} },
		"an enum value not allowed": func(c *verifierv1.CommandConfig) {
			c.Arguments = []*verifierv1.SlotValue{{Name: "mode", Values: []string{"race"}}}
		},
		"a slot of no type":     func(c *verifierv1.CommandConfig) { c.Template.Slots[0].Type = 0 },
		"an arg naming no slot": func(c *verifierv1.CommandConfig) { c.Template.Args = append(c.Template.Args, slot("ghost")) },
		"two slots of one name": func(c *verifierv1.CommandConfig) { c.Template.Slots[1].Name = "tests" },
		"an output path on an exit code template": func(c *verifierv1.CommandConfig) {
			c.Template.Args = append(c.Template.Args, &verifierv1.TemplateArgument{Kind: &verifierv1.TemplateArgument_OutputPath{OutputPath: true}})
		},
		"a remote machine that is not an id": func(c *verifierv1.CommandConfig) { c.Remote = &verifierv1.RemoteTarget{Machine: "Box;1"} },
		"no template":                        func(c *verifierv1.CommandConfig) { c.Template = nil },
	}
	for name, mutate := range tests {
		c := good()
		mutate(c)
		if err := command.Validate(c); !errors.Is(err, command.ErrConfig) {
			t.Errorf("Validate(%s) = %v, want ErrConfig", name, err)
		}
	}
}

func TestParse_RefusesUnknownKeysAndOversize(t *testing.T) {
	b, err := protojson.Marshal(good())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := command.Parse(b); err != nil {
		t.Fatalf("Parse(good) = %v", err)
	}
	withShell := strings.Replace(string(b), `{`, `{"shell":"bash -c 'make test'",`, 1)
	if _, err := command.Parse([]byte(withShell)); !errors.Is(err, command.ErrConfig) {
		t.Errorf("Parse(a shell key) = %v, want ErrConfig", err)
	}
	if _, err := command.Parse(make([]byte, command.MaxConfigBytes+1)); !errors.Is(err, command.ErrConfig) {
		t.Errorf("Parse(oversize) = %v, want ErrConfig", err)
	}
}

// V1-AO: a destructive step runs only when the fixed template names it; no argument, enum or selection can add one.
func TestV1AO_ADestructiveStepRunsOnlyWhenTheTemplateNamesIt(t *testing.T) {
	c := good()
	c.Template.Program = "rake"
	c.Template.Args = []*verifierv1.TemplateArgument{lit("db:reset"), lit("test"), slot("tests")}
	if err := command.Validate(c); !errors.Is(err, command.ErrConfig) {
		t.Errorf("Validate(an unnamed db:reset) = %v, want ErrConfig", err)
	}
	c.Template.DestructiveSteps = []string{"db:reset"}
	if err := command.Validate(c); err != nil {
		t.Errorf("Validate(a db:reset the template names) = %v, want nil", err)
	}
	for _, v := range []string{"db:reset", "db:drop", "migrate:fresh", "flushall", "rm", "DB:RESET", "spec/db:reset", "x.DB:Reset.y"} {
		d := proto.CloneOf(c)
		d.Arguments = []*verifierv1.SlotValue{{Name: "tests", Values: []string{v}}}
		if err := command.Validate(d); !errors.Is(err, command.ErrConfig) {
			t.Errorf("Validate(a test argument %q) = %v, want ErrConfig: an argument never equals or contains a destructive step", v, err)
		}
	}
	e := proto.CloneOf(c)
	e.Template.Slots[2].Allowed = []string{"short", "db:drop"}
	if err := command.Validate(e); !errors.Is(err, command.ErrConfig) {
		t.Errorf("Validate(an enum allowing db:drop) = %v, want ErrConfig", err)
	}
	f := proto.CloneOf(c)
	f.Template.DestructiveSteps = []string{"db:drop"}
	if err := command.Validate(f); !errors.Is(err, command.ErrConfig) {
		t.Errorf("Validate(naming a step the template does not hold) = %v, want ErrConfig", err)
	}
	// A test named after what it tests is data, not a step.
	g := good()
	g.Arguments[0].Values = []string{"test_reset_password", "TestDropShadow"}
	if err := command.Validate(g); err != nil {
		t.Errorf("Validate(test names containing reset and drop) = %v, want nil", err)
	}
}

func TestExpand_ArgumentsAreDataAtTheirPositions(t *testing.T) {
	c := good()
	cmd := command.Expand(c)
	want := []string{"test", "-run", "TestA", "pkg/x_test.py::test_b[1]", "internal/x"}
	if cmd.Program != "go" || !slices.Equal(cmd.Args, want) {
		t.Errorf("Expand() = %s %q, want go %q", cmd.Program, cmd.Args, want)
	}
	other := command.Expand(c)
	other.Args[2] = "TestB"
	if cmd.Digest() == other.Digest() || !strings.HasPrefix(cmd.Digest(), "sha256:") {
		t.Error("Digest() does not tell two argument arrays apart")
	}
}

func TestSelect_MapsChangedFilesAndRunsAllOnAGap(t *testing.T) {
	sel := &verifierv1.TestSelection{Slot: "tests", Rules: []*verifierv1.TestSelectionRule{
		{PathPrefixes: []string{"shop/"}, Tests: []string{"TestShop"}},
		{PathPrefixes: []string{"go.mod"}, Tests: []string{"TestShop", "TestAll"}},
	}}
	tests := []struct {
		changed []string
		want    []string
	}{
		{[]string{"shop/a.go"}, []string{"TestShop"}},
		{[]string{"shop/a.go", "go.mod"}, []string{"TestShop", "TestAll"}},
		{[]string{"shop/a.go", "docs/x.md"}, nil},
		{[]string{"go.mod.bak"}, nil},
		{nil, nil},
	}
	for _, tc := range tests {
		sel.ChangedPaths = tc.changed
		if got := command.Select(sel); !slices.Equal(got, tc.want) {
			t.Errorf("Select(%q) = %q, want %q", tc.changed, got, tc.want)
		}
	}
}

func TestApproved_BindsTheWholeTemplate(t *testing.T) {
	c := good()
	a := command.Approved{}
	d, err := command.TemplateDigest(c.GetTemplate())
	if err != nil {
		t.Fatal(err)
	}
	a[d] = true
	if !a.Allows(c.GetTemplate()) {
		t.Fatal("Allows(the approved template) = false")
	}
	for name, mutate := range map[string]func(*verifierv1.CommandTemplate){
		"another program":     func(t *verifierv1.CommandTemplate) { t.Program = "make" },
		"one more argument":   func(t *verifierv1.CommandTemplate) { t.Args = append(t.Args, lit("-v")) },
		"a wider environment": func(t *verifierv1.CommandTemplate) { t.EnvAllow = append(t.EnvAllow, "CI") },
		"a longer timeout":    func(t *verifierv1.CommandTemplate) { t.TimeoutSeconds++ },
		"another directory":   func(t *verifierv1.CommandTemplate) { t.WorkingDir = "x" },
	} {
		tmpl := proto.CloneOf(c.GetTemplate())
		mutate(tmpl)
		if a.Allows(tmpl) {
			t.Errorf("Allows(%s) = true, want the approval to bind it", name)
		}
	}
}

func TestParseOutput_ReadsTheDeclaredShape(t *testing.T) {
	junit := func(body string) command.Result {
		return command.Result{Stdout: []byte(`<?xml version="1.0"?><testsuite>` + body + `</testsuite>`)}
	}
	ex := verifierv1.OutputShape_OUTPUT_SHAPE_EXIT_CODE
	ju := verifierv1.OutputShape_OUTPUT_SHAPE_JUNIT_XML
	if p, err := command.ParseOutput("c", ex, command.Command{}, command.Result{}); err != nil || len(p.Findings) != 0 {
		t.Errorf("exit 0 = %v, %v, want no finding", p, err)
	}
	if p, err := command.ParseOutput("c", ex, command.Command{}, command.Result{ExitCode: 3}); err != nil || len(p.Findings) != 1 || p.Findings[0].Rule != "c/exit-status" {
		t.Errorf("exit 3 = %v, %v, want one c/exit-status finding", p, err)
	}
	p, err := command.ParseOutput("c", ju, command.Command{}, junit(`<testcase name="a"/><testcase name="b" file="x/y.py" line="3"><failure message="m">trace</failure></testcase><testcase name="e"><error/></testcase>`))
	if err != nil || len(p.Findings) != 2 || *p.TestsPassed != 1 || *p.TestsFailed != 2 || p.Findings[0].Path != "x/y.py" || p.Findings[0].Start != 3 {
		t.Errorf("junit = %+v, %v, want two findings, 1 passed, 2 failed, the first at x/y.py:3", p, err)
	}
	for name, r := range map[string]command.Result{
		"a signal":                        {ExitCode: -9},
		"a DOCTYPE":                       {Stdout: []byte(`<?xml version="1.0"?><!DOCTYPE x [<!ENTITY e "a">]><testsuite><testcase name="t"/></testsuite>`)},
		"no test case":                    {Stdout: []byte(`<testsuite/>`)},
		"not XML":                         {Stdout: []byte(`PASS`)},
		"a non-zero exit with no failure": {ExitCode: 1, Stdout: []byte(`<testsuite><testcase name="t"/></testsuite>`)},
		"a processing instruction":        {Stdout: []byte(`<?xml-stylesheet href="x"?><testsuite><testcase name="t"/></testsuite>`)},
	} {
		shape := ju
		if name == "a signal" {
			shape = ex
		}
		if _, err := command.ParseOutput("c", shape, command.Command{}, r); !errors.Is(err, command.ErrOutput) {
			t.Errorf("ParseOutput(%s) = %v, want ErrOutput", name, err)
		}
	}
}

func TestBuildResponse_MergesOrdersAndBounds(t *testing.T) {
	in := []command.Finding{
		{Rule: "c/x", Severity: 2, Message: "low"},
		{Rule: "c/y", Severity: 4, Message: "high\u200b", Path: "a/b"},
		{Rule: "c/y", Severity: 4, Message: "high\u200b", Path: "a/b"},
		{Rule: "c/z", Severity: 4, Message: "bad path", Path: "../etc/passwd"},
	}
	r := command.BuildResponse("c", in)
	if len(r.GetItems()) != 3 || r.GetItems()[0].GetSeverity() != 4 || r.GetItems()[2].GetSeverity() != 2 {
		t.Errorf("items = %v, want 3 merged, most severe first", r.GetItems())
	}
	for _, it := range r.GetItems() {
		if strings.Contains(it.GetMessage(), "\u200b") || strings.Contains(it.GetLocation().GetPath(), "..") {
			t.Errorf("item %v keeps an unprintable character or a climbing path", it)
		}
	}
}
