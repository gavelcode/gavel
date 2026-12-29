package verdict

import "fmt"

func NoQualityGateNote(project string) string {
	return fmt.Sprintf("No quality gate is set for %s: nothing was demanded, so PASS says nothing of its quality.", project)
}
