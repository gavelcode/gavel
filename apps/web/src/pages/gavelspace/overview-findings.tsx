import type { UseQueryResult } from "@tanstack/react-query";
import type { FindingsDay, GavelspaceDetail } from "@/entities/gavelspace/model";
import { FINDINGS_NOT_MEASURED } from "@/entities/casefile/unseen";
import { findingsCountText, findingsFigureOf, unseenNotesOf } from "@/entities/project/findings-text";
import { useProjectFigures } from "@/entities/project/use-project-figures";
import { LoadErrorInline } from "@/shared/ui/load-error";
import { Spinner } from "@/shared/ui/spinner";
import { Sparkline } from "./sparkline";

function HistoryChart({ history }: { history: UseQueryResult<FindingsDay[]> }) {
  if (history.isLoading) return null;
  if (history.isError || !history.data) {
    return <LoadErrorInline what="findings history" onRetry={() => void history.refetch()} />;
  }
  const days = history.data;
  const former = [...new Set(days.flatMap((day) => day.formerBranches))].sort();
  const stillFormer = (days.at(-1)?.formerBranches.length ?? 0) > 0;
  return (
    <>
      <Sparkline series={days} />
      {former.length > 0 && (
        <span data-testid="history-former-branches" className="text-2xs text-muted-foreground">
          {stillFormer
            ? `from ${former.join(", ")}: the followed branch has no run yet`
            : `the first days are from ${former.join(", ")}, the branch followed before`}
        </span>
      )}
    </>
  );
}

function Figures({ gavelspace }: { gavelspace: GavelspaceDetail }) {
  const figures = useProjectFigures(gavelspace);
  if (gavelspace.projects.length === 0) return null;
  if (figures.isLoading) return <Spinner />;
  if (figures.isError) {
    return <LoadErrorInline what="findings of the projects" error={figures.error} onRetry={figures.refetch} />;
  }
  const figure = findingsFigureOf(figures.projects);
  const notes = unseenNotesOf(figure);
  return (
    <div className="flex min-w-0 flex-col gap-0.5">
      <span data-testid="overview-findings-total" className="text-sm font-medium">
        {figure.total === null ? FINDINGS_NOT_MEASURED : findingsCountText(figure.total)}
      </span>
      {(notes.notMeasured || notes.notAnalysed) && (
        <span data-testid="overview-findings-unseen" className="flex min-w-0 flex-col text-xs text-muted-foreground">
          {notes.notMeasured && <span className="break-words">{notes.notMeasured}</span>}
          {notes.notAnalysed && <span className="break-words">{notes.notAnalysed}</span>}
        </span>
      )}
    </div>
  );
}

interface OverviewFindingsProps {
  gavelspace: GavelspaceDetail;
  history: UseQueryResult<FindingsDay[]>;
}

export function OverviewFindings({ gavelspace, history }: OverviewFindingsProps) {
  return (
    <div data-testid="overview-findings" className="flex flex-wrap items-center gap-x-4 gap-y-2">
      <Figures gavelspace={gavelspace} />
      <HistoryChart history={history} />
    </div>
  );
}
