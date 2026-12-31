package storedverdicts_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/usegavel/gavel/core/casefile/application/storedverdicts"
)

func TestNamedFiles(t *testing.T) {
	cases := map[string]struct {
		files []string
		said  string
	}{
		"none":      {nil, ""},
		"one":       {[]string{"a.go"}, "a.go"},
		"five":      {[]string{"a", "b", "c", "d", "e"}, "a, b, c, d, e"},
		"six":       {[]string{"a", "b", "c", "d", "e", "f"}, "a, b, c, d, e and 1 more"},
		"a hundred": {make([]string, 100), ", , , ,  and 95 more"},
	}
	for name, each := range cases {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, each.said, storedverdicts.NamedFiles(each.files))
		})
	}
}
