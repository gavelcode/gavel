package judgeworkspace

const detachedHead = "HEAD"

func branchToCompareWith(prepared, defaultBranch string) string {
	if prepared == "" {
		return defaultBranch
	}
	return prepared
}

func pullRequestHasNoBranch(sent bool, requestedBranch, resolvedBranch string) bool {
	return sent && requestedBranch == "" && resolvedBranch == detachedHead
}

func storesVerdict(findingsOnly, dryRun bool) bool {
	return !findingsOnly && !dryRun
}
