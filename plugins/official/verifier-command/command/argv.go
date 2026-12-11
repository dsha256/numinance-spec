package command

import (
	"slices"
	"strings"

	verifierv1 "github.com/numinance/numinance-spec/sdk/go/gen/numinance/ports/verifier/v1"
)

// OutputPlaceholder is what an output_path argument is written as in the command digest; the runner puts its private report
// path there.
const OutputPlaceholder = "<output>"

// Command is a validated template expanded with its arguments: the program and the argument array, each element exactly one
// argv element. An element equal to OutputPlaceholder at an index in Output is where the runner puts its report path.
type Command struct {
	Program string
	Args    []string
	// Output holds the indexes of Args that are the output path.
	Output []int
	// Env is the allow-list of the template, in order.
	Env []string
	// WorkingDir is relative to the tree root; empty is the root.
	WorkingDir string
	// Selected are the tests the test selection chose; empty when the full suite runs.
	Selected []string
}

// Expand turns a validated config into the command it runs. The test selection fills its slot; every other slot takes the
// values of its argument. No value is split, joined or interpreted.
func Expand(c *verifierv1.CommandConfig) Command {
	t := c.GetTemplate()
	values := map[string][]string{}
	for _, a := range c.GetArguments() {
		values[a.GetName()] = a.GetValues()
	}
	var selected []string
	if sel := c.GetTestSelection(); sel != nil {
		selected = Select(sel)
		values[sel.GetSlot()] = selected
	}
	cmd := Command{Program: t.GetProgram(), Env: slices.Clone(t.GetEnvAllow()), WorkingDir: t.GetWorkingDir(), Selected: selected}
	for _, a := range t.GetArgs() {
		switch k := a.GetKind().(type) {
		case *verifierv1.TemplateArgument_Literal:
			cmd.Args = append(cmd.Args, k.Literal)
		case *verifierv1.TemplateArgument_Slot:
			cmd.Args = append(cmd.Args, values[k.Slot]...)
		case *verifierv1.TemplateArgument_OutputPath:
			cmd.Output = append(cmd.Output, len(cmd.Args))
			cmd.Args = append(cmd.Args, OutputPlaceholder)
		}
	}
	return cmd
}

// Select maps the changed paths to the tests to run: the union, in rule order, of the tests of every rule one of whose prefixes
// matches a changed path. When a changed path matches no rule, or there is no changed path, it returns nil and the template
// runs its full suite: a selection never skips a test it cannot map.
func Select(sel *verifierv1.TestSelection) []string {
	if len(sel.GetChangedPaths()) == 0 {
		return nil
	}
	hit := make([]bool, len(sel.GetRules()))
	for _, p := range sel.GetChangedPaths() {
		matched := false
		for i, r := range sel.GetRules() {
			if slices.ContainsFunc(r.GetPathPrefixes(), func(pre string) bool { return matches(pre, p) }) {
				hit[i], matched = true, true
			}
		}
		if !matched {
			return nil
		}
	}
	var out []string
	for i, r := range sel.GetRules() {
		if !hit[i] {
			continue
		}
		for _, t := range r.GetTests() {
			if !slices.Contains(out, t) {
				out = append(out, t)
			}
		}
	}
	return out
}

func matches(prefix, path string) bool {
	if strings.HasSuffix(prefix, "/") {
		return strings.HasPrefix(path, prefix)
	}
	return path == prefix
}

// Argv is the program and arguments with every output path set to out.
func (c Command) Argv(program, out string) []string {
	argv := append([]string{program}, c.Args...)
	for _, i := range c.Output {
		argv[i+1] = out
	}
	return argv
}

// Digest is the command_sha256 of the VerifierReport: the sha256 of the argument vector with the program's bare name and the
// output path written as its placeholder, each element followed by U+0000.
func (c Command) Digest() string {
	return digestArgv(append([]string{c.Program}, c.Args...))
}
