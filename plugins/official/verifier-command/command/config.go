// Package command is the typed command of the command verifiers (verifier.proto, "Command verifiers since 1.4.0"): it decodes
// and validates a CommandConfig, decides whether its template is one the owner approved, and expands the template's slots into
// an argument array. Nothing here starts a process or reads a shell: the result is a program name and a list of arguments,
// each of which reaches the program as exactly one argv element.
package command

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	verifierv1 "github.com/numinance/numinance-spec/sdk/go/gen/numinance/ports/verifier/v1"
)

// Bounds of a config (verifier.proto, CommandConfig and its messages).
const (
	MaxConfigBytes   = 64 << 10
	maxArgs          = 256
	maxEnv           = 64
	maxSlots         = 32
	maxAllowed       = 64
	maxSlotValues    = 256
	maxDestructive   = 16
	maxRules         = 1024
	maxPrefixes      = 64
	maxRuleTests     = 256
	maxChangedPaths  = 20000
	maxLiteral       = 1024
	maxTimeoutSecond = 3600
)

// ErrConfig is the error of a config that breaks a rule of the schema; the call ends INVALID_ARGUMENT before anything runs.
var ErrConfig = errors.New("the command config is not acceptable")

var (
	checkRe   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)
	programRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+-]{0,127}$`)
	envRe     = regexp.MustCompile(`^[A-Z_][A-Z0-9_]{0,127}$`)
	slotRe    = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)
	testIDRe  = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.:/\[\]=,+-]{0,511}$`)
	machineRe = regexp.MustCompile(`^[a-z][a-z0-9-]{0,62}$`)
)

func bad(format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{ErrConfig}, args...)...)
}

// Parse decodes config bytes (protojson, unknown keys refused, at most MaxConfigBytes) and validates every rule of the schema.
func Parse(b []byte) (*verifierv1.CommandConfig, error) {
	if len(b) > MaxConfigBytes {
		return nil, bad("%d bytes, the limit is %d", len(b), MaxConfigBytes)
	}
	var c verifierv1.CommandConfig
	if err := (protojson.UnmarshalOptions{DiscardUnknown: false}).Unmarshal(b, &c); err != nil {
		return nil, bad("%v", err)
	}
	if err := Validate(&c); err != nil {
		return nil, err
	}
	return &c, nil
}

// Validate checks a decoded config against the schema's rules.
func Validate(c *verifierv1.CommandConfig) error {
	if !checkRe.MatchString(c.GetCheck()) {
		return bad("check is not a check name")
	}
	t := c.GetTemplate()
	if t == nil {
		return bad("no template")
	}
	if err := validateTemplate(t); err != nil {
		return err
	}
	slots := map[string]*verifierv1.Slot{}
	for _, s := range t.GetSlots() {
		slots[s.GetName()] = s
	}
	sel := c.GetTestSelection()
	if sel != nil {
		if err := validateSelection(sel, slots, t); err != nil {
			return err
		}
	}
	seen := map[string]bool{}
	for _, a := range c.GetArguments() {
		s, ok := slots[a.GetName()]
		switch {
		case !ok:
			return bad("an argument names no slot of the template")
		case seen[a.GetName()]:
			return bad("two arguments for one slot")
		case sel != nil && sel.GetSlot() == a.GetName():
			return bad("the slot the test selection fills takes no argument of its own")
		case len(a.GetValues()) > int(s.GetMaxValues()):
			return bad("slot %s takes at most %d values", s.GetName(), s.GetMaxValues())
		}
		seen[a.GetName()] = true
		for _, v := range a.GetValues() {
			if err := checkValue(s, v, t); err != nil {
				return err
			}
		}
	}
	if r := c.GetRemote(); r != nil && !machineRe.MatchString(r.GetMachine()) {
		return bad("remote.machine is not a machine id")
	}
	return nil
}

func validateTemplate(t *verifierv1.CommandTemplate) error {
	switch {
	case !programRe.MatchString(t.GetProgram()):
		return bad("program is not a bare executable name")
	case len(t.GetArgs()) > maxArgs, len(t.GetEnvAllow()) > maxEnv, len(t.GetSlots()) > maxSlots, len(t.GetDestructiveSteps()) > maxDestructive:
		return bad("a list of the template is over its bound")
	case t.GetTimeoutSeconds() < 1 || t.GetTimeoutSeconds() > maxTimeoutSecond:
		return bad("timeout_seconds is not from 1 to %d", maxTimeoutSecond)
	case t.GetOutput() != verifierv1.OutputShape_OUTPUT_SHAPE_EXIT_CODE && t.GetOutput() != verifierv1.OutputShape_OUTPUT_SHAPE_JUNIT_XML:
		return bad("output is not a known output shape")
	case t.GetWorkingDir() != "" && !CleanPath(t.GetWorkingDir()):
		return bad("working_dir is not a clean relative path")
	}
	for _, name := range t.GetEnvAllow() {
		if !envRe.MatchString(name) || forbiddenEnv(name) {
			return bad("env_allow names %q, which is not passed", name)
		}
	}
	for _, d := range t.GetDestructiveSteps() {
		if !printableText(d, maxLiteral) {
			return bad("a destructive step is not a printable literal")
		}
	}
	slots := map[string]*verifierv1.Slot{}
	for _, s := range t.GetSlots() {
		if err := validateSlot(s); err != nil {
			return err
		}
		if slots[s.GetName()] != nil {
			return bad("two slots named %s", s.GetName())
		}
		slots[s.GetName()] = s
	}
	outputs := 0
	for i, a := range t.GetArgs() {
		switch k := a.GetKind().(type) {
		case *verifierv1.TemplateArgument_Literal:
			if !printableText(k.Literal, maxLiteral) {
				return bad("args[%d] is not a printable literal", i)
			}
			// A literal that looks destructive runs only when the owner named it.
			if Destructive(k.Literal) && !slices.Contains(t.GetDestructiveSteps(), k.Literal) {
				return bad("args[%d] is a destructive step the template does not name in destructive_steps", i)
			}
		case *verifierv1.TemplateArgument_Slot:
			if slots[k.Slot] == nil {
				return bad("args[%d] names no slot", i)
			}
		case *verifierv1.TemplateArgument_OutputPath:
			if !k.OutputPath {
				return bad("args[%d]: output_path is true or absent", i)
			}
			outputs++
		default:
			return bad("args[%d] has no kind", i)
		}
	}
	if outputs > 1 || (outputs == 1 && t.GetOutput() != verifierv1.OutputShape_OUTPUT_SHAPE_JUNIT_XML) {
		return bad("an output_path argument belongs to a JUNIT_XML template, once")
	}
	for _, d := range t.GetDestructiveSteps() {
		if !slices.ContainsFunc(t.GetArgs(), func(a *verifierv1.TemplateArgument) bool { return a.GetLiteral() == d }) {
			return bad("destructive_steps names %q, which is not a literal of the template", d)
		}
	}
	return nil
}

func validateSlot(s *verifierv1.Slot) error {
	if !slotRe.MatchString(s.GetName()) || s.GetMaxValues() < 1 || s.GetMaxValues() > maxSlotValues {
		return bad("a slot has no valid name or max_values")
	}
	switch s.GetType() {
	case verifierv1.SlotType_SLOT_TYPE_PATH, verifierv1.SlotType_SLOT_TYPE_TEST_ID:
		if len(s.GetAllowed()) != 0 {
			return bad("slot %s lists allowed values but is not an ENUM", s.GetName())
		}
	case verifierv1.SlotType_SLOT_TYPE_ENUM:
		if len(s.GetAllowed()) < 1 || len(s.GetAllowed()) > maxAllowed {
			return bad("ENUM slot %s lists 1 to %d values", s.GetName(), maxAllowed)
		}
		for _, v := range s.GetAllowed() {
			// A destructive step is a literal of the template, never a choice a binding makes.
			if !printableText(v, 128) || strings.HasPrefix(v, "-") || Destructive(v) {
				return bad("ENUM slot %s allows a value that is not printable, is an option or is destructive", s.GetName())
			}
		}
	default:
		return bad("slot %s has no known type", s.GetName())
	}
	return nil
}

func validateSelection(sel *verifierv1.TestSelection, slots map[string]*verifierv1.Slot, t *verifierv1.CommandTemplate) error {
	s := slots[sel.GetSlot()]
	if s == nil || (s.GetType() != verifierv1.SlotType_SLOT_TYPE_TEST_ID && s.GetType() != verifierv1.SlotType_SLOT_TYPE_PATH) {
		return bad("test_selection.slot is not a TEST_ID or PATH slot of the template")
	}
	if len(sel.GetRules()) > maxRules || len(sel.GetChangedPaths()) > maxChangedPaths {
		return bad("test_selection is over a bound")
	}
	for _, r := range sel.GetRules() {
		if len(r.GetPathPrefixes()) < 1 || len(r.GetPathPrefixes()) > maxPrefixes || len(r.GetTests()) < 1 || len(r.GetTests()) > maxRuleTests {
			return bad("a test selection rule has no prefix or no test, or too many")
		}
		for _, p := range r.GetPathPrefixes() {
			if !CleanPath(strings.TrimSuffix(p, "/")) {
				return bad("a test selection prefix is not a clean relative path")
			}
		}
		for _, v := range r.GetTests() {
			if err := checkValue(s, v, t); err != nil {
				return err
			}
		}
	}
	for _, p := range sel.GetChangedPaths() {
		if !CleanPath(p) {
			return bad("a changed path is not a clean relative path")
		}
	}
	return nil
}

// checkValue validates one slot value: of its slot's type, never an option, never a destructive step.
func checkValue(s *verifierv1.Slot, v string, t *verifierv1.CommandTemplate) error {
	if strings.HasPrefix(v, "-") {
		return bad("a value of slot %s starts with '-' and would be read as an option", s.GetName())
	}
	switch s.GetType() {
	case verifierv1.SlotType_SLOT_TYPE_PATH:
		if !CleanPath(v) {
			return bad("a value of slot %s is not a clean relative path", s.GetName())
		}
	case verifierv1.SlotType_SLOT_TYPE_TEST_ID:
		if !testIDRe.MatchString(v) {
			return bad("a value of slot %s is not a test id", s.GetName())
		}
	case verifierv1.SlotType_SLOT_TYPE_ENUM:
		if !slices.Contains(s.GetAllowed(), v) {
			return bad("a value of slot %s is not one it allows", s.GetName())
		}
	}
	if DestructiveValue(v) || slices.ContainsFunc(t.GetDestructiveSteps(), func(d string) bool { return strings.Contains(strings.ToLower(v), strings.ToLower(d)) }) {
		return bad("a value of slot %s is a destructive step; only the template may name one", s.GetName())
	}
	return nil
}

// CleanPath reports whether p is a path of the port's shape: relative, '/'-separated, printable, no '\' and no empty, '.' or
// '..' segment, at most 1024 bytes.
func CleanPath(p string) bool {
	if p == "" || len(p) > 1024 || strings.HasPrefix(p, "/") || strings.ContainsRune(p, '\\') {
		return false
	}
	for seg := range strings.SplitSeq(p, "/") {
		if seg == "" || seg == "." || seg == ".." || !printableText(seg, 1024) {
			return false
		}
	}
	return true
}

func printableText(s string, limit int) bool {
	if s == "" || len(s) > limit {
		return false
	}
	for _, r := range s {
		if r != ' ' && !unicode.In(r, unicode.L, unicode.M, unicode.N, unicode.P, unicode.S) {
			return false
		}
	}
	return true
}

// forbiddenEnv names the variables a template may never pass through: what the loader or a shell reads at start, what the
// provider sets itself, and anything that names credential material.
func forbiddenEnv(name string) bool {
	if strings.HasPrefix(name, "LD_") || strings.HasPrefix(name, "DYLD_") {
		return true
	}
	switch name {
	case "PATH", "HOME", "ENV", "BASH_ENV", "SHELLOPTS", "IFS", "PS4", "PROMPT_COMMAND", "SSH_AUTH_SOCK", "SSH_AGENT_PID", "GIT_SSH", "GIT_SSH_COMMAND", "RSYNC_RSH":
		return true
	}
	for _, w := range []string{"SECRET", "TOKEN", "PASSWORD", "PASSWD", "KEY", "CREDENTIAL", "AUTH", "COOKIE", "SESSION"} {
		if strings.Contains(name, w) {
			return true
		}
	}
	return false
}

// Timeout is the bound of the run.
func Timeout(t *verifierv1.CommandTemplate) time.Duration {
	return time.Duration(t.GetTimeoutSeconds()) * time.Second
}

// TemplateDigest is the digest an owner approves a template by: "sha256:" and the hex sha256 of the template's deterministic
// protobuf encoding. The approval binds every element of the template (program, argument array, environment allow-list,
// slots, working directory, timeout, output shape, destructive steps) and none of the per-run arguments.
func TemplateDigest(t *verifierv1.CommandTemplate) (string, error) {
	b, err := proto.MarshalOptions{Deterministic: true}.Marshal(t)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(b)
	return "sha256:" + hex.EncodeToString(sum[:]), nil
}

// Approved is the set of template digests the owner approved, from the provider's launch configuration. A template whose
// digest is not in it never runs.
type Approved map[string]bool

// Allows reports whether t is an approved template.
func (a Approved) Allows(t *verifierv1.CommandTemplate) bool {
	d, err := TemplateDigest(t)
	return err == nil && a[d]
}
