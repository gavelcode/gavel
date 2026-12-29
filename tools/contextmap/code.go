package contextmap

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

const (
	coreDir        = "core"
	domainLayer    = "domain"
	infraLayer     = "infrastructure"
	applicationDir = "application"
	valueObjects   = "domain/valueobjects"
	repositories   = "repositories"
	repositoryTail = "Repository"
	moduleLine     = "module "
	relationShares = "shares"
	relationAsks   = "asks"
)

type sourceFile struct {
	path    string
	context string
	parts   []string
	imports []string
	types   []string
}

func (file sourceFile) layer() string {
	if len(file.parts) == 0 {
		return ""
	}
	return file.parts[0]
}

type relationUse struct {
	context string
	other   string
	kind    string
}

func moduleOf(repository string) (string, error) {
	data, err := os.ReadFile(filepath.Join(repository, "go.mod"))
	if err != nil {
		return "", fmt.Errorf("reading go.mod: %w", err)
	}
	for _, line := range strings.Split(string(data), "\n") {
		if module, found := strings.CutPrefix(strings.TrimSpace(line), moduleLine); found {
			return strings.TrimSpace(module), nil
		}
	}
	return "", fmt.Errorf("go.mod has no module line")
}

func production(name string) bool {
	return strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, "_test.go") && !strings.HasSuffix(name, ".gen.go")
}

func exportedTypes(parsed *ast.File) []string {
	var out []string
	for _, decl := range parsed.Decls {
		gen, isGen := decl.(*ast.GenDecl)
		if !isGen || gen.Tok != token.TYPE {
			continue
		}
		for _, spec := range gen.Specs {
			if typeSpec := spec.(*ast.TypeSpec); typeSpec.Name.IsExported() {
				out = append(out, typeSpec.Name.Name)
			}
		}
	}
	return out
}

func readFile(tree fs.FS, name, filePath string) (sourceFile, error) {
	data, err := fs.ReadFile(tree, filePath)
	if err != nil {
		return sourceFile{}, fmt.Errorf("reading %s: %w", filePath, err)
	}
	parsed, err := parser.ParseFile(token.NewFileSet(), filePath, data, parser.SkipObjectResolution)
	if err != nil {
		return sourceFile{}, fmt.Errorf("parsing %s: %w", filePath, err)
	}
	file := sourceFile{path: filePath, context: name, types: exportedTypes(parsed)}
	if inside := strings.TrimPrefix(path.Dir(filePath), coreDir+"/"+name); inside != "" {
		file.parts = strings.Split(strings.TrimPrefix(inside, "/"), "/")
	}
	for _, imported := range parsed.Imports {
		file.imports = append(file.imports, strings.Trim(imported.Path.Value, "\"`"))
	}
	return file, nil
}

func readSource(tree fs.FS, name string) ([]sourceFile, []string) {
	var files []sourceFile
	var problems []string
	walkErr := fs.WalkDir(tree, coreDir+"/"+name, func(filePath string, entry fs.DirEntry, err error) error {
		switch {
		case err != nil:
			problems = append(problems, fmt.Sprintf("%s cannot be read: %v", filePath, err))
		case entry.IsDir() && entry.Name() == name+"test":
			return fs.SkipDir
		case !entry.IsDir() && production(entry.Name()):
			file, readErr := readFile(tree, name, filePath)
			if readErr != nil {
				problems = append(problems, fmt.Sprintf("%s cannot be read: %v", filePath, readErr))
				break
			}
			files = append(files, file)
		}
		return nil
	})
	if walkErr != nil {
		problems = append(problems, fmt.Sprintf("%s/%s cannot be read: %v", coreDir, name, walkErr))
	}
	return files, problems
}

func scan(contextMap Map, repository string) ([]string, map[string][]sourceFile, []string) {
	var present, problems []string
	byContext := map[string][]sourceFile{}
	entries, err := os.ReadDir(filepath.Join(repository, coreDir))
	if err != nil {
		problems = append(problems, fmt.Sprintf("%s cannot be read: %v", coreDir, err))
	}
	tree := os.DirFS(repository)
	for _, entry := range entries {
		if !entry.IsDir() || entry.Name() == Plumbing {
			continue
		}
		found, readProblems := readSource(tree, entry.Name())
		problems = append(problems, readProblems...)
		if len(found) == 0 {
			continue
		}
		if _, known := contextMap.context(entry.Name()); !known {
			problems = append(problems, fmt.Sprintf("%s/%s is not a context of the map", coreDir, entry.Name()))
			continue
		}
		present = append(present, entry.Name())
		byContext[entry.Name()] = found
	}
	for _, ctx := range contextMap.Contexts {
		if !slices.Contains(present, ctx.Name) {
			problems = append(problems, fmt.Sprintf("context %q has no folder %s/%s with production code", ctx.Name, coreDir, ctx.Name))
		}
	}
	return present, byContext, problems
}

func declared(ctx Context, other string) string {
	shares, asks := slices.Contains(ctx.Shares, other), slices.Contains(ctx.Asks, other)
	switch {
	case shares && asks:
		return fmt.Sprintf("%s shares %s and asks %s", ctx.Name, other, other)
	case shares:
		return fmt.Sprintf("%s shares %s", ctx.Name, other)
	case asks:
		return fmt.Sprintf("%s asks %s", ctx.Name, other)
	}
	return fmt.Sprintf("%s has no relation with %s", ctx.Name, other)
}

func under(sub, dir string) bool {
	return sub == dir || strings.HasPrefix(sub, dir+"/")
}

func checkImports(contextMap Map, module string, files []sourceFile) ([]string, map[relationUse]bool) {
	var problems []string
	used := map[relationUse]bool{}
	prefix := module + "/" + coreDir + "/"
	for _, file := range files {
		ctx, _ := contextMap.context(file.context)
		for _, imported := range file.imports {
			rest, ours := strings.CutPrefix(imported, prefix)
			other, sub, _ := strings.Cut(rest, "/")
			if _, known := contextMap.context(other); !ours || other == file.context || !known {
				continue
			}
			switch {
			case under(sub, valueObjects):
				problems = append(problems, requireRelation(ctx, file, imported, other, relationShares, ctx.Shares, used)...)
			case under(sub, applicationDir) && file.layer() == infraLayer:
				problems = append(problems, requireRelation(ctx, file, imported, other, relationAsks, ctx.Asks, used)...)
			default:
				problems = append(problems, fmt.Sprintf("%s imports %s: the map allows only shares for %s/%s/%s and asks for %s/%s/%s from infrastructure, and %s", file.path, imported, coreDir, other, valueObjects, coreDir, other, applicationDir, declared(ctx, other)))
			}
		}
	}
	return problems, used
}

func requireRelation(ctx Context, file sourceFile, imported, other, kind string, allowed []string, used map[relationUse]bool) []string {
	if slices.Contains(allowed, other) {
		used[relationUse{ctx.Name, other, kind}] = true
		return nil
	}
	return []string{fmt.Sprintf("%s imports %s: it needs %s and the map declares %s", file.path, imported, kind, declared(ctx, other))}
}

func checkUnused(contextMap Map, present []string, used map[relationUse]bool) []string {
	var problems []string
	for _, ctx := range contextMap.Contexts {
		if !slices.Contains(present, ctx.Name) {
			continue
		}
		for _, other := range ctx.Shares {
			if !used[relationUse{ctx.Name, other, relationShares}] {
				problems = append(problems, fmt.Sprintf("%s shares %s but no file of %s/%s imports %s/%s/%s", ctx.Name, other, coreDir, ctx.Name, coreDir, other, valueObjects))
			}
		}
		for _, other := range ctx.Asks {
			if !used[relationUse{ctx.Name, other, relationAsks}] {
				problems = append(problems, fmt.Sprintf("%s asks %s but no file of %s/%s imports %s/%s/%s from its infrastructure", ctx.Name, other, coreDir, ctx.Name, coreDir, other, applicationDir))
			}
		}
	}
	return problems
}

func checkWords(ctx Context, files []sourceFile) []string {
	var problems []string
	var domainTypes []string
	for _, file := range files {
		if file.layer() != domainLayer {
			continue
		}
		domainTypes = append(domainTypes, file.types...)
		if len(file.parts) < 2 || file.parts[1] != repositories {
			continue
		}
		for _, name := range file.types {
			base, isRepository := strings.CutSuffix(name, repositoryTail)
			if isRepository && base != "" && !slices.ContainsFunc(ctx.Words, func(word Word) bool { return word.Name == base }) {
				problems = append(problems, fmt.Sprintf("%s/%s/%s/%s has %s but %s is not among the words of %s", coreDir, ctx.Name, domainLayer, repositories, name, base, ctx.Name))
			}
		}
	}
	for _, word := range ctx.Words {
		if !slices.Contains(domainTypes, word.Name) {
			problems = append(problems, fmt.Sprintf("word %s of %s is not an exported type of %s/%s/%s", word.Name, ctx.Name, coreDir, ctx.Name, domainLayer))
		}
	}
	return problems
}

func CheckCode(repository string) []string {
	contextMap, structural, semantic := loadMap(repository)
	if mapProblems := append(structural, semantic...); len(mapProblems) > 0 {
		return mapProblems
	}
	module, err := moduleOf(repository)
	if err != nil {
		return []string{err.Error()}
	}

	present, byContext, problems := scan(contextMap, repository)
	var files []sourceFile
	for _, name := range present {
		files = append(files, byContext[name]...)
	}

	importProblems, used := checkImports(contextMap, module, files)
	problems = append(problems, importProblems...)
	problems = append(problems, checkUnused(contextMap, present, used)...)
	for _, ctx := range contextMap.Contexts {
		if slices.Contains(present, ctx.Name) {
			problems = append(problems, checkWords(ctx, byContext[ctx.Name])...)
		}
	}
	return problems
}
