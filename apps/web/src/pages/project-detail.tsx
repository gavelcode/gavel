import { useParams, Link } from "react-router-dom";
import { useQuery } from "@tanstack/react-query";
import * as projectApi from "@/entities/project/api";
import * as casefileApi from "@/entities/casefile/api";
import { findingsTextOf } from "@/entities/project/findings-text";
import { branchNoteOf } from "@/entities/project/branch-note";
import { NOBODY_LOOKED } from "@/entities/finding/not-looked";
import { placeOf } from "@/entities/finding/place";
import * as findingApi from "@/entities/finding/api";
import { findingStatusText } from "@/entities/finding/status-text";
import { RunScopeText } from "@/entities/casefile/ui/run-scope";
import { AbsoluteBadge } from "@/entities/casefile/ui/absolute-badge";
import { VerdictBadge } from "@/entities/casefile/ui/verdict-badge";
import { Severity } from "@/shared/ui/severity";
import { TopBar } from "@/shared/ui/top-bar";
import { Badge } from "@/shared/ui/badge";
import { Card } from "@/shared/ui/card";
import { Skeleton, SkeletonText } from "@/shared/ui/skeleton";
import { timeAgo } from "@/shared/lib/format";
import { GitBranch } from "lucide-react";
import { LoadMore } from "@/shared/ui/load-more";
import { LoadError } from "@/shared/ui/load-error";
import { LoadGate } from "@/shared/ui/load-gate";
import { usePagedList } from "@/shared/lib/use-paged-list";
import { describeRule } from "@/entities/project/gate-rule-words";
import { floorToTenth, percentText } from "@/shared/lib/percent";
import {
  BarChart,
  Bar,
  AreaChart,
  Area,
  XAxis,
  YAxis,
  CartesianGrid,
  Tooltip,
  ResponsiveContainer,
} from "recharts";

function findingTone(status: string): "danger" | "success" | "neutral" | "warning" {
  switch (status) {
    case "new":
      return "danger";
    case "resolved":
      return "success";
    case "not_compared":
      return "neutral";
    default:
      return "warning";
  }
}

function ProjectSkeleton() {
  return (
    <>
      <div className="border-b border-border px-6 py-3">
        <Skeleton className="h-5 w-48" />
      </div>
      <div className="flex-1 overflow-auto p-6">
        <div className="mb-6">
          <Skeleton className="mb-2 h-8 w-64" />
          <Skeleton className="h-4 w-40" />
        </div>
        <div className="mb-4 grid grid-cols-1 gap-4 lg:grid-cols-2">
          <div className="rounded-xl border border-border p-4">
            <Skeleton className="mb-4 h-5 w-32" />
            <Skeleton className="h-[180px] w-full" />
          </div>
          <div className="rounded-xl border border-border p-4">
            <Skeleton className="mb-4 h-5 w-24" />
            <SkeletonText lines={4} />
          </div>
        </div>
      </div>
    </>
  );
}

export function ProjectDetailPage() {
  const { key } = useParams();

  const { data: project, isLoading, error: projectError, refetch: refetchProject } = useQuery({
    queryKey: ["project", key],
    queryFn: () => projectApi.getProject(key!),
    enabled: !!key,
  });

  const { data: casefilesData, isLoading: casefilesLoading, error: casefilesError, refetch: refetchCasefiles } = useQuery({
    queryKey: ["casefiles", { projectId: key }],
    queryFn: () => casefileApi.listCaseFiles({ limit: 5, projectId: project!.id }),
    enabled: !!project,
  });

  const { data: trendData, error: trendError, refetch: refetchTrend } = useQuery({
    queryKey: ["casefiles-trend", { projectId: key, branch: project?.defaultBranch }],
    queryFn: () => casefileApi.listCaseFiles({ limit: 20, projectId: project!.id, branch: project!.defaultBranch, onlyState: true }),
    enabled: !!project,
  });

  const {
    items: findings,
    failed: findingsFailed,
    error: findingsError,
    isLoading: findingsLoading,
    stale: findingsStale,
    reload: reloadFindings,
    hasMore,
    loadMore,
    isLoadingMore,
    loadMoreFailed,
  } = usePagedList({
    queryKey: ["findings", { projectId: key }],
    fetchPage: (cursor) => findingApi.listGlobalFindings({ projectId: project!.id }, { cursor }),
    enabled: !!project,
  });

  if (!project) {
    return (
      <div className="flex flex-col">
        <LoadGate
          what="project"
          loading={isLoading}
          error={projectError ?? undefined}
          onRetry={() => void refetchProject()}
          loadingView={<ProjectSkeleton />}
          notFound={
            <div className="flex flex-col gap-3 p-6">
              <p className="text-sm text-muted-foreground">Project not found.</p>
              <Link to="/gavelspaces" className="text-sm underline">Back to gavelspaces</Link>
            </div>
          }
        >
          {null}
        </LoadGate>
      </div>
    );
  }

  const casefiles = casefilesData?.items ?? [];
  const trendCasefiles = trendData?.items ?? [];
  const lastRun = trendCasefiles[0] ?? null;
  const analysed = trendCasefiles.find((cf) => cf.scope !== null)?.scope ?? null;
  const analysedPattern = analysed?.pattern ?? project.targetPattern;

  const coverageTrend = [...trendCasefiles]
    .filter((cf) => cf.coveragePercent !== null)
    .reverse()
    .map((cf) => ({
      commit: cf.commitSha.slice(0, 7),
      coverage: floorToTenth(cf.coveragePercent as number),
    }));

  const never = project.latestVerdict === "";
  const severityCounts = project.severityCounts ?? {};
  const chartData = [
    { name: "Error", value: severityCounts.error ?? 0, fill: "hsl(var(--danger))" },
    { name: "Warning", value: severityCounts.warning ?? 0, fill: "hsl(var(--warning))" },
    { name: "Note", value: severityCounts.note ?? 0, fill: "hsl(var(--muted-foreground))" },
  ];

  return (
    <div className="flex flex-col">
      <TopBar
        crumbs={[project.key, project.name]}
        action={
          <span className="flex items-center gap-1.5 font-mono text-xs text-muted-foreground" title="Default branch">
            <GitBranch className="h-3 w-3" aria-hidden="true" />
            {project.defaultBranch}
          </span>
        }
      />
      <div className="flex-1 overflow-auto p-6">
        <div className="mb-6">
          <div className="mb-1.5 flex items-center gap-2.5">
            <h1 className="font-mono text-2xl font-semibold tracking-tight">
              {project.name}
            </h1>
            <VerdictBadge outcome={project.latestVerdict} judgedByGate={project.judgedByGate} incomplete={trendCasefiles[0]?.incomplete ?? false} />
          </div>
          <p className="max-w-xl text-label text-muted-foreground">
            {project.key} &middot; Created {timeAgo(project.createdAt)}
          </p>
          <p className="mt-1 max-w-xl text-label text-muted-foreground">
            {findingsTextOf(project)}
          </p>
          {project.analysedBranch !== null && (
            <p data-testid="project-branch-note" className="mt-1 max-w-xl text-label text-muted-foreground">
              {branchNoteOf(project.defaultBranch, project.analysedBranch)}
            </p>
          )}
        </div>

        <div className="mb-4 grid grid-cols-1 gap-4 lg:grid-cols-2">
          <Card className="p-4">
            <div className="mb-3.5 text-label font-medium">
              Findings by severity
            </div>
            <ResponsiveContainer width="100%" height={180}>
              <BarChart data={chartData}>
                <CartesianGrid strokeDasharray="3 3" className="stroke-border" />
                <XAxis dataKey="name" tick={{ fontSize: 10 }} className="fill-muted-foreground" />
                <YAxis tick={{ fontSize: 10 }} className="fill-muted-foreground" />
                <Tooltip
                  contentStyle={{
                    background: "hsl(var(--card))",
                    border: "1px solid hsl(var(--border))",
                    borderRadius: 8,
                    fontSize: 12,
                    color: "hsl(var(--foreground))",
                  }}
                />
                <Bar dataKey="value" radius={[4, 4, 0, 0]} />
              </BarChart>
            </ResponsiveContainer>
            <div className="mt-3.5 flex justify-between border-t border-border pt-3.5 text-xs text-muted-foreground">
              <span>{never ? "—" : findingsTextOf(project)}</span>
            </div>
          </Card>

          <Card className="p-4">
            <div className="mb-3.5 text-label font-medium">Project info</div>
            <dl className="space-y-2 text-xs">
              {analysedPattern && (
                <>
                  <dt className="text-muted-foreground">Target pattern</dt>
                  <dd className="font-mono">{analysedPattern}</dd>
                </>
              )}
              {analysed && analysed.excludes.length > 0 && (
                <>
                  <dt className="text-muted-foreground">Excludes</dt>
                  <dd className="font-mono">{analysed.excludes.join(", ")}</dd>
                </>
              )}
              {lastRun && lastRun.scope === null && (
                <>
                  <dt className="text-muted-foreground">Last run looked at</dt>
                  <dd data-testid="project-scope">
                    <RunScopeText scope={null} />
                  </dd>
                </>
              )}
              {project.languages.length > 0 && (
                <>
                  <dt className="text-muted-foreground">Languages</dt>
                  <dd className="flex flex-wrap gap-1.5">
                    {project.languages.map((lang) => (
                      <Badge key={lang} tone="neutral">{lang}</Badge>
                    ))}
                  </dd>
                </>
              )}
            </dl>

            {project.qualityGateRules.length > 0 && (
              <div className="mt-4">
                <div className="mb-2 text-label font-medium">Quality gate rules</div>
                <div className="space-y-1.5">
                  {project.qualityGateRules.map((rule) => (
                    <div key={rule.subtype} className="flex flex-wrap items-baseline gap-x-2 text-xs">
                      <span>{rule.subtype}: </span>
                      <span className="text-muted-foreground">{describeRule(rule)}</span>
                    </div>
                  ))}
                </div>
              </div>
            )}
          </Card>
        </div>

        {trendError && (
          <Card className="mb-4 p-4">
            <LoadError what="coverage trend" error={trendError} onRetry={() => void refetchTrend()} />
          </Card>
        )}

        {coverageTrend.length > 0 && (
          <Card className="mb-4 p-4">
            <div className="mb-3.5 text-label font-medium">
              Coverage trend
            </div>
            <ResponsiveContainer width="100%" height={180}>
              <AreaChart data={coverageTrend}>
                <CartesianGrid strokeDasharray="3 3" className="stroke-border" />
                <XAxis dataKey="commit" tick={{ fontSize: 10 }} className="fill-muted-foreground" />
                <YAxis domain={[0, 100]} tick={{ fontSize: 10 }} className="fill-muted-foreground" unit="%" />
                <Tooltip
                  contentStyle={{
                    background: "hsl(var(--card))",
                    border: "1px solid hsl(var(--border))",
                    borderRadius: 8,
                    fontSize: 12,
                    color: "hsl(var(--foreground))",
                  }}
                  formatter={(value) => [`${percentText(value as number)}%`, "Coverage"]}
                />
                <Area
                  type="monotone"
                  dataKey="coverage"
                  stroke="hsl(var(--success))"
                  fill="hsl(var(--success))"
                  fillOpacity={0.15}
                  strokeWidth={2}
                />
              </AreaChart>
            </ResponsiveContainer>
          </Card>
        )}

        <Card className="mb-4 p-4">
          <div className="mb-3.5 text-label font-medium">Recent Case Files</div>
          <LoadGate
            what="recent case files"
            loading={casefilesLoading}
            error={casefilesError ?? undefined}
            onRetry={() => void refetchCasefiles()}
            isEmpty={casefiles.length === 0}
            empty={<p className="text-xs text-muted-foreground">No case files yet</p>}
          >
            <div className="divide-y divide-border">
              {casefiles.map((cf) => (
                <Link
                  key={cf.id}
                  to={`/casefiles/${cf.id}`}
                  className="flex items-center justify-between py-2.5 hover:bg-muted/30 -mx-2 px-2 rounded transition-colors duration-fast"
                >
                  <div className="min-w-0">
                    <span className="font-mono text-xs">{cf.commitSha.slice(0, 7)}</span>
                    <span className="ml-2 text-xs text-muted-foreground">{cf.branch}</span>
                    <span className="ml-2 text-xs text-muted-foreground">{timeAgo(cf.createdAt)}</span>
                    <div data-testid="recent-run-scope" className="mt-0.5 flex flex-wrap items-center gap-x-2 text-2xs text-muted-foreground">
                      <RunScopeText scope={cf.scope} />
                    </div>
                  </div>
                  <div className="flex items-center gap-3">
                    <span className="text-xs text-muted-foreground">
                      {cf.totalFindings === null ? NOBODY_LOOKED : `${cf.totalFindings} findings`}
                    </span>
                    <VerdictBadge outcome={cf.verdictOutcome} judgedByGate={cf.judgedByGate} incomplete={cf.incomplete} />
                    <AbsoluteBadge absolute={cf.absolute} />
                  </div>
                </Link>
              ))}
            </div>
          </LoadGate>
        </Card>

        <Card className="p-4">
          <div className="mb-3.5 text-label font-medium">
            Findings ({never ? "—" : (project.totalFindings ?? "—")})
          </div>
          <LoadGate
            what="findings"
            loading={findingsLoading}
            error={findingsFailed ? findingsError : undefined}
            stale={findingsStale}
            onRetry={reloadFindings}
            isEmpty={findings.length === 0}
            empty={<p className="text-xs text-muted-foreground">{never ? "Not analysed yet" : project.totalFindings === null ? NOBODY_LOOKED : "No findings"}</p>}
          >
            <div className="divide-y divide-border">
              {findings.map((f) => (
                <div key={f.fingerprint} className="flex items-start justify-between py-2.5">
                  <div className="min-w-0 flex-1">
                    <div className="flex items-center gap-2">
                      <Severity level={f.severity} />
                      <span className="text-xs font-medium">{f.ruleId}</span>
                      <span className="text-xs text-muted-foreground">{f.tool}</span>
                    </div>
                    <p className="mt-0.5 text-xs text-muted-foreground truncate">
                      {f.message}
                    </p>
                    <p className="mt-0.5 font-mono text-xs text-muted-foreground">
                      {placeOf(f.filePath, f.line)}
                    </p>
                  </div>
                  <Badge tone={findingTone(f.status)}>
                    {findingStatusText(f.status)}
                  </Badge>
                </div>
              ))}
            </div>
          </LoadGate>
          <LoadMore
            shown={findings.length}
            hasMore={hasMore}
            onLoadMore={loadMore}
            isLoading={isLoadingMore}
            failed={loadMoreFailed}
          />
        </Card>
      </div>
    </div>
  );
}
