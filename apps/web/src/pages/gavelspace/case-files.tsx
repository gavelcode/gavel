import { ScrollTable } from "@/shared/ui/scroll-table";
import { projectPath } from "@/entities/project/path";
import { useParams, useLocation, Link } from "react-router-dom";
import * as casefileApi from "@/entities/casefile/api";
import { RunScopeText } from "@/entities/casefile/ui/run-scope";
import { AbsoluteBadge } from "@/entities/casefile/ui/absolute-badge";
import { VerdictBadge } from "@/entities/casefile/ui/verdict-badge";
import { Card, CardContent } from "@/shared/ui/card";
import { LoadMore } from "@/shared/ui/load-more";
import { LoadGate } from "@/shared/ui/load-gate";
import { usePagedList } from "@/shared/lib/use-paged-list";
import { timeAgo } from "@/shared/lib/format";

export function CaseFilesTab() {
  const { name } = useParams<{ name: string }>();
  const location = useLocation();
  const {
    items: casefiles,
    isLoading,
    error,
    stale,
    reload,
    hasMore,
    loadMore,
    isLoadingMore,
    loadMoreFailed,
  } =
    usePagedList({
      queryKey: ["gavelspace-casefiles", name],
      fetchPage: (cursor) => casefileApi.listCaseFiles({ gavelspace: name, cursor }),
      enabled: !!name,
    });

  return (
    <div data-testid="gs-tab-case-files">
      <Card>
        <CardContent className="p-0">
          <LoadGate
            what="case files"
            loading={isLoading}
            error={error}
            stale={stale}
            onRetry={reload}
            isEmpty={casefiles.length === 0}
            empty={<p className="p-6 text-sm text-muted-foreground">No case files yet.</p>}
          >
            <ScrollTable label="Case files">
              <thead>
                <tr className="border-b border-border">
                  <th className="px-4 py-3 text-left font-medium text-muted-foreground">#</th>
                  <th className="px-4 py-3 text-left font-medium text-muted-foreground">Project</th>
                  <th className="px-4 py-3 text-left font-medium text-muted-foreground">Commit</th>
                  <th className="px-4 py-3 text-left font-medium text-muted-foreground">Branch</th>
                  <th className="px-4 py-3 text-left font-medium text-muted-foreground">Findings</th>
                  <th className="px-4 py-3 text-left font-medium text-muted-foreground">Verdict</th>
                  <th className="px-4 py-3 text-left font-medium text-muted-foreground">Date</th>
                  <th className="px-4 py-3 text-left font-medium text-muted-foreground">Looked at</th>
                </tr>
              </thead>
              <tbody>
                {casefiles.map((cf) => (
                  <tr key={cf.id} className="border-b border-border last:border-0">
                    <td className="px-4 py-3">
                      <Link
                        to={`/casefiles/${cf.id}`}
                        state={{ from: location.pathname }}
                        className="font-medium text-primary underline-offset-4 hover:underline"
                      >
                        <code className="text-xs">{cf.id.slice(0, 8)}</code>
                      </Link>
                    </td>
                    <td className="px-4 py-3">
                      <Link
                        to={projectPath(cf.projectKey)}
                        className="text-primary underline-offset-4 hover:underline"
                      >
                        {cf.projectKey}
                      </Link>
                    </td>
                    <td className="px-4 py-3">
                      {cf.commitSha ? <code className="text-xs">{cf.commitSha.slice(0, 8)}</code> : "—"}
                    </td>
                    <td className="px-4 py-3">{cf.branch || "—"}</td>
                    <td className="px-4 py-3">
                      <span>{cf.totalFindings ?? "—"}</span>
                      {cf.newFindings > 0 && (
                        <span className="ml-2 text-xs text-danger">+{cf.newFindings} new</span>
                      )}
                    </td>
                    <td className="px-4 py-3">
                      <span className="inline-flex items-center gap-2">
                        <VerdictBadge outcome={cf.verdictOutcome} judgedByGate={cf.judgedByGate} incomplete={cf.incomplete} />
                        <AbsoluteBadge absolute={cf.absolute} />
                      </span>
                    </td>
                    <td className="px-4 py-3">
                      <span title={cf.createdAt}>{timeAgo(cf.createdAt)}</span>
                    </td>
                    <td className="px-4 py-3 text-xs">
                      <span className="flex flex-wrap items-center gap-x-2">
                        <RunScopeText scope={cf.scope} />
                      </span>
                    </td>
                  </tr>
                ))}
              </tbody>
            </ScrollTable>
          </LoadGate>
          <LoadMore
            shown={casefiles.length}
            hasMore={hasMore}
            onLoadMore={loadMore}
            isLoading={isLoadingMore}
            failed={loadMoreFailed}
          />
        </CardContent>
      </Card>
    </div>
  );
}
