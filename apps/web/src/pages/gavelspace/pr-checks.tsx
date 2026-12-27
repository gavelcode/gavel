import { useParams, useNavigate } from "react-router-dom";
import type { Pleading } from "@/entities/pleading/model";
import * as pleadingApi from "@/entities/pleading/api";
import { Badge } from "@/shared/ui/badge";
import { Card } from "@/shared/ui/card";
import { SkeletonCard } from "@/shared/ui/skeleton";
import { LoadMore } from "@/shared/ui/load-more";
import { LoadError } from "@/shared/ui/load-error";
import { timeAgo } from "@/shared/lib/format";
import { usePagedList } from "@/shared/lib/use-paged-list";

function gateStatus(pr: Pleading): "pass" | "fail" | "none" {
  if (!pr.gateResult) return "none";
  return pr.gateResult.passed ? "pass" : "fail";
}

function GateStatusBadge({ pr }: { pr: Pleading }) {
  const status = gateStatus(pr);
  if (status === "none") return <Badge tone="neutral">Pending</Badge>;
  return status === "pass" ? (
    <Badge tone="success">Passed</Badge>
  ) : (
    <Badge tone="danger">Failed</Badge>
  );
}

export function PRChecksTab() {
  const { name } = useParams<{ name: string }>();
  const navigate = useNavigate();
  const { items, isLoading, failed, reload, hasMore, loadMore, isLoadingMore, loadMoreFailed } = usePagedList({
    queryKey: ["gavelspace-prs", name],
    fetchPage: (cursor) => pleadingApi.listPleadings({ gavelspace: name, cursor }),
    enabled: !!name,
  });

  return (
    <div data-testid="gs-tab-pr-checks">
      {isLoading && (
        <div className="space-y-3">
          {Array.from({ length: 3 }, (_, i) => (
            <SkeletonCard key={i} />
          ))}
        </div>
      )}
      {failed && <LoadError what="pull requests" onRetry={reload} />}
      {!isLoading && !failed && items.length === 0 && (
        <p className="text-sm text-muted-foreground">
          No pull requests found. A pull request appears here once a run is sent with{" "}
          <code className="font-mono">gavel judge --server … --pr-number</code>.
        </p>
      )}
      <div className="space-y-3">
        {items.map((pr) => (
          <Card
            key={pr.id}
            className="cursor-pointer p-4 transition-colors duration-fast hover:bg-muted/50"
            onClick={() => void navigate(`/pr-checks/${pr.id}`)}
            role="link"
          >
            <div className="flex items-center justify-between gap-4">
              <div className="flex min-w-0 items-center gap-3">
                <GateStatusBadge pr={pr} />
                <span className="font-mono text-xs text-muted-foreground">
                  #{pr.number}
                </span>
                <span className="min-w-0 truncate text-sm font-medium">{pr.title}</span>
                <span className="shrink-0 whitespace-nowrap text-xs text-muted-foreground">{pr.projectKey}</span>
              </div>
              <div className="flex shrink-0 items-center gap-4 text-xs text-muted-foreground">
                {pr.petitioner !== "" && <span>{pr.petitioner}</span>}
                <span className="rounded bg-muted px-2 py-0.5 font-mono text-foreground">
                  {pr.sourceBranch}
                </span>
                <span>→</span>
                <span className="rounded bg-muted px-2 py-0.5 font-mono text-foreground">
                  {pr.targetBranch}
                </span>
              </div>
            </div>
            <div className="mt-2 text-xs text-muted-foreground">
              Last amended {timeAgo(pr.amendedAt)}
            </div>
          </Card>
        ))}
      </div>
      <LoadMore
        shown={items.length}
        hasMore={hasMore}
        onLoadMore={loadMore}
        isLoading={isLoadingMore}
        failed={loadMoreFailed}
      />
    </div>
  );
}
