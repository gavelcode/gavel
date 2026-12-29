package archconfig_test

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/usegavel/gavel/core/gavelspace/infrastructure/archconfig"
)

const goType = `!!|map\[|\[\]|DTO|unmarshal|\*?int\b|float64|\bstring\b|archconfig|yaml\.`

func TestParse_AValueOfAnotherKindInAnyPlaceIsSaidWithoutGoTypes(t *testing.T) {
	places := []string{
		"version: %s\nlayers: {a: [x]}",
		"version: 1\nmodule: %s\nlayers: {a: [x]}",
		"version: 1\nlayers: %s",
		"version: 1\nlayers: {a: %s}",
		"version: 1\nlayers: {a: [%s]}",
		"version: 1\nlayers: {a: [x]}\nrules: %s",
		"version: 1\nlayers: {a: [x]}\nrules: [%s]",
		"version: 1\nlayers: {a: [x]}\nrules: [{name: %s}]",
		"version: 1\nlayers: {a: [x]}\nrules: [{name: r, source: a, deny: %s}]",
		"version: 1\nlayers: {a: [x]}\ndetect_cycles: %s",
		"version: 1\nlayers: {a: [x]}\ngeneric: %s",
		"version: 1\nlayers: {a: [x]}\ngeneric: {no_circular_deps: %s}",
	}
	for _, kind := range []string{"[a, b]", "{a: b}", "text", "7", "true"} {
		for _, place := range places {
			document := fmt.Sprintf(place, kind)

			_, err := archconfig.Parse([]byte(document))

			if err != nil {
				assert.NotRegexp(t, goType, err.Error(), document)
			}
		}
	}
}
