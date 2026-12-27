package postgres

import (
	"time"

	"github.com/usegavel/gavel/core/project/domain/valueobjects/gatepolicy"
)

type projectDetailRow struct {
	id, key, name, targetPattern, defaultBranch string
	createdAt                                   time.Time
	languages                                   []string
	qgRules                                     []gatepolicy.Rule
	gateDecided                                 bool
}
