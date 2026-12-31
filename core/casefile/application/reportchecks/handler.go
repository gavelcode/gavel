package reportchecks

import (
	"context"
	"errors"
	"fmt"

	"github.com/usegavel/gavel/core/casefile/application/storedverdicts"
)

type Handler struct {
	verdicts  storedverdicts.Verdicts
	publisher Publisher
}

func NewHandler(verdicts storedverdicts.Verdicts, publisher Publisher) *Handler {
	if verdicts == nil {
		panic("reportchecks: verdicts must not be nil")
	}
	if publisher == nil {
		panic("reportchecks: publisher must not be nil")
	}
	return &Handler{verdicts: verdicts, publisher: publisher}
}

func (h *Handler) Execute(ctx context.Context, cmd Command, progress Progress) (Result, error) {
	unfinished, err := h.verdicts.Unfinished(ctx, cmd.Workspace())
	if err != nil {
		return Result{}, fmt.Errorf("look for runs that did not finish: %w", err)
	}
	if blocking := Blocking(unfinished, cmd.Project()); len(blocking) > 0 {
		return Result{}, UnfinishedRunError{Runs: blocking}
	}
	loaded, err := h.verdicts.Load(ctx, cmd.Workspace())
	if errors.Is(err, storedverdicts.ErrNoResults) && len(loaded.Unreadable) == 0 {
		return Result{}, ErrNothingToReport
	}
	if err != nil && !errors.Is(err, storedverdicts.ErrNoResults) {
		return Result{}, fmt.Errorf("load the stored verdicts: %w", err)
	}
	for _, skipped := range loaded.Unreadable {
		if err := progress.Skipped(skipped.Location); err != nil {
			return Result{}, fmt.Errorf("say that %s was skipped: %w", skipped.Location, err)
		}
	}

	verdicts := loaded.Verdicts
	unreadable := unreadableProjects(loaded.Unreadable)
	if cmd.Project() != "" {
		verdicts = OfTheProject(verdicts, cmd.Project())
		unreadable = unreadableOf(unreadable, cmd.Project())
		if len(verdicts) == 0 && len(unreadable) == 0 {
			return Result{}, NoVerdictForProjectError{Project: cmd.Project()}
		}
	} else {
		verdicts = OfTheNewestRun(verdicts)
	}

	if judgedWithChanges := WithUncommittedChanges(verdicts); len(judgedWithChanges) > 0 {
		return Result{}, uncommittedChangesOf(judgedWithChanges)
	}

	report := Report{
		Name:       cmd.CheckName(),
		HeadSHA:    headSHA(cmd.Commit(), verdicts),
		Conclusion: ConclusionOf(verdicts, unreadable),
		Projects:   projectsOf(verdicts),
		Violations: violationsOf(verdicts),
		Findings:   findingsOf(verdicts, cmd.NewOnly()),
		Unreadable: unreadable,
	}
	if report.HeadSHA == "" {
		return Result{}, ErrNoCommit
	}

	published, err := h.publisher.Publish(ctx, report)
	if err != nil {
		return Result{}, fmt.Errorf("publish check run: %w", err)
	}
	if cmd.PRNumber() > 0 {
		if err := h.publisher.UpsertComment(ctx, cmd.PRNumber(), report); err != nil {
			return Result{}, fmt.Errorf("update comment: %w", err)
		}
	}
	return Result{URL: published.URL, Projects: len(verdicts), Passed: report.Conclusion == ConclusionSuccess}, nil
}

func headSHA(override string, verdicts []storedverdicts.Verdict) string {
	if override != "" {
		return override
	}
	if len(verdicts) > 0 {
		return verdicts[0].CommitSHA
	}
	return ""
}

func unreadableProjects(skipped []storedverdicts.Unreadable) []string {
	names := make([]string, 0, len(skipped))
	for _, each := range skipped {
		names = append(names, each.Project)
	}
	return names
}

func unreadableOf(names []string, project string) []string {
	kept := make([]string, 0, len(names))
	for _, name := range names {
		if name == project {
			kept = append(kept, name)
		}
	}
	return kept
}
