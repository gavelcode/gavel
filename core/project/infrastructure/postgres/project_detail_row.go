package postgres

import "time"

type projectDetailRow struct {
	id, key, name, targetPattern, defaultBranch string
	createdAt                                   time.Time
	languages                                   []string
	qgRules                                     []qgRuleRow
}
