package namedlist

import (
	"fmt"
	"strings"
)

type List struct {
	items []string
}

func New(items []string) List {
	copied := make([]string, len(items))
	copy(copied, items)
	return List{items: copied}
}

func (l List) Distinct() List {
	seen := make(map[string]struct{}, len(l.items))
	distinct := make([]string, 0, len(l.items))
	for _, item := range l.items {
		if _, duplicate := seen[item]; duplicate {
			continue
		}
		seen[item] = struct{}{}
		distinct = append(distinct, item)
	}
	return List{items: distinct}
}

func (l List) Summary(limit int, separator string) string {
	if len(l.items) <= limit {
		return strings.Join(l.items, separator)
	}
	return fmt.Sprintf("%s and %d more", strings.Join(l.items[:limit], separator), len(l.items)-limit)
}
