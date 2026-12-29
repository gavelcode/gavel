import { useMemo } from "react";
import { useOutletContext } from "react-router-dom";
import { useQuery } from "@tanstack/react-query";
import type { FindingsDay, GavelspaceDetail } from "@/entities/gavelspace/model";
import * as casefileApi from "@/entities/casefile/api";
import { failingProjects as selectFailing, gavelspaceVerdict, passingWithoutGate, pendingNote } from "@/entities/gavelspace/verdict";
import { getFindingsHistory } from "@/entities/gavelspace/api";
import { VerdictBadge } from "@/entities/casefile/ui/verdict-badge";
import { Button } from "@/shared/ui/button";
import { Card } from "@/shared/ui/card";
import { Spinner } from "@/shared/ui/spinner";
import { LoadError } from "@/shared/ui/load-error";
import { timeAgo } from "@/shared/lib/format";
import { ProjectStrip } from "./project-strip";
import { Sparkline } from "./sparkline";
import { ActivityFeed } from "./activity-feed";
import { RedBanner } from "./red-banner";
import { ExpandedProjectCard } from "./expanded-project-card";

const ACTIVITY_LIMIT = 5;
const HISTORY_DAYS = 7;

function FailingProjectCard({ projectId, projectName, branch }: { projectId: string; projectName: string; branch: string }) {
  const { data, isLoading, isError, refetch } = useQuery({
    queryKey: ["project-last-runs", projectId, branch],
    queryFn: () => casefileApi.listCaseFiles({ projectId, branch, limit: 2, onlyState: true }),
  });

  const latestId = data?.items[0]?.id;
  const why = useQuery({
    queryKey: ["casefile", latestId],
    queryFn: () => casefileApi.getCaseFile(latestId!),
    enabled: !!latestId,
  });

  if (isLoading) return <Spinner />;
  if (isError) {
    return <LoadError what={`case files of ${projectName}`} onRetry={() => void refetch()} />;
  }
  const latest = data?.items[0];
  if (!latest) return null;
  return (
    <ExpandedProjectCard
      projectName={projectName}
      latest={latest}
      previous={data?.items[1] ?? null}
      failedRulings={why.data?.rulings.filter((ruling) => ruling.state === "failed") ?? []}
    />
  );
}

interface HistoryChartProps {
  days: FindingsDay[] | undefined;
  isLoading: boolean;
  isError: boolean;
  onRetry: () => void;
}

function HistoryChart({ days, isLoading, isError, onRetry }: HistoryChartProps) {
  if (isLoading) return null;
  if (isError || !days) {
    return (
      <span role="alert" className="flex items-center gap-2 text-xs text-danger">
        Could not load the findings history.
        <Button variant="outline" size="sm" onClick={onRetry}>
          Try again
        </Button>
      </span>
    );
  }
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

export function OverviewTab() {
  const { gavelspace } = useOutletContext<{ gavelspace: GavelspaceDetail }>();

  const { data, isLoading, isError, refetch } = useQuery({
    queryKey: ["gavelspace-overview-recent", gavelspace.name],
    queryFn: () => casefileApi.listCaseFiles({ gavelspace: gavelspace.name, limit: ACTIVITY_LIMIT }),
  });
  const history = useQuery({
    queryKey: ["gavelspace-overview-history", gavelspace.name, HISTORY_DAYS],
    queryFn: () => getFindingsHistory(gavelspace.name, HISTORY_DAYS),
  });

  const recent = useMemo(() => (data?.items ?? []).slice(0, ACTIVITY_LIMIT), [data]);

  const verdict = gavelspaceVerdict(gavelspace.projects);
  const note = pendingNote(gavelspace.projects);
  const withoutGate = passingWithoutGate(gavelspace.projects);
  const lastActivityAt = recent[0]?.createdAt;
  const failingProjects = useMemo(
    () => selectFailing(gavelspace.projects),
    [gavelspace.projects],
  );

  if (isLoading) {
    return <Spinner />;
  }

  if (isError) {
    return (
      <div data-testid="gs-tab-overview" className="space-y-6">
        <LoadError what="case files" onRetry={() => void refetch()} />
        <ProjectStrip projects={gavelspace.projects} />
      </div>
    );
  }

  if (recent.length === 0) {
    return (
      <div data-testid="gs-tab-overview" className="space-y-6">
        <Card className="p-6 text-center">
          <h3 className="mb-1 text-base font-semibold">No case files yet</h3>
          <p className="text-sm text-muted-foreground">
            Run <code className="rounded bg-muted px-1.5 py-0.5 font-mono">gavel judge --server</code> to record your first analysis.
          </p>
        </Card>
        <ProjectStrip projects={gavelspace.projects} />
      </div>
    );
  }

  return (
    <div data-testid="gs-tab-overview" className="space-y-6">
      {failingProjects.length > 0 && (
        <RedBanner names={failingProjects.map((p) => p.name)} />
      )}

      <div className="flex items-center justify-between gap-3">
        <div className="flex items-center gap-3">
          <div data-testid="overview-verdict-pill">
            <VerdictBadge outcome={verdict} judgedByGate={withoutGate < gavelspace.projects.length} withoutGate={withoutGate} />
          </div>
          {note && (
            <span data-testid="overview-pending-note" className="text-xs text-muted-foreground">
              {note}
            </span>
          )}
        </div>
        <div className="flex items-center gap-3">
          <HistoryChart
            days={history.data}
            isLoading={history.isLoading}
            isError={history.isError}
            onRetry={() => void history.refetch()}
          />
          {lastActivityAt && (
            <span data-testid="overview-last-activity" className="text-xs text-muted-foreground" title={lastActivityAt}>
              Last activity {timeAgo(lastActivityAt)}
            </span>
          )}
        </div>
      </div>

      {failingProjects.length > 0 && (
        <div className="space-y-3">
          {failingProjects.map((p) => (
            <FailingProjectCard key={p.id} projectId={p.id} projectName={p.name} branch={p.defaultBranch} />
          ))}
        </div>
      )}

      <ProjectStrip projects={gavelspace.projects} />

      <div>
        <h3 className="mb-2 text-xs font-medium uppercase tracking-wider text-muted-foreground">
          Recent activity
        </h3>
        <ActivityFeed casefiles={recent} />
      </div>
    </div>
  );
}
