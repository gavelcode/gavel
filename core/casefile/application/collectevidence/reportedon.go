package collectevidence

import "slices"

type reportedOn map[string]map[string]struct{}

func (held reportedOn) add(source string, values ...string) reportedOn {
	for _, value := range values {
		if held == nil {
			held = make(reportedOn)
		}
		if held[source] == nil {
			held[source] = make(map[string]struct{})
		}
		held[source][value] = struct{}{}
	}
	return held
}

func (held reportedOn) addAll(other map[string][]string) reportedOn {
	for source, values := range other {
		held = held.add(source, values...)
	}
	return held
}

func (held reportedOn) lists() map[string][]string {
	if len(held) == 0 {
		return nil
	}
	listed := make(map[string][]string, len(held))
	for source, values := range held {
		for value := range values {
			listed[source] = append(listed[source], value)
		}
		slices.Sort(listed[source])
	}
	return listed
}
