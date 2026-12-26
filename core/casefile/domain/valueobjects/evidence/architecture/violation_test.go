package architecture_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/architecture"
)

func TestNewArchitectureViolation(t *testing.T) {
	tests := []struct {
		name      string
		rule      string
		sourcePkg string
		targetPkg string
		message   string
		wantErr   bool
	}{
		{
			name:      "shouldCreateWithAllFields",
			rule:      "layer-dependency",
			sourcePkg: "internal/domain/foo",
			targetPkg: "internal/infrastructure/bar",
			message:   "domain imports infrastructure",
		},
		{
			name:      "shouldCreateWithEmptyTargetPkg",
			rule:      "circular-dependency",
			sourcePkg: "internal/domain",
			targetPkg: "",
			message:   "circular dependency detected",
		},
		{
			name:      "shouldRejectEmptyRule",
			rule:      "",
			sourcePkg: "internal/domain",
			targetPkg: "internal/infra",
			message:   "msg",
			wantErr:   true,
		},
		{
			name:      "shouldRejectBlankRule",
			rule:      "   ",
			sourcePkg: "internal/domain",
			targetPkg: "internal/infra",
			message:   "msg",
			wantErr:   true,
		},
		{
			name:      "shouldRejectEmptySourcePkg",
			rule:      "layer-dependency",
			sourcePkg: "",
			targetPkg: "internal/infra",
			message:   "msg",
			wantErr:   true,
		},
		{
			name:      "shouldRejectEmptyMessage",
			rule:      "layer-dependency",
			sourcePkg: "internal/domain",
			targetPkg: "internal/infra",
			message:   "",
			wantErr:   true,
		},
	}

	for _, tcase := range tests {
		t.Run(tcase.name, func(t *testing.T) {
			archViol, err := architecture.NewViolation(tcase.rule, tcase.sourcePkg, tcase.targetPkg, tcase.message)

			if tcase.wantErr {
				require.Error(t, err)
				assert.ErrorIs(t, err, architecture.ErrInvalidViolation)
				return
			}

			require.NoError(t, err)
			assert.Equal(t, tcase.rule, archViol.Rule())
			assert.Equal(t, tcase.sourcePkg, archViol.SourcePkg())
			assert.Equal(t, tcase.targetPkg, archViol.TargetPkg())
			assert.Equal(t, tcase.message, archViol.Message())
		})
	}
}

func TestViolationWithoutLayersHasTheIdentityOfTheOldTools(t *testing.T) {
	violation, err := architecture.NewViolation("layer", "api", "domain", "bad import")
	require.NoError(t, err)

	assert.Equal(t, "layer:api:domain", violation.ID())
	assert.Equal(t, violation.ID(), architecture.NewViolationID("layer", "api", "domain", architecture.Layers{}).String())
	assert.False(t, violation.Layers().AreStated())
}

func TestViolationBetweenLayersIsKnownByItsPackages(t *testing.T) {
	violation, err := architecture.NewViolation("layer", "internal/ui/a", "internal/infra/b", "bad import", architecture.BetweenLayers("ui", "infra"))
	require.NoError(t, err)

	assert.Equal(t, "layer:internal/ui/a->internal/infra/b", violation.ID())
	assert.Equal(t, architecture.LayersBetween("ui", "infra"), violation.Layers())
	assert.True(t, violation.Layers().AreStated())
	assert.Equal(t, violation.ID(), architecture.NewViolationID("layer", "internal/ui/a", "internal/infra/b", architecture.LayersBetween("ui", "infra")).String())
}

func TestTheIdentityBetweenPackagesIsNotTheOneBetweenLayers(t *testing.T) {
	stated, err := architecture.NewViolation("r", "domain", "infrastructure", "m", architecture.BetweenLayers("domain", "infrastructure"))
	require.NoError(t, err)
	former, err := architecture.NewViolation("r", "domain", "infrastructure", "m")
	require.NoError(t, err)

	assert.Equal(t, "r:domain->infrastructure", stated.ID())
	assert.Equal(t, "r:domain:infrastructure", former.ID())
	assert.NotEqual(t, stated.ID(), former.ID())
}

func TestViolationFormerIDIsTheNameOfTheLayers(t *testing.T) {
	violation, err := architecture.NewViolation("r", "ui/a", "infra/b", "m", architecture.BetweenLayers("ui", "infra"))
	require.NoError(t, err)

	former, known := violation.FormerID()

	assert.True(t, known)
	assert.Equal(t, "r:ui:infra", former.String())
}

func TestViolationWithoutLayersHasNoFormerID(t *testing.T) {
	violation, err := architecture.NewViolation("r", "ui/a", "infra/b", "m")
	require.NoError(t, err)

	_, known := violation.FormerID()

	assert.False(t, known)
}

func TestViolationRefusesOnlyOneLayer(t *testing.T) {
	for _, layers := range [][2]string{{"ui", ""}, {"", "infra"}, {"ui", "  "}, {" ", "infra"}} {
		_, err := architecture.NewViolation("r", "a", "b", "m", architecture.BetweenLayers(layers[0], layers[1]))

		assert.ErrorIs(t, err, architecture.ErrInvalidViolation, "%q", layers)
	}
}

func TestViolationWithBothLayersBlankIsNotStated(t *testing.T) {
	violation, err := architecture.NewViolation("r", "a", "b", "m", architecture.BetweenLayers("", " "))

	require.NoError(t, err)
	assert.False(t, violation.Layers().AreStated())
	assert.Equal(t, "r:a:b", violation.ID())
}

func TestViolationIDKeepsAnEmptyTarget(t *testing.T) {
	assert.Equal(t, "cycle:a:", architecture.NewViolationID("cycle", "a", "", architecture.Layers{}).String())
}

func TestAViolationSaysItsSourceDirectoryOnlyWhenItsPackageIsWrittenAsAPath(t *testing.T) {
	tests := []struct {
		sourcePkg string
		want      string
		known     bool
	}{
		{"internal/domain/payment", "internal/domain/payment", true},
		{"app", "app", true},
		{"pkg/v1.2/api", "pkg/v1.2/api", true},
		{"com.api", "", false},
		{"a.b.c", "", false},
		{"main.go", "", false},
		{".", "", false},
	}
	for _, tcase := range tests {
		t.Run(tcase.sourcePkg, func(t *testing.T) {
			violation, err := architecture.NewViolation("rule", tcase.sourcePkg, "other", "message")
			require.NoError(t, err)

			directory, known := violation.SourceDirectory()

			assert.Equal(t, tcase.known, known)
			assert.Equal(t, tcase.want, directory)
		})
	}
}
