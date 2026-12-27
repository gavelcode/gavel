package architecture_test

import (
	"math/rand"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/architecture"
)

func dependency(t *testing.T, sourceLayer, targetLayer, sourcePkg, targetPkg, file string, line int) architecture.LayerDependency {
	t.Helper()
	made, err := architecture.NewLayerDependency(sourceLayer, targetLayer, sourcePkg, targetPkg, file, line)
	require.NoError(t, err)
	return made
}

func between(t *testing.T, sourceLayer, targetLayer string) architecture.LayerDependency {
	t.Helper()
	return dependency(t, sourceLayer, targetLayer, sourceLayer+"/pkg", targetLayer+"/pkg", sourceLayer+"/pkg/file.go", 3)
}

func cyclesOf(t *testing.T, dependencies ...architecture.LayerDependency) []architecture.Violation {
	t.Helper()
	found, err := architecture.CyclesOf(dependencies)
	require.NoError(t, err)
	return found
}

func TestLayersThatDoNotDependOnOneAnotherInACircleAreNoViolation(t *testing.T) {
	assert.Empty(t, cyclesOf(t))
	assert.Empty(t, cyclesOf(t, between(t, "ui", "domain"), between(t, "domain", "kernel"), between(t, "ui", "kernel")))
}

func TestALayerThatImportsItselfIsNotACircle(t *testing.T) {
	assert.Empty(t, cyclesOf(t, between(t, "domain", "domain")))
}

func TestTwoLayersThatImportEachOtherAreOneViolation(t *testing.T) {
	found := cyclesOf(t, between(t, "domain", "infra"), between(t, "infra", "domain"))

	require.Len(t, found, 1)
	assert.Equal(t, architecture.CycleRule, found[0].Rule())
	assert.Equal(t, "detect_cycles:domain,infra:", found[0].ID())
}

func TestTheMessageNamesTheCircleAndOneImportForEachStep(t *testing.T) {
	found := cyclesOf(t,
		dependency(t, "domain", "infra", "internal/domain/a", "internal/infra/b", "internal/domain/a/a.go", 7),
		dependency(t, "infra", "app", "internal/infra/b", "internal/app/c", "internal/infra/b/b.go", 12),
		dependency(t, "app", "domain", "internal/app/c", "internal/domain/a", "internal/app/c/c.go", 4),
	)

	require.Len(t, found, 1)
	assert.Equal(t,
		"layers app, domain, infra depend on one another in a circle: app -> domain (internal/app/c/c.go:4 imports internal/domain/a), domain -> infra (internal/domain/a/a.go:7 imports internal/infra/b), infra -> app (internal/infra/b/b.go:12 imports internal/app/c)",
		found[0].Message())
}

func TestTheIdentityIsTheSameWhenAnImportMovesToAnotherPackageOrFile(t *testing.T) {
	before := cyclesOf(t,
		dependency(t, "domain", "infra", "internal/domain/a", "internal/infra/b", "internal/domain/a/a.go", 7),
		dependency(t, "infra", "domain", "internal/infra/b", "internal/domain/a", "internal/infra/b/b.go", 12),
	)
	after := cyclesOf(t,
		dependency(t, "domain", "infra", "internal/domain/z", "internal/infra/y", "internal/domain/z/z.go", 2),
		dependency(t, "infra", "domain", "internal/infra/x", "internal/domain/z", "internal/infra/x/x.go", 90),
	)

	require.Len(t, before, 1)
	require.Len(t, after, 1)
	assert.Equal(t, before[0].ID(), after[0].ID())
	assert.NotEqual(t, before[0].Message(), after[0].Message())
}

func TestTheIdentityChangesWhenTheLayersOfTheCircleChange(t *testing.T) {
	two := cyclesOf(t, between(t, "domain", "infra"), between(t, "infra", "domain"))
	other := cyclesOf(t, between(t, "domain", "app"), between(t, "app", "domain"))
	three := cyclesOf(t, between(t, "domain", "infra"), between(t, "infra", "app"), between(t, "app", "domain"))

	assert.NotEqual(t, two[0].ID(), other[0].ID())
	assert.NotEqual(t, two[0].ID(), three[0].ID())
}

func TestTheSameDependenciesInAnyOrderGiveTheSameViolations(t *testing.T) {
	dependencies := []architecture.LayerDependency{
		dependency(t, "a", "b", "a/one", "b/one", "a/one/x.go", 1),
		dependency(t, "a", "b", "a/two", "b/two", "a/two/x.go", 1),
		dependency(t, "b", "c", "b/one", "c/one", "b/one/x.go", 5),
		dependency(t, "c", "a", "c/one", "a/one", "c/one/x.go", 9),
		dependency(t, "c", "a", "c/two", "a/two", "c/two/x.go", 2),
		dependency(t, "x", "y", "x/one", "y/one", "x/one/x.go", 1),
		dependency(t, "y", "x", "y/one", "x/one", "y/one/x.go", 1),
	}
	expected := cyclesOf(t, dependencies...)
	require.Len(t, expected, 2)

	random := rand.New(rand.NewSource(7))
	for range 20 {
		shuffled := append([]architecture.LayerDependency(nil), dependencies...)
		random.Shuffle(len(shuffled), func(i, j int) { shuffled[i], shuffled[j] = shuffled[j], shuffled[i] })
		assert.Equal(t, expected, cyclesOf(t, shuffled...))
	}
}

func TestEachGroupOfLayersThatDependOnOneAnotherIsOneViolation(t *testing.T) {
	found := cyclesOf(t,
		between(t, "a", "b"), between(t, "b", "a"), between(t, "b", "c"), between(t, "c", "b"),
		between(t, "x", "y"), between(t, "y", "x"),
		between(t, "z", "a"),
	)

	require.Len(t, found, 2)
	assert.Equal(t, "detect_cycles:a,b,c:", found[0].ID())
	assert.Equal(t, "detect_cycles:x,y:", found[1].ID())
	assert.Contains(t, found[0].Message(), "layers a, b, c depend on one another in a circle: a -> b")
}

func TestAViolationOfACircleIsNotInADirectory(t *testing.T) {
	found := cyclesOf(t, between(t, "domain", "infra"), between(t, "infra", "domain"))

	_, known := found[0].SourceDirectory()
	assert.False(t, known)
	assert.False(t, found[0].Layers().AreStated())
}

func TestADependencyNeedsItsLayersAndItsPackages(t *testing.T) {
	cases := map[string][6]string{
		"source layer": {"", "b", "a/p", "b/p", "a/p/f.go", "1"},
		"target layer": {"a", " ", "a/p", "b/p", "a/p/f.go", "1"},
		"source pkg":   {"a", "b", "", "b/p", "a/p/f.go", "1"},
		"target pkg":   {"a", "b", "a/p", "", "a/p/f.go", "1"},
	}
	for name, parts := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := architecture.NewLayerDependency(parts[0], parts[1], parts[2], parts[3], parts[4], 1)
			assert.ErrorIs(t, err, architecture.ErrInvalidLayerDependency)
		})
	}
}
