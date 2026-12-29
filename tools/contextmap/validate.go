package contextmap

import (
	"fmt"
	"slices"
	"strings"
)

func Validate(contextMap Map) []string {
	var problems []string
	owners := map[string]string{}
	for _, ctx := range contextMap.Contexts {
		problems = append(problems, validateContext(contextMap, ctx)...)
		for _, word := range ctx.Words {
			owner, taken := owners[word.Name]
			if taken && owner != ctx.Name {
				problems = append(problems, fmt.Sprintf("word %q is in two contexts: %s and %s", word.Name, owner, ctx.Name))
				continue
			}
			owners[word.Name] = ctx.Name
		}
	}
	for _, reopen := range contextMap.Reopen {
		if _, known := contextMap.context(reopen.Name); !known {
			problems = append(problems, fmt.Sprintf("reopen_when: %q is not a context of the map", reopen.Name))
		}
	}
	return append(problems, cycles(contextMap)...)
}

func validateContext(contextMap Map, ctx Context) []string {
	where := fmt.Sprintf("context %q", ctx.Name)
	var problems []string
	switch ctx.Kind {
	case "":
		problems = append(problems, where+": kind is missing")
	case KindCore, KindSupporting, KindGeneric:
	default:
		problems = append(problems, fmt.Sprintf("%s: kind %q is not %s, %s or %s", where, ctx.Kind, KindCore, KindSupporting, KindGeneric))
	}
	if ctx.Does == "" {
		problems = append(problems, where+": does is missing")
	}
	if len(ctx.Words) == 0 {
		problems = append(problems, where+": has no words")
	}
	for _, word := range ctx.Words {
		if word.Meaning == "" {
			problems = append(problems, fmt.Sprintf("%s: word %q has no meaning", where, word.Name))
		}
	}
	problems = append(problems, validateUses(contextMap, ctx, "shares", ctx.Shares)...)
	return append(problems, validateUses(contextMap, ctx, "asks", ctx.Asks)...)
}

func validateUses(contextMap Map, ctx Context, relation string, targets []string) []string {
	where := fmt.Sprintf("context %q", ctx.Name)
	var problems []string
	seen := map[string]bool{}
	for _, target := range targets {
		if seen[target] {
			problems = append(problems, fmt.Sprintf("%s: %s lists %q twice", where, relation, target))
			continue
		}
		seen[target] = true
		if target == ctx.Name {
			problems = append(problems, fmt.Sprintf("%s: %s itself", where, relation))
			continue
		}
		if _, known := contextMap.context(target); !known {
			problems = append(problems, fmt.Sprintf("%s: %s %q, which is not a context of the map", where, relation, target))
		}
	}
	return problems
}

func uses(contextMap Map, name string) []string {
	ctx, _ := contextMap.context(name)
	var out []string
	for _, target := range append(slices.Clone(ctx.Shares), ctx.Asks...) {
		if _, known := contextMap.context(target); known && target != name && !slices.Contains(out, target) {
			out = append(out, target)
		}
	}
	return out
}

func cycles(contextMap Map) []string {
	const (
		visiting = 1
		done     = 2
	)
	state := map[string]int{}
	var stack []string
	var found []string
	var visit func(name string)
	visit = func(name string) {
		state[name] = visiting
		stack = append(stack, name)
		for _, next := range uses(contextMap, name) {
			switch state[next] {
			case visiting:
				path := append(slices.Clone(stack[slices.Index(stack, next):]), next)
				found = append(found, "the relations make a cycle: "+strings.Join(path, " -> "))
			case 0:
				visit(next)
			}
		}
		stack = stack[:len(stack)-1]
		state[name] = done
	}
	for _, ctx := range contextMap.Contexts {
		if state[ctx.Name] == 0 {
			visit(ctx.Name)
		}
	}
	return found
}
