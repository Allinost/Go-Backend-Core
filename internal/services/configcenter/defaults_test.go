package configcenter

import (
	"strings"
	"testing"
)

func TestDefaultSpecsDoNotExposeThirdPartyLoginCredentials(t *testing.T) {
	for _, spec := range DefaultSpecs() {
		if strings.HasPrefix(spec.Key, "goodser.jd.") || strings.Contains(spec.Key, "jd.username") || strings.Contains(spec.Key, "jd.password") {
			t.Fatalf("third-party JD login credential must not be a config center spec: %s", spec.Key)
		}
	}
}
