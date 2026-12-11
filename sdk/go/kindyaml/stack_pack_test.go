package kindyaml_test

import (
	"strings"
	"testing"

	"github.com/numinance/numinance-spec/sdk/go/kindyaml"
)

// TestStackPack_Decode_RefusesAnInconsistentSchema covers the pack checks the field rules cannot see (design section 8, ADR
// 0095): a key whose class and default disagree, max_bytes out of bounds or on a type without text, compat bounds out of order
// and a pattern default that does not compile.
func TestStackPack_Decode_RefusesAnInconsistentSchema(t *testing.T) {
	t.Parallel()
	const name = "StackPack/python-lint-example.yaml"
	l, err := kindyaml.NewLoader()
	if err != nil {
		t.Fatalf("NewLoader() = %v", err)
	}
	doc := example(t, name)
	if _, err := l.Decode([]byte(doc)); err != nil {
		t.Fatalf("Decode(%s) = %v", name, err)
	}
	const linter = "linter_version: {key_class: KEY_CLASS_PARAMETER, type: PARAM_TYPE_STRING, max_bytes: 32}"
	const length = "line_length: {key_class: KEY_CLASS_DEFAULT, type: PARAM_TYPE_INTEGER, default_value: 100}"
	const floor = "lint_blocks_merge: {key_class: KEY_CLASS_FLOOR, type: PARAM_TYPE_BOOLEAN, default_value: true}"
	tests := []struct {
		name, old, new string
	}{
		{name: "a parameter-class key with a default", old: linter, new: `linter_version: {key_class: KEY_CLASS_PARAMETER, type: PARAM_TYPE_STRING, default_value: "0.8.4"}`},
		{name: "a default-class key without a default", old: length, new: "line_length: {key_class: KEY_CLASS_DEFAULT, type: PARAM_TYPE_INTEGER}"},
		{name: "a floor-class key without a default", old: floor, new: "lint_blocks_merge: {key_class: KEY_CLASS_FLOOR, type: PARAM_TYPE_BOOLEAN}"},
		{name: "max_bytes of zero", old: "max_bytes: 32", new: "max_bytes: 0"},
		{name: "max_bytes above the bound", old: "max_bytes: 32", new: "max_bytes: 4097"},
		{name: "max_bytes on an integer", old: length, new: "line_length: {key_class: KEY_CLASS_DEFAULT, type: PARAM_TYPE_INTEGER, default_value: 100, max_bytes: 8}"},
		{name: "a default over its max_bytes", old: linter, new: `linter_version: {key_class: KEY_CLASS_DEFAULT, type: PARAM_TYPE_STRING, max_bytes: 3, default_value: "0.8.4"}`},
		{name: "below_version equal to min_version", old: "below_version: 2.0.0", new: "below_version: 1.4.0"},
		{name: "below_version under min_version", old: "below_version: 2.0.0", new: "below_version: 1.3.9"},
		{name: "a pattern default that does not compile", old: length, new: `line_length: {key_class: KEY_CLASS_DEFAULT, type: PARAM_TYPE_PATTERN, default_value: "^[A-Z+"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if !strings.Contains(doc, tt.old) {
				t.Fatalf("the example has no %q", tt.old)
			}
			if _, err := l.Decode([]byte(strings.Replace(doc, tt.old, tt.new, 1))); err == nil {
				t.Errorf("Decode(%s) = nil error, want a refusal", tt.name)
			}
		})
	}
}
