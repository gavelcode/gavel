package projectbaselines

import (
	"fmt"

	"github.com/usegavel/gavel/core/gavelspace/application/validateworkspace"
)

var _ validateworkspace.BaselineFolders = (*Folders)(nil)

type Listing func(workspace string) ([]string, error)

type Folders struct {
	list Listing
}

func NewFolders(list Listing) *Folders {
	if list == nil {
		panic("projectbaselines: listing must not be nil")
	}
	return &Folders{list: list}
}

func (f *Folders) Names(workspace string) ([]string, error) {
	names, err := f.list(workspace)
	if err != nil {
		return nil, fmt.Errorf("list the project baselines: %w", err)
	}
	return names, nil
}
