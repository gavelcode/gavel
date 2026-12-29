package listserverruns_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/usegavel/gavel/core/casefile/application/listserverruns"
)

func TestARunIsApprovedWhenItsVerdictApproves(t *testing.T) {
	assert.True(t, listserverruns.RunView{VerdictOutcome: "pass"}.Approved())
	assert.False(t, listserverruns.RunView{VerdictOutcome: "fail"}.Approved())
	assert.False(t, listserverruns.RunView{VerdictOutcome: "not_evaluated"}.Approved())
	assert.False(t, listserverruns.RunView{VerdictOutcome: "something else"}.Approved())
	assert.False(t, listserverruns.RunView{}.Approved())
}
