package contextmap

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	argumentCount = 2
	exitProblems  = 1
	exitUsage     = 2
	filePerm      = 0o644
	dirPerm       = 0o755
	usage         = "usage: contextmap draw|check|code <repository>\n"
)

type Result struct {
	Out  string
	Err  string
	Code int
}

func report(problems []string, success string) Result {
	if len(problems) == 0 {
		return Result{Out: success + "\n"}
	}
	noun := "problems"
	if len(problems) == 1 {
		noun = "problem"
	}
	return Result{Err: strings.Join(problems, "\n") + fmt.Sprintf("\n%d %s\n", len(problems), noun), Code: exitProblems}
}

func draw(repository string) Result {
	contextMap, structural, semantic := loadMap(repository)
	if problems := append(structural, semantic...); len(problems) > 0 {
		return report(problems, "")
	}
	path := filepath.Join(repository, filepath.FromSlash(DrawingPath))
	err := os.MkdirAll(filepath.Dir(path), dirPerm)
	if err == nil {
		err = os.WriteFile(path, []byte(Draw(contextMap)), filePerm)
	}
	if err != nil {
		return report([]string{fmt.Sprintf("cannot write %s: %v", DrawingPath, err)}, "")
	}
	return Result{Out: "wrote " + DrawingPath + "\n"}
}

func Run(args []string) Result {
	if len(args) != argumentCount {
		return Result{Err: usage, Code: exitUsage}
	}
	switch args[0] {
	case "draw":
		return draw(args[1])
	case "check":
		return report(CheckMap(args[1]), "context map is consistent")
	case "code":
		return report(CheckCode(args[1]), "code obeys the context map")
	}
	return Result{Err: usage, Code: exitUsage}
}
