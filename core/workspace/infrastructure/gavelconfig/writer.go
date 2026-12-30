package gavelconfig

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"

	"github.com/usegavel/gavel/core/workspace/domain/valueobjects/analysisplan"
	"github.com/usegavel/gavel/core/workspace/domain/valueobjects/declaration"
	"github.com/usegavel/gavel/core/workspace/domain/valueobjects/declaredproject"
)

const (
	folderPermission  = 0o755
	publicPermission  = 0o644
	privatePermission = 0o600
	ownerReadWrite    = 0o600
)

func Write(path string, declared declaration.Declaration) error {
	dto, err := declarationDTO(declared)
	if err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	data, err := yaml.Marshal(dto)
	if err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	mode := os.FileMode(publicPermission)
	if declared.Workspace().Server().Token() != "" {
		mode = privatePermission
	}
	return replaceFile(path, data, mode)
}

func Copy(source, path string) error {
	data, err := os.ReadFile(source)
	if err != nil {
		return fmt.Errorf("read %s to copy it: %w", source, err)
	}
	info, err := os.Stat(source)
	if err != nil {
		return fmt.Errorf("read %s to copy it: %w", source, err)
	}
	return replaceFile(path, data, info.Mode().Perm())
}

func replaceFile(path string, data []byte, wanted os.FileMode) error {
	target := path
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		target = resolved
	}
	mode := wanted | ownerReadWrite
	if info, err := os.Stat(target); err == nil {
		mode = (info.Mode().Perm() & wanted) | ownerReadWrite
	}
	folder := filepath.Dir(target)
	if err := os.MkdirAll(folder, folderPermission); err != nil {
		return fmt.Errorf("create the folder of %s: %w", path, err)
	}
	temporary, err := os.CreateTemp(folder, ".gavel-config-*")
	if err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	name := temporary.Name()
	if err := writeAndClose(temporary, data); err != nil {
		return fmt.Errorf("write %s: %w", path, abandon(name, err))
	}
	if err := os.Chmod(name, mode); err != nil {
		return fmt.Errorf("write %s: %w", path, abandon(name, err))
	}
	if err := os.Rename(name, target); err != nil {
		return fmt.Errorf("replace %s: %w", path, abandon(name, err))
	}
	return nil
}

func abandon(temporary string, cause error) error {
	if err := os.Remove(temporary); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return errors.Join(cause, err)
	}
	return cause
}

func writeAndClose(file *os.File, data []byte) error {
	_, writeErr := file.Write(data)
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return fmt.Errorf("write the temporary file: %w", err)
	}
	return nil
}

func declarationDTO(declared declaration.Declaration) (configDTO, error) {
	projects := declared.Projects().List()
	dto := configDTO{
		Name:        declared.Name().String(),
		BazelConfig: declared.Workspace().BazelConfigs(),
	}
	if server := declared.Workspace().Server(); server.IsConfigured() {
		dto.Server = serverDTO{URL: server.URL(), Token: server.Token()}
	}
	branch, err := sharedBranch(projects)
	if err != nil {
		return configDTO{}, err
	}
	dto.DefaultBranch = branch
	dto.Projects = make([]projectDTO, 0, len(projects))
	for _, project := range projects {
		dto.Projects = append(dto.Projects, projectToDTO(project))
	}
	return dto, nil
}

func sharedBranch(projects []declaredproject.Project) (*string, error) {
	var shared *string
	for index, project := range projects {
		branch, follows := project.DefaultBranch()
		switch {
		case index == 0 && follows:
			shared = &branch
		case index == 0:
		case follows != (shared != nil) || (follows && branch != *shared):
			return nil, fmt.Errorf("the projects follow different default branches and the file has only one default_branch")
		}
	}
	return shared, nil
}

func projectToDTO(project declaredproject.Project) projectDTO {
	plan := project.Plan()
	dto := projectDTO{
		Name:            project.Name(),
		Pattern:         project.Pattern().String(),
		Tooling:         plan.Selection(),
		Gate:            gateToDTO(project.Gate()),
		CoverageOptions: coverageOptionsToDTO(plan.CoverageOptions()),
		Bridges:         bridgesToDTO(plan.Bridges()),
	}
	for _, exclude := range plan.Scope().Excludes() {
		dto.Exclude = append(dto.Exclude, exclude.String())
	}
	return dto
}

func coverageOptionsToDTO(options analysisplan.CoverageOptions) *coverageOptionsDTO {
	dto := coverageOptionsDTO{
		TestSizeFilters:       options.TestSizeFilters(),
		TestTagFilters:        options.TestTagFilters(),
		InstrumentationFilter: options.InstrumentationFilter(),
	}
	if dto == (coverageOptionsDTO{}) {
		return nil
	}
	return &dto
}

func bridgesToDTO(bridges []analysisplan.Bridge) []bridgeDTO {
	dtos := make([]bridgeDTO, 0, len(bridges))
	for _, bridge := range bridges {
		dtos = append(dtos, bridgeDTO{
			Name:        bridge.Name(),
			Aspect:      bridge.Aspect(),
			SARIFSuffix: bridge.SARIFSuffix(),
			BuildFlags:  bridge.BuildFlags(),
		})
	}
	return dtos
}

func gateToDTO(rules []declaredproject.GateRule) qualityGateDTO {
	var gate qualityGateDTO
	for _, rule := range rules {
		switch rule.Kind() {
		case declaredproject.KindFindings:
			gate.Findings = &findingsRuleDTO{MaxError: rule.MaxError(), MaxWarning: rule.MaxWarning(), MaxNote: rule.MaxNote(), MinResolved: rule.MinResolved()}
		case declaredproject.KindCoverage:
			gate.Coverage = &coverageRuleDTO{Min: rule.Min(), MinDelta: rule.MinDelta()}
		case declaredproject.KindNewCodeCoverage:
			gate.NewCodeCoverage = &newCodeCoverageRuleDTO{Min: rule.Min()}
		case declaredproject.KindArchitectureViolations:
			gate.Violations = &violationsRuleDTO{Max: rule.Max(), MinResolved: rule.MinResolved()}
		case declaredproject.KindLicense:
			gate.License = &licenseRuleDTO{Forbidden: rule.Forbidden()}
		}
	}
	return gate
}

type DeclarationFile struct{}

func NewDeclarationFile() *DeclarationFile { return &DeclarationFile{} }

func (*DeclarationFile) Locate(workspace, explicit string) (string, bool) {
	return Locate(workspace, explicit)
}

func (*DeclarationFile) Write(path string, declared declaration.Declaration) error {
	return Write(path, declared)
}

func (*DeclarationFile) Copy(source, path string) error { return Copy(source, path) }

func (*DeclarationFile) Landing(path string) (string, bool) { return Landing(path) }

func (*DeclarationFile) Present(path string) bool { return Present(path) }

func (*DeclarationFile) Read(path string) ([]byte, fs.FileMode, error) { return Read(path) }

func (*DeclarationFile) Stage(data []byte) (string, func(), error) { return Stage(data) }

func (*DeclarationFile) Put(path string, data []byte, perm fs.FileMode) error {
	return Put(path, data, perm)
}

func (*DeclarationFile) Reads(path string) bool { return Reads(path) }
