package judgeworkspace

const detachedHead = "HEAD"

func BranchToCompareWith(prepared, defaultBranch string) string {
	if prepared == "" {
		return defaultBranch
	}
	return prepared
}

func PullRequestHasNoBranch(sent bool, requestedBranch, resolvedBranch string) bool {
	return sent && requestedBranch == "" && resolvedBranch == detachedHead
}

func StoresVerdict(findingsOnly bool) bool {
	return !findingsOnly
}
