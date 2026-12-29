import { projectPath } from "@/entities/project/path";
import { useState, useMemo } from "react";
import { useParams, useLocation, Link } from "react-router-dom";
import { useQuery } from "@tanstack/react-query";
import { backLinkOf } from "@/entities/casefile/back";
import * as casefileApi from "@/entities/casefile/api";
import { useCaseFileFindings } from "@/entities/finding/use-casefile-findings";
import { CaseFileSummaryCards } from "@/entities/casefile/ui/casefile-summary-cards";
import { RulingsCard } from "@/entities/casefile/ui/rulings-card";
import { AbsoluteBadge } from "@/entities/casefile/ui/absolute-badge";
import { VerdictBadge } from "@/entities/casefile/ui/verdict-badge";
import { NOBODY_LOOKED } from "@/entities/finding/not-looked";
import { FindingsTable } from "@/entities/finding/ui/findings-table";
import { Card, CardContent } from "@/shared/ui/card";
import { Input } from "@/shared/ui/input";
import { LoadMore } from "@/shared/ui/load-more";
import { LoadError } from "@/shared/ui/load-error";
import { LoadGate } from "@/shared/ui/load-gate";
import { Spinner } from "@/shared/ui/spinner";
import { ApiErrorResponse } from "@/shared/api/client";
import { useVisibleRows } from "@/shared/lib/use-visible-rows";
import { TopBar } from "@/shared/ui/top-bar";
import { ArrowLeft, GitCommit, GitBranch, Calendar, Target } from "lucide-react";
import { timeAgo } from "@/shared/lib/format";
import type { Severity as SeverityType } from "@/entities/finding/model";

const SEVERITY_OPTIONS: SeverityType[] = ["error", "warning", "note"];

function runIsGoneError(error: unknown): boolean {
  return error instanceof ApiErrorResponse && error.status === 404;
}

export function CaseFileDetailPage() {
  const { id } = useParams<{ id: string }>();
  const casefileId = id!;
  const openedFrom = (useLocation().state as { from?: string } | null)?.from;

  const [severityFilter, setSeverityFilter] = useState("");
  const [toolFilter, setToolFilter] = useState("");
  const [fileFilter, setFileFilter] = useState("");

  const { data: caseFile, isLoading: caseFileLoading, error: caseFileError, refetch: refetchCaseFile } = useQuery({
    queryKey: ["casefile", casefileId],
    queryFn: () => casefileApi.getCaseFile(casefileId),
  });

  const { data, isLoading, isError, error: findingsError, refetch } = useCaseFileFindings(casefileId);
  const caseFileFailed = !!caseFileError && !runIsGoneError(caseFileError);

  const findings = useMemo(() => data ?? [], [data]);
  const runIsGone = [caseFileError, findingsError].some(runIsGoneError);

  const tools = useMemo(
    () => [...new Set(findings.map((f) => f.tool))].sort(),
    [findings],
  );

  const filteredFindings = useMemo(() => {
    let result = findings;
    if (severityFilter) result = result.filter((f) => f.severity === severityFilter);
    if (toolFilter) result = result.filter((f) => f.tool === toolFilter);
    if (fileFilter) result = result.filter((f) => f.filePath.toLowerCase().includes(fileFilter.toLowerCase()));
    return result;
  }, [findings, severityFilter, toolFilter, fileFilter]);

  const backLink = backLinkOf(openedFrom, caseFile?.projectKey);

  const rows = useVisibleRows(
    filteredFindings,
    `${severityFilter}|${toolFilter}|${fileFilter}`,
  );

  if (runIsGone) {
    return (
      <div className="flex flex-col">
        <TopBar crumbs={["Case Files", `#${id?.slice(0, 8)}`]} />
        <div className="flex flex-col gap-3 p-d-page">
          <p className="text-sm text-muted-foreground">This run is no longer there.</p>
          <Link to={backLink.to} className="text-sm underline">{backLink.label}</Link>
        </div>
      </div>
    );
  }

  return (
    <div className="flex flex-col">
      <TopBar crumbs={["Case Files", `#${id?.slice(0, 8)}`]} />
      <div className="flex flex-col gap-d-gap overflow-auto p-d-page">
      <div className="flex items-center gap-3">
        <Link to={backLink.to} aria-label={backLink.label} className="text-muted-foreground hover:text-foreground">
          <ArrowLeft className="h-5 w-5" />
        </Link>
        {caseFile && <VerdictBadge outcome={caseFile.verdictOutcome} incomplete={caseFile.rulings.some((ruling) => ruling.state === "incomplete")} />}
        {caseFile && <AbsoluteBadge absolute={caseFile.absolute} />}
      </div>

      {caseFileFailed && !caseFile && (
        <LoadError what="case file" error={caseFileError} onRetry={() => void refetchCaseFile()} />
      )}
      {caseFileLoading && <Spinner />}

      {caseFile && (
        <div className="flex flex-wrap items-center gap-4 text-sm text-muted-foreground">
          <Link
            to={projectPath(caseFile.projectKey)}
            className="inline-flex items-center gap-1.5 text-primary underline-offset-4 hover:underline"
          >
            {caseFile.projectKey}
          </Link>
          <span className="inline-flex items-center gap-1.5">
            <GitCommit className="h-4 w-4" />
            <code className="text-xs">{caseFile.commitSha.slice(0, 8)}</code>
          </span>
          <span className="inline-flex items-center gap-1.5">
            <GitBranch className="h-4 w-4" />
            {caseFile.branch}
          </span>
          {caseFile.scope && (
            <span className="inline-flex items-center gap-1.5" title="What the run looked at">
              <Target className="h-4 w-4" />
              <code className="text-xs">{caseFile.scope.pattern}</code>
              {caseFile.scope.excludes.length > 0 && (
                <span className="text-xs">excluding {caseFile.scope.excludes.join(", ")}</span>
              )}
            </span>
          )}
          <span className="inline-flex items-center gap-1.5">
            <Calendar className="h-4 w-4" />
            <span title={caseFile.createdAt}>{timeAgo(caseFile.createdAt)}</span>
          </span>
        </div>
      )}

      {caseFile && <CaseFileSummaryCards caseFile={caseFile} />}

      {caseFile && <RulingsCard rulings={caseFile.rulings} />}

      <div className="flex flex-wrap items-center gap-3">
        <select
          value={severityFilter}
          onChange={(e) => setSeverityFilter(e.target.value)}
          className="h-9 rounded-md border border-input bg-transparent px-3 text-sm"
          aria-label="Filter by severity"
        >
          <option value="">All severities</option>
          {SEVERITY_OPTIONS.map((l) => (
            <option key={l} value={l}>{l}</option>
          ))}
        </select>

        <select
          value={toolFilter}
          onChange={(e) => setToolFilter(e.target.value)}
          className="h-9 rounded-md border border-input bg-transparent px-3 text-sm"
          aria-label="Filter by tool"
        >
          <option value="">All tools</option>
          {tools.map((t) => (
            <option key={t} value={t}>{t}</option>
          ))}
        </select>

        <Input
          value={fileFilter}
          onChange={(e) => setFileFilter(e.target.value)}
          placeholder="Filter by file path..."
          className="max-w-xs"
          aria-label="Filter by file path"
        />

        {!isError && !isLoading && (
          <span className="text-sm text-muted-foreground">
            {caseFile?.totalFindings === null ? NOBODY_LOOKED : `${filteredFindings.length} finding(s)`}
          </span>
        )}
      </div>

      <Card>
        <CardContent className="p-0">
          <LoadGate
            what="findings"
            loading={isLoading}
            error={isError ? findingsError : undefined}
            onRetry={() => void refetch()}
          >
            <FindingsTable findings={rows.visible} notMeasured={caseFile?.totalFindings === null} filtered={!!(severityFilter || toolFilter || fileFilter)} />
          </LoadGate>
          <LoadMore
            shown={rows.visible.length}
            hasMore={rows.hasMore}
            onLoadMore={rows.showMore}
          />
        </CardContent>
      </Card>
      </div>
    </div>
  );
}
