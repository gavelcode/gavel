package sourcecode

import (
	"go/ast"
	"go/parser"
	"go/token"
)

func goExecutableLines(file string, content []byte) map[int]bool {
	fileSet := token.NewFileSet()
	parsed, err := parser.ParseFile(fileSet, file, content, parser.ParseComments)
	if err != nil {
		return nil
	}
	if ast.IsGenerated(parsed) {
		return map[int]bool{}
	}
	lines := make(map[int]bool)
	lineOf := func(position token.Pos) int { return fileSet.Position(position).Line }
	mark := func(from, to int) {
		for line := from; line <= to; line++ {
			lines[line] = true
		}
	}
	ast.Inspect(parsed, func(node ast.Node) bool {
		statement, isStatement := node.(ast.Stmt)
		if !isStatement {
			return true
		}
		switch typed := statement.(type) {
		case *ast.BlockStmt, *ast.EmptyStmt, *ast.LabeledStmt:
		case *ast.IfStmt:
			mark(lineOf(typed.Pos()), lineOf(typed.Body.Lbrace))
		case *ast.ForStmt:
			mark(lineOf(typed.Pos()), lineOf(typed.Body.Lbrace))
		case *ast.RangeStmt:
			mark(lineOf(typed.Pos()), lineOf(typed.Body.Lbrace))
		case *ast.SwitchStmt:
			mark(lineOf(typed.Pos()), lineOf(typed.Body.Lbrace))
		case *ast.TypeSwitchStmt:
			mark(lineOf(typed.Pos()), lineOf(typed.Body.Lbrace))
		case *ast.SelectStmt:
			mark(lineOf(typed.Pos()), lineOf(typed.Body.Lbrace))
		case *ast.CaseClause:
			mark(lineOf(typed.Pos()), lineOf(typed.Colon))
		case *ast.CommClause:
			mark(lineOf(typed.Pos()), lineOf(typed.Colon))
		default:
			markSimple(statement, lineOf, mark)
		}
		return true
	})
	return lines
}

func markSimple(statement ast.Stmt, lineOf func(token.Pos) int, mark func(from, to int)) {
	first, last := lineOf(statement.Pos()), lineOf(statement.End())
	inner := make(map[int]bool)
	ast.Inspect(statement, func(node ast.Node) bool {
		literal, isLiteral := node.(*ast.FuncLit)
		if !isLiteral {
			return true
		}
		for line := lineOf(literal.Body.Lbrace) + 1; line <= lineOf(literal.Body.Rbrace); line++ {
			inner[line] = true
		}
		return false
	})
	for line := first; line <= last; line++ {
		if !inner[line] {
			mark(line, line)
		}
	}
}

func goGenerated(file string, content []byte) bool {
	parsed, err := parser.ParseFile(token.NewFileSet(), file, content, parser.PackageClauseOnly|parser.ParseComments)
	if err != nil {
		return false
	}
	return ast.IsGenerated(parsed)
}
