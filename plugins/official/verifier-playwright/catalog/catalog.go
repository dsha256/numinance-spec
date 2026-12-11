// Package catalog lists the check the verifier-playwright provider runs and the rule ids it can report. A deployment reads it as
// data (the toolchain pack's check catalog): an ArchitecturePack rule is valid only when its verifier and rule_id appear here, so
// a rule that no check can ever report fails validation instead of passing silently. The package has no dependency on the
// provider, so a host composition can import it without the plugin SDK.
package catalog

// Check is one check of the provider: the name a config's "check" field uses, the layer of the verification order it belongs to
// and the rule ids its findings carry, each an exact id or a path.Match pattern anchored to the whole id.
type Check struct {
	Name  string
	Layer string
	Rules []string
}

// The rule ids of the Playwright check.
const (
	// RuleTestFailed is a test whose outcome was not the expected one (Playwright's "unexpected").
	RuleTestFailed = "playwright/test-failed"
	// RuleTestFlaky is a test that failed and then passed on a retry.
	RuleTestFlaky = "playwright/test-flaky"
	// RuleRunError is an error outside any test: a configuration error, a global setup failure, a test.only under --forbid-only.
	RuleRunError = "playwright/run-error"
	// RuleNoTests is a run that ran no test: a check that looked at nothing verified nothing.
	RuleNoTests = "playwright/no-tests"
	// DirectiveRule is the rule id family of the findings that report a test annotation that switches a test off or inverts it
	// (skip, fixme, fail), which Playwright cannot be told to ignore. A pack rule may not name it.
	DirectiveRule = "numinance.directive/?*"
)

// Checks returns the checks of the provider.
func Checks() []Check {
	return []Check{{Name: "playwright", Layer: "ui", Rules: []string{RuleTestFailed, RuleTestFlaky, RuleRunError, RuleNoTests, DirectiveRule}}}
}
