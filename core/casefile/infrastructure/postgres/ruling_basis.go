package postgres

import (
	"fmt"
	"strings"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/verdict"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
)

func rulingSubtypesOf(caseFile string) string {
	return "(SELECT COALESCE(string_agg(basis.subtype, ','), '') FROM rulings basis WHERE basis.casefile_id = " + caseFile + ".id)"
}

func judgedByGate(subtypes string) (bool, error) {
	var names []string
	if subtypes != "" {
		names = strings.Split(subtypes, ",")
	}
	basis, err := verdict.NewBasis(names)
	if err != nil {
		return false, database.Unreadable("the rulings of a case file", fmt.Errorf("what a run rests on: %w", err))
	}
	return basis.IncludesGate(), nil
}
