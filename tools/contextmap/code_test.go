package contextmap_test

import (
	"maps"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/usegavel/gavel/tools/contextmap"
)

const codeMap = `contexts:
  organization:
    kind: generic
    does: Keeps people.
    words:
      Tenant: An organization.
  project:
    kind: supporting
    does: Registers projects.
    words:
      Project: A part of a repository.
    shares: [organization]
  casefile:
    kind: core
    does: Judges runs.
    words:
      CaseFile: One run.
      Baseline: What was accepted.
    shares: [organization, project]
    asks: [project]
`

const module = "example.com/m"

func cleanRepository() map[string]string {
	return map[string]string{
		"go.mod":             "module " + module + "\n\ngo 1.26\n",
		contextmap.MapPath:   codeMap,
		"core/platform/p.go": "package platform\n",
		"core/organization/domain/aggregates/tenant/tenant.go": "package tenant\n\ntype Tenant struct{}\n",
		"core/organization/domain/valueobjects/id.go":          "package valueobjects\n\ntype TenantID string\n",
		"core/project/domain/aggregates/project/project.go":    "package project\n\nimport _ \"" + module + "/core/organization/domain/valueobjects\"\n\ntype Project struct{}\n",
		"core/project/domain/valueobjects/id.go":               "package valueobjects\n\ntype ProjectID string\n",
		"core/project/application/find/find.go":                "package find\n\ntype Query struct{}\n",
		"core/casefile/domain/aggregates/casefile/casefile.go": "package casefile\n\nimport (\n\t_ \"" + module + "/core/organization/domain/valueobjects\"\n\t_ \"" + module + "/core/project/domain/valueobjects\"\n)\n\ntype CaseFile struct{}\n",
		"core/casefile/domain/valueobjects/baseline.go":        "package valueobjects\n\ntype Baseline struct{}\n",
		"core/casefile/domain/repositories/baseline.go":        "package repositories\n\ntype BaselineRepository interface{}\n",
		"core/casefile/infrastructure/projectkeys/keys.go":     "package projectkeys\n\nimport _ \"" + module + "/core/project/application/find\"\n",
	}
}

func codeProblems(t *testing.T, change func(files map[string]string)) string {
	t.Helper()
	files := maps.Clone(cleanRepository())
	change(files)
	return strings.Join(contextmap.CheckCode(writeRepository(t, files)), "\n")
}

func TestCheckCode_PassesWhenTheCodeObeysTheMap(t *testing.T) {
	assert.Empty(t, contextmap.CheckCode(writeRepository(t, cleanRepository())))
}

func TestCheckCode_Folders(t *testing.T) {
	got := codeProblems(t, func(f map[string]string) {
		f["core/gavelspace/domain/g.go"] = "package domain\n"
		f[contextmap.MapPath] = codeMap + "  workspace:\n    kind: supporting\n    does: Reads.\n    words:\n      Plan: A plan.\n"
	})

	assert.Contains(t, got, "core/gavelspace is not a context of the map")
	assert.Contains(t, got, `context "workspace" has no folder core/workspace`)
	assert.NotContains(t, got, "core/platform")
}

func TestCheckCode_ImportThatNeedsAsksAndOnlyHasShares(t *testing.T) {
	got := codeProblems(t, func(f map[string]string) {
		f[contextmap.MapPath] = strings.Replace(codeMap, "    asks: [project]\n", "", 1)
	})

	assert.Contains(t, got, "core/casefile/infrastructure/projectkeys/keys.go imports "+module+"/core/project/application/find")
	assert.Contains(t, got, "needs asks and the map declares casefile shares project")
}

func TestCheckCode_ImportThatNeedsSharesAndHasNone(t *testing.T) {
	got := codeProblems(t, func(f map[string]string) {
		f[contextmap.MapPath] = strings.Replace(codeMap, "    shares: [organization, project]", "    shares: [organization]", 1)
	})

	assert.Contains(t, got, "core/casefile/domain/aggregates/casefile/casefile.go imports "+module+"/core/project/domain/valueobjects")
	assert.Contains(t, got, "needs shares")
}

func TestCheckCode_ImportOfInfrastructureOfAnotherContextIsNeverAllowed(t *testing.T) {
	got := codeProblems(t, func(f map[string]string) {
		f["core/casefile/application/judge/judge.go"] = "package judge\n\nimport _ \"" + module + "/core/project/infrastructure/postgres\"\n"
	})

	assert.Contains(t, got, "core/casefile/application/judge/judge.go imports "+module+"/core/project/infrastructure/postgres")
	assert.Contains(t, got, "the map allows only")
}

func TestCheckCode_ApplicationOfAnotherContextOutsideInfrastructureIsNeverAllowed(t *testing.T) {
	got := codeProblems(t, func(f map[string]string) {
		f["core/casefile/application/judge/judge.go"] = "package judge\n\nimport _ \"" + module + "/core/project/application/find\"\n"
	})

	assert.Contains(t, got, "core/casefile/application/judge/judge.go imports "+module+"/core/project/application/find")
}

func TestCheckCode_RelationOfTheMapNobodyUses(t *testing.T) {
	got := codeProblems(t, func(f map[string]string) {
		delete(f, "core/casefile/infrastructure/projectkeys/keys.go")
	})

	assert.Contains(t, got, "casefile asks project but no file of core/casefile imports core/project/application from its infrastructure")
	assert.NotContains(t, got, "shares")
}

func TestCheckCode_SharesOfTheMapNobodyUses(t *testing.T) {
	got := codeProblems(t, func(f map[string]string) {
		f["core/casefile/domain/aggregates/casefile/casefile.go"] = "package casefile\n\ntype CaseFile struct{}\n"
	})

	assert.Contains(t, got, "casefile shares organization but no file of core/casefile imports core/organization/domain/valueobjects")
	assert.Contains(t, got, "casefile shares project but no file of core/casefile imports core/project/domain/valueobjects")
}

func TestCheckCode_WordThatIsNotATypeOfTheDomain(t *testing.T) {
	got := codeProblems(t, func(f map[string]string) {
		f[contextmap.MapPath] = strings.Replace(codeMap, "Tenant: An organization.", "Ghost: Nothing.", 1)
	})

	assert.Contains(t, got, "word Ghost of organization is not an exported type of core/organization/domain")
}

func TestCheckCode_UnexportedTypeIsNotAWord(t *testing.T) {
	got := codeProblems(t, func(f map[string]string) {
		f["core/organization/domain/aggregates/tenant/tenant.go"] = "package tenant\n\ntype tenant struct{}\n"
	})

	assert.Contains(t, got, "word Tenant of organization is not an exported type")
}

func TestCheckCode_RepositoryOfATypeThatIsNotAWord(t *testing.T) {
	got := codeProblems(t, func(f map[string]string) {
		f["core/casefile/domain/repositories/dossier.go"] = "package repositories\n\ntype DossierRepository interface{}\n\ntype Repository interface{}\n"
	})

	assert.Contains(t, got, "core/casefile/domain/repositories has DossierRepository but Dossier is not among the words of casefile")
	assert.NotContains(t, got, "BaselineRepository")
}

func TestCheckCode_OnlyProductionCode(t *testing.T) {
	bad := "package x\n\nimport _ \"" + module + "/core/project/infrastructure/postgres\"\n"
	got := codeProblems(t, func(f map[string]string) {
		f["core/casefile/domain/a_test.go"] = bad
		f["core/casefile/domain/a.gen.go"] = bad
		f["core/casefile/casefiletest/helper.go"] = bad
	})

	assert.Empty(t, got)
}

func TestCheckCode_FileThatDoesNotParse(t *testing.T) {
	got := codeProblems(t, func(f map[string]string) {
		f["core/casefile/domain/broken.go"] = "package\n"
	})

	assert.Contains(t, got, "core/casefile/domain/broken.go cannot be read")
}

func TestCheckCode_MapThatCannotBeRead(t *testing.T) {
	got := strings.Join(contextmap.CheckCode(t.TempDir()), "\n")

	assert.Contains(t, got, ".gavel/context-map.yml cannot be read")
}

func TestCheckCode_ModuleThatCannotBeRead(t *testing.T) {
	got := codeProblems(t, func(f map[string]string) {
		delete(f, "go.mod")
	})

	assert.Contains(t, got, "go.mod")
}

func TestCheckCode_AMapWithProblemsIsNotComparedWithTheCode(t *testing.T) {
	got := codeProblems(t, func(f map[string]string) {
		f[contextmap.MapPath] = "contexts: ["
	})

	assert.Contains(t, got, "is not valid YAML")
}

func TestCheckCode_FolderWithOnlyTestsIsIgnored(t *testing.T) {
	got := codeProblems(t, func(files map[string]string) {
		files["core/test/integration/flow_test.go"] = "package integration_test\n"
		files["core/test/integration/generated.gen.go"] = "package integration\n"
	})

	assert.Empty(t, got)
}

func TestCheckCode_ContextWhoseFolderHasOnlyTestsHasNoFolder(t *testing.T) {
	got := codeProblems(t, func(files map[string]string) {
		files[contextmap.MapPath] = codeMap + "  workspace:\n    kind: supporting\n    does: Reads.\n    words:\n      Plan: A plan.\n"
		files["core/workspace/plan_test.go"] = "package workspace_test\n"
	})

	assert.Contains(t, got, `context "workspace" has no folder core/workspace`)
}

func TestCheckCode_FolderWithProductionCodeDeepInsideCounts(t *testing.T) {
	got := codeProblems(t, func(files map[string]string) {
		files["core/gavelspace/a/b/c/deep.go"] = "package c\n"
	})

	assert.Contains(t, got, "core/gavelspace is not a context of the map")
}
