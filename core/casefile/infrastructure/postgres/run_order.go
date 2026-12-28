package postgres

func newestRunFirst(alias string) string {
	return alias + ".started_at DESC, " + alias + ".created_at DESC, " + alias + ".id DESC"
}

func newestSeenCommitFirst(alias string) string {
	return alias + ".commit_seen_at DESC, " + newestRunFirst(alias)
}
