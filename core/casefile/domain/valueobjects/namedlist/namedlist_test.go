package namedlist_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/namedlist"
)

func TestSummaryNamesEveryItemWithinTheLimit(t *testing.T) {
	assert.Equal(t, "a, b, c", namedlist.New([]string{"a", "b", "c"}).Summary(3, ", "))
}

func TestSummaryCountsTheItemsBeyondTheLimit(t *testing.T) {
	assert.Equal(t, "a; b; c and 2 more", namedlist.New([]string{"a", "b", "c", "d", "e"}).Summary(3, "; "))
}

func TestSummaryOfNothingIsEmpty(t *testing.T) {
	assert.Empty(t, namedlist.New(nil).Summary(3, ", "))
}

func TestDistinctKeepsTheFirstOfEqualItemsInOrder(t *testing.T) {
	assert.Equal(t, "b, a, c", namedlist.New([]string{"b", "a", "b", "c", "a"}).Distinct().Summary(5, ", "))
}

func TestListDoesNotChangeWithItsSource(t *testing.T) {
	source := []string{"a", "b"}
	list := namedlist.New(source)
	source[0] = "x"
	assert.Equal(t, "a, b", list.Summary(2, ", "))
}
