package gavelserver_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/usegavel/gavel/core/casefile/infrastructure/gavelserver"
	"github.com/usegavel/gavel/core/project/application/gavelspace/declare"
)

func TestTheClientDeclaresNoMoreProjectsThanTheServerAccepts(t *testing.T) {
	assert.Equal(t, declare.MaxProjects, gavelserver.ProjectsPerRequest)
}
