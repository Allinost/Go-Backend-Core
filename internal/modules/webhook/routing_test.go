package webhook

import "testing"

func TestRoutingTagConstants(t *testing.T) {
	tags := []string{
		TagScheduler, TagObservability, TagIA, TagIAPriceAlert, TagIAMaturityAlert,
		TagIARiskAlert, TagShopChecker, TagRetirement, TagWellness,
	}
	seen := map[string]bool{}
	for _, tag := range tags {
		if tag == "" {
			t.Fatal("tag must not be empty")
		}
		if seen[tag] {
			t.Fatalf("duplicate tag %q", tag)
		}
		seen[tag] = true
	}
	if TagRetirement != "retirement" || TagWellness != "wellness" {
		t.Fatalf("unexpected reserved tags: %q %q", TagRetirement, TagWellness)
	}
}
