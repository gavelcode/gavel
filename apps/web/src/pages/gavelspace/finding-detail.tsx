import { useEffect, useMemo, useRef } from "react";
import { Link, useLocation, useParams, useSearchParams } from "react-router-dom";
import { useQuery } from "@tanstack/react-query";
import { ArrowLeft } from "lucide-react";
import * as findingApi from "@/entities/finding/api";
import { placeWithLineOf } from "@/entities/finding/place";
import { findingStatusText } from "@/entities/finding/status-text";
import { fetchSource, SourceNotFoundError } from "@/entities/source/api";
import { CodeViewer } from "@/features/code-viewer/code-viewer";
import { inferLanguageFromExtension } from "@/features/code-viewer/syntax";
import { Badge } from "@/shared/ui/badge";
import { Severity } from "@/shared/ui/severity";
import { Spinner } from "@/shared/ui/spinner";
import { EmptyState } from "@/shared/ui/empty-state";
import { LoadError } from "@/shared/ui/load-error";

export function FindingDetailPage() {
  const { name, findingId } = useParams<{ name: string; findingId: string }>();
  const projectKey = useSearchParams()[0].get("project");
  const viewerRef = useRef<HTMLDivElement>(null);
  const cameFrom = (useLocation().state as { from?: string } | null)?.from;

  const findingsQuery = useQuery({
    queryKey: ["gavelspace-finding", name, findingId, projectKey],
    queryFn: () =>
      findingApi.listGlobalFindings({ gavelspace: name, fingerprint: findingId }),
    enabled: !!name && !!findingId,
  });

  const finding = findingsQuery.data?.items.find(
    (f) => f.fingerprint === findingId && (projectKey === null || f.projectKey === projectKey),
  );

  const casefileId = finding?.casefileId;

  const sourceQuery = useQuery({
    queryKey: ["source", casefileId, finding?.filePath],
    queryFn: () => fetchSource(casefileId!, finding!.filePath),
    enabled: !!casefileId && !!finding,
    retry: false,
  });

  const sourceContent = sourceQuery.data?.content;
  const coverageMap = useMemo(
    () => sourceQuery.data?.coverage,
    [sourceQuery.data],
  );

  useEffect(() => {
    if (!sourceContent || !viewerRef.current) return;
    const row = viewerRef.current.querySelector(
      "[data-active='true']",
    );
    if (row && typeof row.scrollIntoView === "function") {
      row.scrollIntoView({ block: "center" });
    }
  }, [sourceContent]);

  if (findingsQuery.isLoading) {
    return (
      <div className="p-6">
        <Spinner />
      </div>
    );
  }

  if (findingsQuery.isError) {
    return (
      <div className="flex flex-col gap-4 p-6">
        <BackLink name={name} cameFrom={cameFrom} />
        <LoadError what="finding" onRetry={() => void findingsQuery.refetch()} />
      </div>
    );
  }

  if (!finding) {
    return (
      <div className="flex flex-col gap-4 p-6">
        <BackLink name={name} cameFrom={cameFrom} />
        <EmptyState title="Finding not found" description="No finding matches this URL in the current gavelspace." />
      </div>
    );
  }

  return (
    <div className="flex flex-col gap-4 p-6">
      <BackLink name={name} cameFrom={cameFrom} />

      <div>
        <div className="mb-2 flex flex-wrap items-center gap-2">
          <Severity level={finding.severity} />
          <Badge tone="neutral">{finding.ruleId}</Badge>
          <Badge tone="neutral">{finding.tool}</Badge>
          <Badge tone={finding.status === "new" ? "accent" : "neutral"}>
            {findingStatusText(finding.status)}
          </Badge>
        </div>
        <h2 className="text-xl font-semibold tracking-tight">{finding.message}</h2>
        <div className="mt-1.5 font-mono text-xs text-muted-foreground">
          {placeWithLineOf(finding.filePath, finding.line)}
        </div>
      </div>

      {!casefileId && <SourceNotAvailable />}

      {sourceQuery.isLoading && <Spinner />}

      {sourceQuery.isError &&
        (sourceQuery.error instanceof SourceNotFoundError ? (
          <SourceNotAvailable />
        ) : (
          <LoadError what="source" error={sourceQuery.error} onRetry={() => void sourceQuery.refetch()} />
        ))}

      {sourceContent !== undefined && (
        <div ref={viewerRef}>
          <CodeViewer
            source={sourceContent}
            findings={[finding]}
            activeLine={finding.line}
            language={inferLanguageFromExtension(finding.filePath)}
            coverage={coverageMap}
          />
        </div>
      )}
    </div>
  );
}

function SourceNotAvailable() {
  return (
    <EmptyState
      title="Source not available for this run"
      description="The run that reported this finding did not store this file. The CLI stores the files its findings point to when it sends a run to the server."
    />
  );
}

function BackLink({ name, cameFrom }: { name: string | undefined; cameFrom: string | undefined }) {
  return (
    <Link
      to={cameFrom ?? `/gavelspaces/${encodeURIComponent(name ?? "")}/findings`}
      className="inline-flex items-center gap-1.5 text-sm text-muted-foreground hover:text-foreground"
    >
      <ArrowLeft className="h-3.5 w-3.5" aria-hidden="true" />
      Back to findings
    </Link>
  );
}
