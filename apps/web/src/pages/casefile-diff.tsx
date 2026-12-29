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

  const queries = [baseCaseFileQuery, compareCaseFileQuery, baseFindingsQuery, compareFindingsQuery];
  if (queries.some((q) => q.isError)) {
    return (
      <LoadError
        what="findings to compare"
        onRetry={() => queries.filter((q) => q.isError).forEach((q) => void q.refetch())}
      />
    );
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
          <p className="mt-1 text-label text-muted-foreground">
            Comparing{" "}
            <Link to={`/casefiles/${id}`} className="text-primary underline-offset-4 hover:underline">
              <code>{baseCaseFile.commitSha.slice(0, 7)}</code>
            </Link>
            {" "}(base) with{" "}
            <Link to={`/casefiles/${compareId}`} className="text-primary underline-offset-4 hover:underline">
              <code>{compareCaseFile.commitSha.slice(0, 7)}</code>
            </Link>
            {" "}(compare)
          </p>
        </div>

        <div className="mb-6 grid grid-cols-3 gap-4">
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
      </div>
    </div>
  );
}
