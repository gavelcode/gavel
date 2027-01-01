package sourcecode

import (
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

type rustCrate struct {
	workspace string
	parsed    map[string]*rustParsed
}

type rustParsed struct {
	source rustSource
	ok     bool
}

func newRustCrate(workspace string) *rustCrate {
	return &rustCrate{workspace: workspace, parsed: make(map[string]*rustParsed)}
}

func (c *rustCrate) withContent(file string, content []byte) {
	source, ok := analyseRust(string(content))
	c.parsed[file] = &rustParsed{source: source, ok: ok}
}

func (c *rustCrate) parse(file string) (rustSource, bool) {
	if known, cached := c.parsed[file]; cached {
		return known.source, known.ok
	}
	content, err := os.ReadFile(filepath.Join(c.workspace, filepath.FromSlash(file)))
	if err != nil {
		c.parsed[file] = &rustParsed{}
		return rustSource{}, false
	}
	c.withContent(file, content)
	known := c.parsed[file]
	return known.source, known.ok
}

func (c *rustCrate) isWholeTestFile(file string, visiting map[string]bool) bool {
	if visiting[file] {
		return false
	}
	visiting[file] = true
	defer delete(visiting, file)
	if own, ok := c.parse(file); ok && own.wholeFile {
		return true
	}
	declarations := c.declarationsOf(file, conventionalParents(file))
	if len(declarations) == 0 {
		declarations = c.declarationsOf(file, c.siblings(file))
		declarations = onlyWithPath(declarations)
	}
	if len(declarations) == 0 {
		return false
	}
	for _, declaration := range declarations {
		if !declaration.underTest && !c.isWholeTestFile(declaration.parent, visiting) {
			return false
		}
	}
	return true
}

type rustDeclaration struct {
	parent    string
	underTest bool
	withPath  bool
}

func onlyWithPath(declarations []rustDeclaration) []rustDeclaration {
	var kept []rustDeclaration
	for _, declaration := range declarations {
		if declaration.withPath {
			kept = append(kept, declaration)
		}
	}
	return kept
}

func (c *rustCrate) declarationsOf(file string, parents []string) []rustDeclaration {
	var found []rustDeclaration
	for _, parent := range parents {
		source, ok := c.parse(parent)
		if !ok {
			continue
		}
		for _, module := range source.modules {
			for _, candidate := range fileCandidates(parent, module) {
				if candidate == file {
					found = append(found, rustDeclaration{parent: parent, underTest: module.underTest, withPath: module.path != ""})
					break
				}
			}
		}
	}
	return found
}

func conventionalParents(file string) []string {
	dir := path.Dir(file)
	switch path.Base(file) {
	case "lib.rs", "main.rs":
		return nil
	case "mod.rs":
		if dir == "." {
			return nil
		}
		dir = path.Dir(dir)
	}
	var parents []string
	for {
		parents = append(parents, joinClean(dir, "mod.rs"), joinClean(dir, "lib.rs"), joinClean(dir, "main.rs"))
		if dir == "." || dir == "/" {
			return parents
		}
		parents = append(parents, joinClean(path.Dir(dir), path.Base(dir)+".rs"))
		dir = path.Dir(dir)
	}
}

func joinClean(parts ...string) string {
	return path.Clean(path.Join(parts...))
}

func (c *rustCrate) siblings(file string) []string {
	dir := path.Dir(file)
	entries, err := os.ReadDir(filepath.Join(c.workspace, filepath.FromSlash(dir)))
	if err != nil {
		return nil
	}
	var names []string
	for _, entry := range entries {
		candidate := joinClean(dir, entry.Name())
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".rs") && candidate != file {
			names = append(names, candidate)
		}
	}
	sort.Strings(names)
	return names
}

func fileCandidates(parent string, module rustModuleDeclaration) []string {
	dir := path.Dir(parent)
	if module.path != "" {
		return []string{joinClean(append(append([]string{dir}, module.inline...), module.path)...)}
	}
	switch path.Base(parent) {
	case "mod.rs", "lib.rs", "main.rs":
	default:
		dir = path.Join(dir, strings.TrimSuffix(path.Base(parent), ".rs"))
	}
	base := joinClean(append([]string{dir}, module.inline...)...)
	return []string{joinClean(base, module.name+".rs"), joinClean(base, module.name, "mod.rs")}
}
