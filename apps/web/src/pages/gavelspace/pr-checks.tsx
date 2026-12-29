import { useParams, useNavigate } from "react-router-dom";
import type { Pleading } from "@/entities/pleading/model";
import * as pleadingApi from "@/entities/pleading/api";
import { Badge } from "@/shared/ui/badge";
import { Card } from "@/shared/ui/card";
import { LoadMore } from "@/shared/ui/load-more";
import { LoadGate } from "@/shared/ui/load-gate";
import { timeAgo } from "@/shared/lib/format";
import { usePagedList } from "@/shared/lib/use-paged-list";

function gateStatus(pr: Pleading): "pass" | "fail" | "none" | "ungated" {
  if (!pr.gateResult) return "none";
  if (!pr.gateResult.passed) return "fail";
  return pr.gateResult.judgedByGate ? "pass" : "ungated";
}

function GateStatusBadge({ pr }: { pr: Pleading }) {
  const status = gateStatus(pr);
  if (status === "none") return <Badge tone="neutral">Pending</Badge>;
  if (status === "ungated") return <Badge tone="neutral">No quality gate</Badge>;
  return status === "pass" ? (
    <Badge tone="success">Passed</Badge>
  ) : (
    <Badge tone="danger">Failed</Badge>
  );
}

export function PRChecksTab() {
  const { name } = useParams<{ name: string }>();
  const navigate = useNavigate();
  const { items, isLoading, error, stale, reload, hasMore, loadMore, isLoadingMore, loadMoreFailed } = usePagedList({
    queryKey: ["gavelspace-prs", name],
    fetchPage: (cursor) => pleadingApi.listPleadings({ gavelspace: name, cursor }),
    enabled: !!name,
  });

  return (
    <div data-testid="gs-tab-pr-checks">
      <LoadGate
        what="pull requests"
        loading={isLoading}
        error={error}
        stale={stale}
        onRetry={reload}
        isEmpty={items.length === 0}
        empty={
          <p className="text-sm text-muted-foreground">
            No pull requests found. A pull request appears here once a run is sent with{" "}
            <code className="font-mono">gavel judge --server … --pr-number</code>.
          </p>
        }
      >
      <div className="space-y-3">
        {items.map((pr) => (
          <Card
            key={pr.id}
            className="cursor-pointer p-4 transition-colors duration-fast hover:bg-muted/50"
            onClick={() => void navigate(`/pr-checks/${pr.id}`)}
            role="link"
          >
            <div className="flex flex-wrap items-center justify-between gap-4">
              <div className="flex min-w-0 flex-1 basis-72 items-center gap-3">
                <GateStatusBadge pr={pr} />
                <span className="font-mono text-xs text-muted-foreground">
                  #{pr.number}
                </span>
                <span className="min-w-0 truncate text-sm font-medium" title={pr.title}>{pr.title}</span>
                <span className="shrink-0 whitespace-nowrap text-xs text-muted-foreground">{pr.projectKey}</span>
              </div>
              <div className="flex min-w-0 items-center gap-4 text-xs text-muted-foreground">
                {pr.petitioner !== "" && <span className="max-w-[10rem] truncate" title={pr.petitioner}>{pr.petitioner}</span>}
                <span className="max-w-[16rem] truncate rounded bg-muted px-2 py-0.5 font-mono text-foreground" title={pr.sourceBranch}>
                  {pr.sourceBranch}
                </span>
                <span>→</span>
                <span className="max-w-[16rem] truncate rounded bg-muted px-2 py-0.5 font-mono text-foreground" title={pr.targetBranch}>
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
      </LoadGate>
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
