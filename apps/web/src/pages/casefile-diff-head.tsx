import { Link } from "react-router-dom";
import { GitBranch, GitCommit } from "lucide-react";
import type { CaseFileDetail } from "@/entities/casefile/model";
import { VerdictBadge } from "@/entities/casefile/ui/verdict-badge";
import { RunScopeText } from "@/entities/casefile/ui/run-scope";
import { INCOMPLETE_WARNING, NOT_FINISHED, incompleteReasons, isFinished, isIncomplete } from "@/entities/casefile/unseen";
import { projectPath } from "@/entities/project/path";
import { Card } from "@/shared/ui/card";

export type Side = "base" | "compare";

interface RunHeadProps {
  side: Side;
  run: CaseFileDetail;
  showScope: boolean;
}

export function RunHead({ side, run, showScope }: RunHeadProps) {
  const incomplete = isIncomplete(run);
  return (
    <Card data-testid={`compare-run-${side}`} className="flex min-w-0 flex-col gap-2 p-4">
      <div className="flex flex-wrap items-center gap-2">
        <span className="text-xs font-medium uppercase tracking-wider text-muted-foreground">
          {side === "base" ? "Base run" : "Compare run"}
        </span>
        <VerdictBadge outcome={run.verdictOutcome} judgedByGate={run.judgedByGate} incomplete={incomplete} />
      </div>
      <div className="flex min-w-0 flex-wrap items-center gap-x-4 gap-y-1 text-sm">
        {run.projectKey && (
          <Link to={projectPath(run.projectKey)} className="break-all font-medium text-primary underline-offset-4 hover:underline">
            {run.projectKey}
          </Link>
        )}
        <Link to={`/casefiles/${run.id}`} className="inline-flex items-center gap-1.5 text-primary underline-offset-4 hover:underline">
          <GitCommit className="h-4 w-4" aria-hidden="true" />
          <code className="text-xs">{run.commitSha.slice(0, 7)}</code>
        </Link>
        <span className="inline-flex min-w-0 items-center gap-1.5 text-muted-foreground">
          <GitBranch className="h-4 w-4 shrink-0" aria-hidden="true" />
          <span className="break-all">{run.branch}</span>
        </span>
      </div>
      {showScope && (
        <div className="flex min-w-0 flex-wrap items-center gap-x-2 text-xs text-muted-foreground">
          <RunScopeText scope={run.scope} />
        </div>
      )}
      {!isFinished(run) && (
        <p data-testid={`compare-run-${side}-unfinished`} className="text-xs text-warning">
          {NOT_FINISHED}
        </p>
      )}
      {incomplete && (
        <div data-testid={`compare-run-${side}-incomplete`} className="text-xs text-warning">
          <p>{INCOMPLETE_WARNING}</p>
          {incompleteReasons(run).map((reason) => (
            <p key={reason} className="break-words text-muted-foreground">{reason}</p>
          ))}
        </div>
      )}
    </Card>
  );
}
