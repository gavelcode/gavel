package promises

import (
	"context"
	"fmt"
	"strings"
)

const (
	exitProblems = 1
	exitUsage    = 2
	listArgs     = 2
	provenArgs   = 3
	keptArgs     = 3
	usage        = "usage: promises list <repository>\n       promises proven <repository> <results file>...\n       promises kept <repository> <git revision>\n"
)

type Result struct {
	Out  string
	Err  string
	Code int
}

func report(problems, lines []string) Result {
	out := ""
	if len(lines) > 0 {
		out = strings.Join(lines, "\n") + "\n"
	}
	if len(problems) == 0 {
		return Result{Out: out}
	}
	noun := "problems"
	if len(problems) == 1 {
		noun = "problem"
	}
	return Result{Out: out, Err: strings.Join(problems, "\n") + fmt.Sprintf("\n%d %s\n", len(problems), noun), Code: exitProblems}
}

func list(repository string) Result {
	loaded, problems := checkList(repository)
	if len(problems) > 0 {
		return report(problems, nil)
	}
	return report(nil, []string{fmt.Sprintf("the list is well formed: %d promises", len(loaded.order))})
}

func proven(args []string) Result {
	problems, success := CheckProven(args[0], args[1:])
	if len(problems) > 0 {
		return report(problems, nil)
	}
	return report(nil, []string{success})
}

func kept(ctx context.Context, repository, revision string) Result {
	problems, notes := CheckKept(ctx, repository, revision)
	return report(problems, notes)
}

func Run(ctx context.Context, args []string) Result {
	switch {
	case len(args) == listArgs && args[0] == "list":
		return list(args[1])
	case len(args) >= provenArgs && args[0] == "proven":
		return proven(args[1:])
	case len(args) == keptArgs && args[0] == "kept":
		return kept(ctx, args[1], args[2])
	}
	return Result{Err: usage, Code: exitUsage}
}
