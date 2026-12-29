package projectbaselines

import (
	"fmt"

	"github.com/usegavel/gavel/core/gavelspace/application/validateworkspace"
)

var _ validateworkspace.BaselineFolders = (*Folders)(nil)

type Listing func(workspace string, declared []string) ([]string, error)

type Folders struct {
	list Listing
}

func NewFolders(list Listing) *Folders {
	if list == nil {
		panic("projectbaselines: listing must not be nil")
	}
	return &Folders{list: list}
}

func (f *Folders) OfNobody(workspace string, declared []string) ([]string, error) {
	names, err := f.list(workspace, declared)
	if err != nil {
		return nil, fmt.Errorf("list the project baselines: %w", err)
	}
	return names, nil
}
