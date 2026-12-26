package runner

import (
	"bytes"
	"os"
	"path"
	"path/filepath"
)

const sourceFilePrefix = "SF:"

func namedFromWorkspace(workspace string, test reportedTest, report []byte) []byte {
	pkg, _, err := mainRepositoryLabel(test.label)
	if err != nil || pkg == "" {
		return report
	}
	lines := bytes.Split(report, []byte("\n"))
	var belowPackage, belowWorkspace int
	for _, line := range lines {
		name, ok := bytes.CutPrefix(line, []byte(sourceFilePrefix))
		if !ok || filepath.IsAbs(string(name)) {
			continue
		}
		if isFile(filepath.Join(workspace, filepath.FromSlash(pkg), filepath.FromSlash(string(name)))) {
			belowPackage++
		}
		if isFile(filepath.Join(workspace, filepath.FromSlash(string(name)))) {
			belowWorkspace++
		}
	}
	if belowPackage <= belowWorkspace {
		return report
	}
	for index, line := range lines {
		name, ok := bytes.CutPrefix(line, []byte(sourceFilePrefix))
		if !ok || filepath.IsAbs(string(name)) {
			continue
		}
		if isFile(filepath.Join(workspace, filepath.FromSlash(pkg), filepath.FromSlash(string(name)))) {
			lines[index] = []byte(sourceFilePrefix + path.Join(pkg, string(name)))
		}
	}
	return bytes.Join(lines, []byte("\n"))
}

func isFile(name string) bool {
	info, err := os.Stat(name)
	return err == nil && info.Mode().IsRegular()
}
