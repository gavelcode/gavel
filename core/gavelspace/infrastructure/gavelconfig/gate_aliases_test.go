package gavelconfig_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/gavelspace/infrastructure/gavelconfig"
)

func TestParseShouldKeepEveryRuleOfAGateSharedThroughYAMLReferences(t *testing.T) {
	const head = "name: my-monorepo\nprojects:\n"
	const first = "  - name: backend\n    pattern: //backend/...\n    quality_gate: &g\n      findings:\n      coverage: {min: 80}\n"
	const second = "  - name: frontend\n    pattern: //frontend/...\n"
	cases := map[string]struct {
		shared  string
		written string
	}{
		"the whole gate is an alias": {
			shared:  "    quality_gate: *g\n",
			written: "    quality_gate:\n      findings:\n      coverage: {min: 80}\n",
		},
		"the gate merges the shared one": {
			shared:  "    quality_gate:\n      <<: *g\n",
			written: "    quality_gate:\n      findings:\n      coverage: {min: 80}\n",
		},
		"an own key wins over a merged one": {
			shared:  "    quality_gate:\n      <<: *g\n      coverage: {min: 90}\n",
			written: "    quality_gate:\n      findings:\n      coverage: {min: 90}\n",
		},
		"an own empty rule wins over a merged one": {
			shared:  "    quality_gate:\n      <<: *g\n      coverage:\n",
			written: "    quality_gate:\n      findings:\n      coverage:\n",
		},
		"an own written rule wins over a merged empty one": {
			shared:  "    quality_gate:\n      <<: *g\n      findings: {max_error: 3}\n",
			written: "    quality_gate:\n      findings: {max_error: 3}\n      coverage: {min: 80}\n",
		},
		"the earlier merge of a list wins": {
			shared:  "    quality_gate:\n      <<: [*g, {coverage: {min: 50}, license: {forbidden: [GPL-3.0]}}]\n",
			written: "    quality_gate:\n      findings:\n      coverage: {min: 80}\n      license: {forbidden: [GPL-3.0]}\n",
		},
		"a merge inside a merged gate": {
			shared:  "    quality_gate:\n      <<: *outer\n",
			written: "    quality_gate:\n      findings:\n      coverage: {min: 80}\n      new_code_coverage:\n",
		},
		"a section is an alias to an empty one": {
			shared:  "    quality_gate:\n      new_code_coverage: *empty\n",
			written: "    quality_gate:\n      new_code_coverage:\n",
		},
		"the project merges a project whose gate is shared": {
			shared:  "    <<: *project\n",
			written: "    quality_gate:\n      findings:\n      coverage: {min: 80}\n",
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			extras := "  - name: outer\n    pattern: //outer/...\n    quality_gate: &outer\n      <<: *g\n      new_code_coverage: &empty\n"
			projectAnchor := "  - &project\n    name: anchor\n    pattern: //anchor/...\n    quality_gate: *g\n"
			shared := head + first + extras + projectAnchor + second + tc.shared
			expected := head + first + extras + projectAnchor + second + tc.written

			sharedConfig, err := gavelconfig.Parse([]byte(shared))
			require.NoError(t, err)
			writtenConfig, err := gavelconfig.Parse([]byte(expected))
			require.NoError(t, err)

			got := sharedConfig.Projects().List()
			want := writtenConfig.Projects().List()
			require.Len(t, got, 4)
			assert.Equal(t, want[3].Gate(), got[3].Gate())
		})
	}
}
