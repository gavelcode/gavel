package judgeworkspace

import "github.com/usegavel/gavel/core/casefile/application/storedverdicts"

const detachedHead = "HEAD"

const notSentToTheServer = "the run was not sent to the server (a run that does not update the baseline, a quick one or one over part of the project is judged here)"

func branchToCompareWith(prepared, defaultBranch string) string {
	if prepared == "" {
		return defaultBranch
	}
	return prepared
}

func checkoutHasNoBranch(sent bool, requestedBranch, resolvedBranch string) bool {
	return sent && requestedBranch == "" && resolvedBranch == detachedHead
}

func pullRequestNotFiled(opts runOptions, connected bool, branch string) string {
	switch {
	case opts.PRNumber == 0:
		return ""
	case !connected:
		return "there is no server to file it on"
	case !opts.ServerJudges(connected):
		return notSentBecause(opts)
	case opts.PRBranch == "" && branch == detachedHead:
		return "the checkout has no branch, so the source branch of the pull request is unknown: pass --pr-branch"
	}
	return ""
}

func notSentBecause(opts runOptions) string {
	committed := opts
	committed.UncommittedChanges = nil
	if committed.ServerJudges(true) {
		return "the run was not sent to the server because the workspace has changes that are not committed (" + storedverdicts.NamedFiles(opts.UncommittedChanges) + ")"
	}
	return notSentToTheServer
}

func storesVerdict(findingsOnly, dryRun bool) bool {
	return !findingsOnly && !dryRun
}
