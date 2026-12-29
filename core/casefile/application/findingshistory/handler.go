package findingshistory

import (
	"context"
	"fmt"
	"time"

	"github.com/usegavel/gavel/core/casefile/application/listfindings"
)

type Handler struct {
	finder      Finder
	gavelspaces listfindings.GavelspaceProjects
	followed    listfindings.FollowedBranches
	now         func() time.Time
}

func NewHandler(finder Finder, gavelspaces listfindings.GavelspaceProjects, followed listfindings.FollowedBranches, now func() time.Time) *Handler {
	if finder == nil {
		panic("findingshistory: finder must not be nil")
	}
	if gavelspaces == nil {
		panic("findingshistory: gavelspaces must not be nil")
	}
	if followed == nil {
		panic("findingshistory: followed must not be nil")
	}
	if now == nil {
		panic("findingshistory: clock must not be nil")
	}
	return &Handler{finder: finder, gavelspaces: gavelspaces, followed: followed, now: now}
}

func (h *Handler) Execute(ctx context.Context, query Query) (Result, error) {
	days := windowEndingToday(h.now(), query.Days())
	tenantID := query.TenantID()

	projectIDs, err := h.gavelspaces.ProjectIDsOf(ctx, tenantID, query.Gavelspace())
	if err != nil {
		return Result{}, fmt.Errorf("projects of gavelspace %s: %w", query.Gavelspace(), err)
	}
	if len(projectIDs) == 0 {
		return emptyWindow(days), nil
	}
	followed, err := h.followed.FollowedBranchesOf(ctx, tenantID, projectIDs)
	if err != nil {
		return Result{}, fmt.Errorf("branches followed by the projects of gavelspace %s: %w", query.Gavelspace(), err)
	}
	if len(followed) == 0 {
		return unknownWindow(days), nil
	}
	items, err := h.finder.TotalsByDay(ctx, tenantID, followed, days)
	if err != nil {
		return Result{}, fmt.Errorf("findings history of gavelspace %s over %d days: %w", query.Gavelspace(), query.Days(), err)
	}
	return Result{Items: items}, nil
}

func windowEndingToday(now time.Time, count int) []time.Time {
	utc := now.UTC()
	today := time.Date(utc.Year(), utc.Month(), utc.Day(), 0, 0, 0, 0, time.UTC)
	days := make([]time.Time, 0, count)
	for back := count - 1; back >= 0; back-- {
		days = append(days, today.AddDate(0, 0, -back))
	}
	return days
}

func emptyWindow(days []time.Time) Result {
	items := make([]Day, 0, len(days))
	for _, day := range days {
		none := 0
		items = append(items, Day{Date: day, TotalFindings: &none})
	}
	return Result{Items: items}
}

func unknownWindow(days []time.Time) Result {
	items := make([]Day, 0, len(days))
	for _, day := range days {
		items = append(items, Day{Date: day})
	}
	return Result{Items: items}
}
