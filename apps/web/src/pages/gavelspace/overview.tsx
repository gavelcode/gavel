import { useMemo } from "react";
import { useOutletContext } from "react-router-dom";
import { useQuery } from "@tanstack/react-query";
import type { GavelspaceDetail } from "@/entities/gavelspace/model";
import type { CaseFile } from "@/entities/casefile/model";
import * as casefileApi from "@/entities/casefile/api";
import { failingProjects as selectFailing, gavelspaceVerdict } from "@/entities/gavelspace/verdict";
import { listAll, MAX_PAGE_SIZE } from "@/shared/api/pagination";
import { VerdictBadge } from "@/entities/casefile/ui/verdict-badge";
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

function bucketByDay(casefiles: CaseFile[], days: number) {
  const today = new Date();
  today.setUTCHours(0, 0, 0, 0);
  const buckets = new Map<string, number>();
  for (let i = days - 1; i >= 0; i--) {
    const d = new Date(today);
    d.setUTCDate(d.getUTCDate() - i);
    buckets.set(d.toISOString().slice(0, 10), 0);
  }
  for (const cf of casefiles) {
    const dayKey = cf.createdAt.slice(0, 10);
    if (buckets.has(dayKey)) {
      buckets.set(dayKey, (buckets.get(dayKey) ?? 0) + cf.totalFindings);
    }
  }
  return Array.from(buckets, ([day, count]) => ({ day, count }));
}

function seriesStart(days: number): Date {
  const start = new Date();
  start.setUTCHours(0, 0, 0, 0);
  start.setUTCDate(start.getUTCDate() - (days - 1));
  return start;
}

function FailingProjectCard({ projectId, projectName, branch }: { projectId: string; projectName: string; branch: string }) {
  const { data, isLoading, isError, refetch } = useQuery({
    queryKey: ["project-last-runs", projectId, branch],
    queryFn: () => casefileApi.listCaseFiles({ projectId, branch, limit: 2 }),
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
    />
  );
}

export function OverviewTab() {
  const { gavelspace } = useOutletContext<{ gavelspace: GavelspaceDetail }>();

  const { data, isLoading, isError, refetch } = useQuery({
    queryKey: ["gavelspace-overview-casefiles", gavelspace.name],
    queryFn: () => {
      const start = seriesStart(HISTORY_DAYS);
      return listAll(
        (cursor) =>
          casefileApi.listCaseFiles({
            gavelspace: gavelspace.name,
            limit: MAX_PAGE_SIZE,
            cursor,
          }),
        { until: (cf) => new Date(cf.startedAt) < start },
      );
    },
  });

  const casefiles = useMemo(() => data ?? [], [data]);

  const verdict = gavelspaceVerdict(gavelspace.projects);
  const series = useMemo(() => bucketByDay(casefiles, HISTORY_DAYS), [casefiles]);
  const recent = casefiles.slice(0, ACTIVITY_LIMIT);
  const lastActivityAt = casefiles[0]?.createdAt;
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

  if (casefiles.length === 0) {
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
        <div data-testid="overview-verdict-pill">
          <VerdictBadge outcome={verdict} />
        </div>
        <div className="flex items-center gap-3">
          <Sparkline series={series} />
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
