import { useParams, Link } from "react-router-dom";
import { useQuery } from "@tanstack/react-query";
import * as casefileApi from "@/entities/casefile/api";
import { useCaseFileFindings } from "@/entities/finding/use-casefile-findings";
import { placeOf } from "@/entities/finding/place";
import type { Finding } from "@/entities/finding/model";
import { Severity } from "@/shared/ui/severity";
import { Badge } from "@/shared/ui/badge";
import { Card, CardHeader, CardTitle, CardContent } from "@/shared/ui/card";
import { TopBar } from "@/shared/ui/top-bar";
import { Spinner } from "@/shared/ui/spinner";
import { RunScopeText } from "@/entities/casefile/ui/run-scope";
import { lookedForFindings, sameScope, whyNoFindingsIn } from "@/entities/casefile/unseen";
import { ApiErrorResponse } from "@/shared/api/client";
import { RunHead, type Side } from "./casefile-diff-head";
import { LoadMore } from "@/shared/ui/load-more";
import { LoadError } from "@/shared/ui/load-error";
import { useVisibleRows } from "@/shared/lib/use-visible-rows";

function diffFindings(
  baseFindings: Finding[],
  compareFindings: Finding[],
) {
  const baseSet = new Set(baseFindings.map((f) => f.fingerprint));
  const compareSet = new Set(compareFindings.map((f) => f.fingerprint));

  const onlyInCompare = compareFindings.filter((f) => !baseSet.has(f.fingerprint));
  const onlyInBase = baseFindings.filter((f) => !compareSet.has(f.fingerprint));
  const inBoth = compareFindings.filter((f) => baseSet.has(f.fingerprint));

  return { onlyInCompare, onlyInBase, inBoth };
}

function FindingsList({ findings, where }: { findings: Finding[]; where: string }) {
  const rows = useVisibleRows(findings, where);
  if (findings.length === 0) {
    return (
      <p className="py-3 text-xs text-muted-foreground">
        No findings {where}
      </p>
    );
  }

  return (
    <div className="divide-y divide-border">
      {rows.visible.map((f) => (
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
        </div>
      ))}
      <LoadMore
        shown={rows.visible.length}
        hasMore={rows.hasMore}
        onLoadMore={rows.showMore}
      />
    </div>
  );
}

const SIDE_NAME: Record<Side, string> = { base: "base", compare: "compare" };

function isGone(error: unknown): boolean {
  return error instanceof ApiErrorResponse && error.status === 404;
}

function GoneRun({ side, id }: { side: Side; id: string }) {
  return (
    <p data-testid="compare-run-missing" className="text-sm text-muted-foreground">
      The {SIDE_NAME[side]} run (<code>#{id.slice(0, 8)}</code>) is no longer there.
    </p>
  );
}

export function CaseFileDiffPage() {
  const { id, compareId } = useParams();

  const baseCaseFileQuery = useQuery({
    queryKey: ["casefile", id],
    queryFn: () => casefileApi.getCaseFile(id!),
    enabled: !!id,
  });

  const compareCaseFileQuery = useQuery({
    queryKey: ["casefile", compareId],
    queryFn: () => casefileApi.getCaseFile(compareId!),
    enabled: !!compareId,
  });

  const baseFindingsQuery = useCaseFileFindings(id);
  const compareFindingsQuery = useCaseFileFindings(compareId);

  const sides = [
    { side: "base" as const, id: id!, queries: [baseCaseFileQuery, baseFindingsQuery] },
    { side: "compare" as const, id: compareId!, queries: [compareCaseFileQuery, compareFindingsQuery] },
  ];
  const gone = sides.filter(({ queries }) => queries.some((q) => isGone(q.error)));
  const failed = sides.flatMap(({ queries }) => queries).filter((q) => q.isError && !isGone(q.error));
  if (gone.length > 0) {
    return (
      <div className="flex flex-col">
        <TopBar crumbs={["Case Files", "Run Diff"]} />
        <div className="flex flex-col gap-3 p-d-page">
          <h1 className="font-mono text-2xl font-semibold tracking-tight">Run Diff</h1>
          {gone.map(({ side, id: runId }) => (
            <GoneRun key={side} side={side} id={runId} />
          ))}
          {failed.length > 0 && (
            <LoadError what="findings to compare" onRetry={() => failed.forEach((q) => void q.refetch())} />
          )}
          <Link to="/gavelspaces" className="text-sm underline">Back to gavelspaces</Link>
        </div>
      </div>
    );
  }
  if (failed.length > 0) {
    return <LoadError what="findings to compare" onRetry={() => failed.forEach((q) => void q.refetch())} />;
  }

  const baseCaseFile = baseCaseFileQuery.data;
  const compareCaseFile = compareCaseFileQuery.data;
  const baseFindings = baseFindingsQuery.data;
  const compareFindings = compareFindingsQuery.data;
  const loadingBase = baseFindingsQuery.isLoading;
  const loadingCompare = compareFindingsQuery.isLoading;

  if (loadingBase || loadingCompare || !baseCaseFile || !compareCaseFile) {
    return <Spinner />;
  }

  const base = baseFindings ?? [];
  const compare = compareFindings ?? [];
  const { onlyInCompare, onlyInBase, inBoth } = diffFindings(base, compare);
  const sharedScope = sameScope(baseCaseFile.scope, compareCaseFile.scope);
  const unmeasured = ([["base", baseCaseFile], ["compare", compareCaseFile]] as const).filter(
    ([, run]) => !lookedForFindings(run),
  );
  const differentProjects =
    !!baseCaseFile.projectKey && !!compareCaseFile.projectKey && baseCaseFile.projectKey !== compareCaseFile.projectKey;

  return (
    <div className="flex flex-col">
      <TopBar
        crumbs={[
          "Case Files",
          `${baseCaseFile.commitSha.slice(0, 7)} vs ${compareCaseFile.commitSha.slice(0, 7)}`,
        ]}
      />
      <div className="flex-1 overflow-auto p-6">
        <div className="mb-6">
          <h1 className="font-mono text-2xl font-semibold tracking-tight">
            Run Diff
          </h1>
        </div>

        <div className="mb-4 grid grid-cols-1 gap-4 md:grid-cols-2">
          <RunHead side="base" run={baseCaseFile} showScope={!sharedScope} />
          <RunHead side="compare" run={compareCaseFile} showScope={!sharedScope} />
        </div>

        {sharedScope && (
          <p data-testid="compare-same-scope" className="mb-4 flex flex-wrap items-center gap-x-2 text-xs text-muted-foreground">
            <span>{baseCaseFile.scope === null ? "Both runs:" : "Both looked at"}</span>
            <RunScopeText scope={baseCaseFile.scope} />
          </p>
        )}

        {differentProjects && (
          <p data-testid="compare-different-projects" className="mb-4 text-sm text-warning">
            These runs are of different projects: <strong>{baseCaseFile.projectKey}</strong> and{" "}
            <strong>{compareCaseFile.projectKey}</strong>.
          </p>
        )}

        {unmeasured.length > 0 ? (
          <div className="flex flex-col gap-2">
            {unmeasured.map(([side, run]) => (
              <p key={side} data-testid="compare-run-unmeasured" className="text-sm text-muted-foreground">
                {whyNoFindingsIn(SIDE_NAME[side], run)}, so there is nothing to compare.
              </p>
            ))}
          </div>
        ) : (
          <Findings onlyInCompare={onlyInCompare} onlyInBase={onlyInBase} inBoth={inBoth} />
        )}
      </div>
    </div>
  );
}

interface FindingsProps {
  onlyInCompare: Finding[];
  onlyInBase: Finding[];
  inBoth: Finding[];
}

function Findings({ onlyInCompare, onlyInBase, inBoth }: FindingsProps) {
  return (
    <>
      <div className="mb-6 grid grid-cols-1 gap-4 sm:grid-cols-3">
        <Card>
          <CardHeader className="pb-2">
            <CardTitle className="text-sm text-muted-foreground">Only in the compare run</CardTitle>
          </CardHeader>
          <CardContent>
            <p className="text-2xl font-bold">{onlyInCompare.length}</p>
          </CardContent>
        </Card>
        <Card>
          <CardHeader className="pb-2">
            <CardTitle className="text-sm text-muted-foreground">Only in the base run</CardTitle>
          </CardHeader>
          <CardContent>
            <p className="text-2xl font-bold">{onlyInBase.length}</p>
          </CardContent>
        </Card>
        <Card>
          <CardHeader className="pb-2">
            <CardTitle className="text-sm text-muted-foreground">In both</CardTitle>
          </CardHeader>
          <CardContent>
            <p className="text-2xl font-bold">{inBoth.length}</p>
          </CardContent>
        </Card>
      </div>

      {onlyInCompare.length > 0 && (
        <Card className="mb-4 p-4">
          <div className="mb-3.5 flex items-center gap-2 text-label font-medium">
            Findings only in the compare run
            <Badge tone="neutral">{onlyInCompare.length}</Badge>
          </div>
          <FindingsList findings={onlyInCompare} where="only in the compare run" />
        </Card>
      )}

      {onlyInBase.length > 0 && (
        <Card className="mb-4 p-4">
          <div className="mb-3.5 flex items-center gap-2 text-label font-medium">
            Findings only in the base run
            <Badge tone="neutral">{onlyInBase.length}</Badge>
          </div>
          <FindingsList findings={onlyInBase} where="only in the base run" />
        </Card>
      )}

      <Card className="p-4">
        <div className="mb-3.5 flex items-center gap-2 text-label font-medium">
          Findings in both runs
          <Badge tone="neutral">{inBoth.length}</Badge>
        </div>
        <FindingsList findings={inBoth} where="in both runs" />
      </Card>
    </>
  );
}
