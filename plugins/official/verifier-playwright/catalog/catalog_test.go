package catalog_test

import (
	"path"
	"testing"

	"github.com/numinance/numinance-spec/plugins/official/verifier-playwright/catalog"
)

func reports(id string) bool {
	for _, p := range catalog.Checks()[0].Rules {
		if ok, err := path.Match(p, id); err == nil && ok {
			return true
		}
	}
	return false
}

func TestChecks_PublishTheUILayerAndExactRuleIDs(t *testing.T) {
	c := catalog.Checks()
	if len(c) != 1 || c[0].Name != "playwright" || c[0].Layer != "ui" {
		t.Fatalf("Checks() = %+v, want the one playwright check of layer ui", c)
	}
	for _, id := range []string{"playwright/test-failed", "playwright/test-flaky", "playwright/run-error", "playwright/no-tests", "numinance.directive/playwright-skip"} {
		if !reports(id) {
			t.Errorf("playwright does not report %q, want it valid", id)
		}
	}
	for _, id := range []string{"playwright/", "playwright/other", "playwright", "numinance.directive/"} {
		if reports(id) {
			t.Errorf("playwright reports %q, want it refused: a rule no check reports fails validation", id)
		}
	}
}
