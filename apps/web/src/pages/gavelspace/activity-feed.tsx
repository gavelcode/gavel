import { projectPath } from "@/entities/project/path";
import { Link, useLocation } from "react-router-dom";
import type { CaseFile } from "@/entities/casefile/model";
import { AbsoluteBadge } from "@/entities/casefile/ui/absolute-badge";
import { VerdictBadge } from "@/entities/casefile/ui/verdict-badge";
import { timeAgo } from "@/shared/lib/format";

interface ActivityFeedProps {
  casefiles: CaseFile[];
}

export function ActivityFeed({ casefiles }: ActivityFeedProps) {
  const location = useLocation();
  if (casefiles.length === 0) {
    return (
      <p className="text-sm text-muted-foreground">No case files yet.</p>
    );
  }
  return (
    <ul className="divide-y divide-border">
      {casefiles.map((cf) => (
        <li key={cf.id} className="flex items-center justify-between gap-3 text-sm transition-colors duration-fast hover:bg-muted/40">
          <Link
            to={`/casefiles/${cf.id}`}
            state={{ from: location.pathname }}
            data-testid="activity-feed-row"
            className="flex min-w-0 flex-1 items-center gap-3 py-3"
          >
            <VerdictBadge outcome={cf.verdictOutcome} judgedByGate={cf.judgedByGate} incomplete={cf.incomplete} />
            <AbsoluteBadge absolute={cf.absolute} />
            <code className="text-xs text-muted-foreground">
              {cf.commitSha ? cf.commitSha.slice(0, 7) : "—"}
            </code>
            <span className="truncate text-muted-foreground">{cf.branch}</span>
          </Link>
          <Link to={projectPath(cf.projectKey)} className="shrink-0 text-xs text-primary underline-offset-4 hover:underline">
            {cf.projectKey}
          </Link>
          <span className="shrink-0 text-xs text-muted-foreground" title={cf.createdAt}>
            {timeAgo(cf.createdAt)}
          </span>
        </li>
      ))}
    </ul>
  );
}
