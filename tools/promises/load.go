package promises

import (
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"slices"
	"strings"
)

const idDigits = `-\d{2,}$`

type state struct {
	features   []Feature
	order      []string
	promises   map[string]Promise
	broken     []string
	untested   []string
	unreadable bool
}

func (loaded *state) unreadableFile(problems ...string) []string {
	loaded.unreadable = true
	return problems
}

func hasWeight(weight string) bool {
	return slices.Contains([]string{WeightSerious, WeightNormal, WeightSmall}, weight)
}

func (loaded *state) check(feature Feature) []string {
	var problems []string
	file := ListDir + "/" + feature.Name + listSuffix
	pattern := regexp.MustCompile("^" + regexp.QuoteMeta(feature.Name) + idDigits)
	for _, promise := range feature.Promises {
		if !pattern.MatchString(promise.ID) {
			problems = append(problems, fmt.Sprintf("%s: id %q must be %q and two or more digits: rename it", file, promise.ID, feature.Name+"-"))
		}
		if loaded.has(promise.ID) {
			problems = append(problems, fmt.Sprintf("%s: %s is repeated: give each promise its own id", file, promise.ID))
		} else {
			loaded.promises[promise.ID] = promise
			loaded.order = append(loaded.order, promise.ID)
		}
		problems = append(problems, promiseProblems(file, promise)...)
	}
	return problems
}

func promiseProblems(file string, promise Promise) []string {
	var problems []string
	if strings.TrimSpace(promise.Says) == "" {
		problems = append(problems, fmt.Sprintf("%s: %s: says is empty: write what gavel must do", file, promise.ID))
	}
	if strings.TrimSpace(promise.Check) == "" {
		problems = append(problems, fmt.Sprintf("%s: %s: check is empty: write how to see that it is kept", file, promise.ID))
	}
	if !hasWeight(promise.Weight) {
		problems = append(problems, fmt.Sprintf("%s: %s: weight %q is unknown: use serious, normal or small", file, promise.ID, promise.Weight))
	}
	return problems
}

func (loaded *state) loadFeature(source files, name string) []string {
	file := ListDir + "/" + name
	data, err := source.read(file)
	if err != nil {
		return loaded.unreadableFile(fmt.Sprintf("%s cannot be read: %v", file, err))
	}
	feature, found, problems := decodeOne[Feature](file, data)
	if !found {
		return loaded.unreadableFile(file + " is empty: write the feature and its promises")
	}
	if len(problems) > 0 {
		return loaded.unreadableFile(problems...)
	}
	feature.Name = strings.TrimSuffix(name, listSuffix)
	loaded.features = append(loaded.features, feature)
	return loaded.check(feature)
}

func (loaded *state) loadList(source files) []string {
	names, err := source.names(ListDir)
	if err != nil {
		return loaded.unreadableFile(fmt.Sprintf("%s cannot be listed: %v", ListDir, err))
	}
	var problems []string
	found := false
	for _, name := range names {
		if strings.HasSuffix(name, listSuffix) {
			found = true
			problems = append(problems, loaded.loadFeature(source, name)...)
		}
	}
	if !found {
		return loaded.unreadableFile(ListDir + " has no list: write one file per feature, promises/list/<feature>.yml")
	}
	return problems
}

func (loaded *state) loadNames(source files, file string) ([]string, []string) {
	data, err := source.read(file)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, loaded.unreadableFile(fmt.Sprintf("%s cannot be read: %v", file, err))
	}
	names, _, problems := decodeOne[[]string](file, data)
	if len(problems) > 0 {
		return nil, loaded.unreadableFile(problems...)
	}
	return names, nil
}

func (loaded *state) checkNames(file string, names []string) []string {
	var problems []string
	seen := map[string]bool{}
	for _, name := range names {
		switch {
		case seen[name]:
			problems = append(problems, fmt.Sprintf("%s: %s is repeated: list each id once", file, name))
		case !loaded.has(name):
			problems = append(problems, fmt.Sprintf("%s: %s is not in the list: take it out, or ask the owner to add the promise", file, name))
		}
		seen[name] = true
	}
	return problems
}

func (loaded *state) has(identifier string) bool {
	_, found := loaded.promises[identifier]
	return found
}

func load(source files) (state, []string) {
	loaded := state{promises: map[string]Promise{}}
	problems := loaded.loadList(source)
	var more []string
	loaded.broken, more = loaded.loadNames(source, BrokenPath)
	problems = append(problems, more...)
	loaded.untested, more = loaded.loadNames(source, UntestedPath)
	problems = append(problems, more...)
	problems = append(problems, loaded.checkNames(BrokenPath, loaded.broken)...)
	problems = append(problems, loaded.checkNames(UntestedPath, loaded.untested)...)
	for _, identifier := range loaded.broken {
		if slices.Contains(loaded.untested, identifier) {
			problems = append(problems, fmt.Sprintf("%s is in broken.yml and in untested.yml: a promise is only one of the two, keep it in the right one", identifier))
		}
	}
	return loaded, problems
}
