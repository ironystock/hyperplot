package plot

import (
	"regexp"
	"strings"
	"testing"
)

// TestStylesheetCascadeSafe checks that the shipped stylesheets never use
// @layer, @import or !important, so that a page can load them inside a
// cascade layer of its own and still override any rule (docs/DESIGN.md,
// CSS). @media stays legal.
func TestStylesheetCascadeSafe(t *testing.T) {
	importantRe := regexp.MustCompile(`!\s*important`)
	sheets := []struct {
		name, css string
	}{
		{"Stylesheet()", Stylesheet()},
		{"DefaultTheme().CSS()", DefaultTheme().CSS()},
		{"TraceTheme().CSS()", TraceTheme().CSS()},
	}
	for _, s := range sheets {
		lower := strings.ToLower(s.css)
		for _, bad := range []string{"@layer", "@import"} {
			if strings.Contains(lower, bad) {
				t.Errorf("%s contains %s", s.name, bad)
			}
		}
		if importantRe.MatchString(lower) {
			t.Errorf("%s contains !important", s.name)
		}
		if !strings.Contains(lower, "@media") {
			t.Errorf("%s has no @media rule; the check may be reading the wrong text", s.name)
		}
	}
}
