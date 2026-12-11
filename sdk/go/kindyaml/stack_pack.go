package kindyaml

import (
	"fmt"
	"math"
	"regexp"
	"strings"

	"google.golang.org/protobuf/types/known/structpb"

	kindsv1 "github.com/numinance/numinance-spec/sdk/go/gen/numinance/kinds/v1"
)

// Bounds of a StackPack parameter (design section 8, ADR 0095).
const (
	// DefaultParamBytes bounds a string, pattern or string-list element whose schema sets no max_bytes.
	DefaultParamBytes = 256
	// MaxParamBytes is the largest max_bytes a parameter may declare.
	MaxParamBytes = 4096
	// MaxParamListItems bounds a string-list value.
	MaxParamListItems = 64
	// MaxParamInteger bounds an integer value in magnitude (2^53-1), so it survives a JSON number exactly.
	MaxParamInteger = 1<<53 - 1
)

// ShellMetacharacters are the characters a pack string may not hold: a pack carries no shell string (design section 2),
// so no string of a pack, and no string value a profile fills, can chain, substitute, redirect or escape a command. A
// pattern parameter is exempt: a typed provider matches it and never passes it to a shell.
const ShellMetacharacters = "`$;&|<>\\"

// IsShellFree reports whether s is one line without a shell metacharacter, a control or a bidi character.
func IsShellFree(s string) bool {
	return !strings.ContainsAny(s, ShellMetacharacters) && !strings.ContainsFunc(s, unsafeNameRune)
}

// checkStackPack refuses what the field checks cannot see in a pack: a key whose class and default disagree (a
// parameter-class key with a default, a default- or floor-class key without one), a default that does not obey its type,
// allowed set or bound, an allowed set or bound on a type that has none, two components of one kind and name, a
// shell-shaped owner, and a shell-shaped string anywhere in the pack's extensions.
func checkStackPack(p *kindsv1.StackPack) error {
	spec := p.GetSpec()
	if !IsShellFree(spec.GetOwner()) || !isText(spec.GetOwner(), MaxNameBytes) {
		return fmt.Errorf("%w: the StackPack owner is not one line of at most %d bytes without a shell metacharacter", ErrInvalid, MaxNameBytes)
	}
	if c := spec.GetCompat(); c.BelowVersion != nil && !semverBelow(c.GetMinVersion(), c.GetBelowVersion()) {
		return fmt.Errorf("%w: the StackPack compat below_version is not above min_version", ErrInvalid)
	}
	for _, param := range spec.GetParamsSchema() {
		if err := checkParamSchema(param); err != nil {
			return err
		}
	}
	seen := map[string]bool{}
	for _, c := range append(append([]*kindsv1.PackComponent{}, spec.GetComponents()...), spec.GetOptionalComponents()...) {
		k := c.GetKind().String() + "\x00" + c.GetName()
		if seen[k] {
			return fmt.Errorf("%w: the StackPack lists a component twice", ErrInvalid)
		}
		seen[k] = true
	}
	for _, v := range p.GetExtensions() {
		if !shellFreeValue(v, 0) {
			return fmt.Errorf("%w: a StackPack extension value holds a shell metacharacter", ErrInvalid)
		}
	}
	return nil
}

// checkParamSchema checks one parameter schema entry and its default.
func checkParamSchema(p *kindsv1.PackParam) error {
	hasDefault := p.GetDefaultValue() != nil
	switch {
	case p.GetKeyClass() == kindsv1.KeyClass_KEY_CLASS_PARAMETER && hasDefault:
		return fmt.Errorf("%w: a parameter-class key has a default_value", ErrInvalid)
	case p.GetKeyClass() != kindsv1.KeyClass_KEY_CLASS_PARAMETER && !hasDefault:
		return fmt.Errorf("%w: a default- or floor-class key has no default_value", ErrInvalid)
	}
	stringy := p.GetType() == kindsv1.ParamType_PARAM_TYPE_STRING || p.GetType() == kindsv1.ParamType_PARAM_TYPE_STRING_LIST
	if len(p.GetAllowed()) > 0 && !stringy {
		return fmt.Errorf("%w: allowed is set on a parameter that is not a string or string list", ErrInvalid)
	}
	if p.MaxBytes != nil && (!stringy && p.GetType() != kindsv1.ParamType_PARAM_TYPE_PATTERN || p.GetMaxBytes() == 0 || p.GetMaxBytes() > MaxParamBytes) {
		return fmt.Errorf("%w: max_bytes is out of 1 to %d or set on a parameter without text", ErrInvalid, MaxParamBytes)
	}
	seen := map[string]bool{}
	for _, a := range p.GetAllowed() {
		if seen[a] || !paramString(a, p) {
			return fmt.Errorf("%w: an allowed value is repeated or fails the parameter's rule", ErrInvalid)
		}
		seen[a] = true
	}
	if hasDefault && !CheckParamValue(p, p.GetDefaultValue()) {
		return fmt.Errorf("%w: a default_value fails its parameter's type, allowed set or bound", ErrInvalid)
	}
	return nil
}

// CheckParamValue reports whether v is a value of parameter p: of its type, within its bound and allowed set, and, for
// text other than a pattern, free of shell metacharacters. The profile context applies the same rule to the values a
// profile fills.
func CheckParamValue(p *kindsv1.PackParam, v *structpb.Value) bool {
	switch p.GetType() {
	case kindsv1.ParamType_PARAM_TYPE_STRING:
		s, ok := v.GetKind().(*structpb.Value_StringValue)
		return ok && paramString(s.StringValue, p) && allowed(p, s.StringValue)
	case kindsv1.ParamType_PARAM_TYPE_PATTERN:
		s, ok := v.GetKind().(*structpb.Value_StringValue)
		return ok && IsPattern(s.StringValue, maxBytes(p))
	case kindsv1.ParamType_PARAM_TYPE_INTEGER:
		n, ok := v.GetKind().(*structpb.Value_NumberValue)
		return ok && n.NumberValue == math.Trunc(n.NumberValue) && math.Abs(n.NumberValue) <= MaxParamInteger
	case kindsv1.ParamType_PARAM_TYPE_BOOLEAN:
		_, ok := v.GetKind().(*structpb.Value_BoolValue)
		return ok
	case kindsv1.ParamType_PARAM_TYPE_STRING_LIST:
		l, ok := v.GetKind().(*structpb.Value_ListValue)
		if !ok || len(l.ListValue.GetValues()) > MaxParamListItems {
			return false
		}
		for _, e := range l.ListValue.GetValues() {
			s, ok := e.GetKind().(*structpb.Value_StringValue)
			if !ok || !paramString(s.StringValue, p) || !allowed(p, s.StringValue) {
				return false
			}
		}
		return true
	}
	return false
}

// IsPattern reports whether s is one line of 1 to limit bytes without a control or bidi character that compiles as an
// RE2 expression.
func IsPattern(s string, limit int) bool {
	if s == "" || len(s) > limit || strings.ContainsFunc(s, unsafeNameRune) {
		return false
	}
	_, err := regexp.Compile(s)
	return err == nil
}

func paramString(s string, p *kindsv1.PackParam) bool {
	return len(s) <= maxBytes(p) && IsShellFree(s)
}

func allowed(p *kindsv1.PackParam, s string) bool {
	if len(p.GetAllowed()) == 0 {
		return true
	}
	for _, a := range p.GetAllowed() {
		if a == s {
			return true
		}
	}
	return false
}

func maxBytes(p *kindsv1.PackParam) int {
	if p.MaxBytes != nil {
		return int(p.GetMaxBytes())
	}
	return DefaultParamBytes
}

// shellFreeValue reports whether every string in v, at any depth up to MaxDepth, is shell-free.
func shellFreeValue(v *structpb.Value, depth int) bool {
	if depth > MaxDepth {
		return false
	}
	switch k := v.GetKind().(type) {
	case *structpb.Value_StringValue:
		return IsShellFree(k.StringValue)
	case *structpb.Value_ListValue:
		for _, e := range k.ListValue.GetValues() {
			if !shellFreeValue(e, depth+1) {
				return false
			}
		}
	case *structpb.Value_StructValue:
		for key, e := range k.StructValue.GetFields() {
			if !IsShellFree(key) || !shellFreeValue(e, depth+1) {
				return false
			}
		}
	}
	return true
}

// checkPackReferences refuses a params value that is null or an object (a profile fills typed values; it never patches
// pack content with a structure) and a repeated optional component name. The values are checked against the pack's
// schema by the profile context, which sees both documents.
func checkPackReferences(refs []*kindsv1.PackReference) error {
	for _, r := range refs {
		for _, v := range r.GetParams() {
			switch v.GetKind().(type) {
			case *structpb.Value_StringValue, *structpb.Value_NumberValue, *structpb.Value_BoolValue, *structpb.Value_ListValue:
			default:
				return fmt.Errorf("%w: an extends params value is null or an object", ErrInvalid)
			}
		}
		seen := map[string]bool{}
		for _, n := range r.GetOptionalComponents() {
			if seen[n] {
				return fmt.Errorf("%w: an extends entry selects an optional component twice", ErrInvalid)
			}
			seen[n] = true
		}
	}
	return nil
}

// semverBelow reports whether strict x.y.z version a is below b; both are already checked as strict versions.
func semverBelow(a, b string) bool {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := range 3 {
		if len(pa[i]) != len(pb[i]) {
			return len(pa[i]) < len(pb[i])
		}
		if pa[i] != pb[i] {
			return pa[i] < pb[i]
		}
	}
	return false
}
