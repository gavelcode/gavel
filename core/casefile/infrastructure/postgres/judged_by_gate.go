package postgres

import (
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/verdict"
)

func judgedByGateOf(caseFile string) (statement string, args []any) {
	always := verdict.AlwaysThere()
	args = make([]any, 0, len(always))
	for _, subtype := range always {
		args = append(args, subtype.String())
	}
	return "EXISTS (SELECT 1 FROM rulings gated WHERE gated.casefile_id = " + caseFile + ".id AND gated.subtype NOT IN (" + placeholders(len(always)) + "))", args
}
