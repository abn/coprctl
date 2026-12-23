package sitewiki

import (
	"regexp"
	"testing"
)

// A custom property that is used but never defined silently drops the rule.
func TestStylesUseDefinedProperties(t *testing.T) {
	used := regexp.MustCompile(`var\(--([\w-]+)`)
	for _, f := range []string{"wiki.css", "../../index.html"} {
		src := read(t, f)
		for _, m := range used.FindAllStringSubmatch(src, -1) {
			if !regexp.MustCompile(`--` + m[1] + `\s*:`).MatchString(src) {
				t.Errorf("%s uses undefined --%s", f, m[1])
			}
		}
	}
}
