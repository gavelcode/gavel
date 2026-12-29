import { projectPath } from "@/entities/project/path";
import { Link, useParams } from "react-router-dom";
import { useQuery } from "@tanstack/react-query";
import * as pleadingApi from "@/entities/pleading/api";
import * as projectApi from "@/entities/project/api";
import { TopBar } from "@/shared/ui/top-bar";
import { QualityGateBanner } from "@/shared/ui/quality-gate-banner";
import { Avatar } from "@/shared/ui/avatar";
import { Card } from "@/shared/ui/card";
import { CheckRow } from "@/shared/ui/check-row";
import { Skeleton, SkeletonText } from "@/shared/ui/skeleton";
import { LoadError } from "@/shared/ui/load-error";
import { ApiErrorResponse } from "@/shared/api/client";
import { conditionValue, timeAgo } from "@/shared/lib/format";
import { rulingStateView } from "@/shared/lib/ruling-state";
import type { GateCondition } from "@/entities/pleading/model";

function conditionsSummary(conditions: GateCondition[]): string {
  const met = conditions.filter((c) => c.state === "passed").length;
  const incomplete = conditions.filter((c) => c.state === "incomplete").length;
  const notEvaluated = conditions.filter((c) => c.state === "not_evaluated").length;
  let text = `${met} of ${conditions.length} conditions met`;
  if (incomplete > 0) text += `, ${incomplete} incomplete`;
  if (notEvaluated > 0) text += `, ${notEvaluated} not evaluated`;
  return `${text}.`;
}

export function PRCheckDetailPage() {
  const { id } = useParams<{ id: string }>();
  const { data: pr, isLoading, isError, error, refetch } = useQuery({
    queryKey: ["pull-request", id],
    queryFn: () => pleadingApi.getPleading(id!),
    enabled: !!id,
  });

  const project = useQuery({
    queryKey: ["project", pr?.projectKey],
    queryFn: () => projectApi.getProject(pr!.projectKey),
    enabled: !!pr?.gateResult,
  });

  if (isError) {
    const missing = error instanceof ApiErrorResponse && error.status === 404;
    return (
      <div className="flex flex-col">
        <TopBar crumbs={["PR Checks", "..."]} />
        <div className="flex-1 overflow-auto p-6">
          {missing ? (
            <p className="text-sm text-muted-foreground">
              This pull request does not exist. <Link to="/gavelspaces" className="underline">Back to the gavelspaces</Link>
            </p>
          ) : (
            <LoadError what="pull request" onRetry={() => void refetch()} />
          )}
        </div>
      </div>
    );
  }

  if (isLoading || !pr) {
    return (
      <div className="flex flex-col">
        <TopBar crumbs={["PR Checks", "..."]} />
        <div className="flex-1 overflow-auto p-6">
          <div className="mb-5">
            <Skeleton className="mb-2 h-6 w-24" />
            <Skeleton className="mb-2 h-8 w-80" />
            <Skeleton className="h-4 w-64" />
          </div>
          <Skeleton className="mb-4 h-16 w-full rounded-xl" />
          <div className="rounded-xl border border-border p-4">
            <SkeletonText lines={3} />
          </div>
        </div>
      </div>
    );
  }

  const hasGate = !!pr.gateResult;
  const projectHasNoGate = project.data !== undefined && project.data.qualityGateRules.length === 0;
  const incomplete = (pr.gateResult?.conditions ?? []).some((c) => c.state === "incomplete");
  const gateStatus = !hasGate || projectHasNoGate ? "pending" : pr.gateResult!.passed ? (incomplete ? "warn" : "pass") : "fail";
  const gateTitle = !hasGate
    ? "Pending"
    : projectHasNoGate
      ? "No quality gate"
      : pr.gateResult!.passed
        ? incomplete
          ? "Quality gate passed, incomplete"
          : "Quality gate passed"
        : "Quality gate failed";

  const conditions = pr.gateResult?.conditions ?? [];
  const conditionCount = conditions.length;
  const gateDescription = !hasGate
    ? "The quality gate has no verdict for this pull request yet."
    : projectHasNoGate
      ? "This project has no quality gate, so no rule judged this pull request."
      : conditionCount > 0
    ? conditionsSummary(conditions)
    : "No conditions evaluated.";

  return (
    <div className="flex flex-col">
      <TopBar crumbs={["PR Checks", `#${pr.number}`]} />
      <div className="flex-1 overflow-auto p-6">
        <div className="mb-5 flex items-start gap-5">
          <div className="flex-1">
            <div className="mb-2 flex items-center gap-2.5">
              <span className="font-mono text-xs text-muted-foreground">
                #{pr.number}
              </span>
              <Link to={projectPath(pr.projectKey)} className="text-xs text-muted-foreground underline">
                {pr.projectKey}
              </Link>
            </div>
            <h1 className="mb-2 text-2xl font-semibold tracking-tight">
              {pr.title}
            </h1>
            <div className="flex items-center gap-2.5 text-xs text-muted-foreground">
              {pr.petitioner !== "" && (
                <>
                  <Avatar
                    initials={pr.petitioner
                      .split(" ")
                      .map((w) => w[0])
                      .join("")
                      .slice(0, 2)
                      .toUpperCase()}
                    tone="teal"
                  />
                  <span>{pr.petitioner}</span>
                </>
              )}
              <span className="rounded bg-muted px-2 py-0.5 font-mono text-foreground">
                {pr.sourceBranch}
              </span>
              <span>→</span>
              <span className="rounded bg-muted px-2 py-0.5 font-mono text-foreground">
                {pr.targetBranch}
              </span>
            </div>
          </div>
        </div>

        <QualityGateBanner
          status={gateStatus}
          title={gateTitle}
          description={gateDescription}
          className="mb-4"
        />

        {conditions.length > 0 && (
          <Card className="p-4">
            <div className="mb-1.5 text-label font-medium">
              Quality gate conditions
            </div>
            <div>
              {conditions.map((c) => {
                const { status, label } = rulingStateView(c.state);
                return (
                  <CheckRow
                    key={c.label}
                    label={c.label}
                    status={status}
                    statusLabel={label}
                    value={conditionValue(c)}
                  />
                );
              })}
            </div>
          </Card>
        )}
        <div className="mt-4 flex items-center gap-2.5 text-xs text-muted-foreground">
          <Avatar initials="GV" tone="indigo" />
          <span>
            Commit{" "}
            <span className="font-mono text-foreground">
              {pr.commitSha.slice(0, 7)}
            </span>
            {" "}· last amended {timeAgo(pr.amendedAt)}
          </span>
          {pr.caseFileId && (
            <Link to={`/casefiles/${pr.caseFileId}`} className="ml-auto underline">
              See the run and its findings
            </Link>
          )}
        </div>
      </div>
    </div>
  );
}
