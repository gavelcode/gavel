import { Navigate, useNavigate } from "react-router-dom";
import * as gsApi from "@/entities/gavelspace/api";
import { HowToRegister } from "@/entities/gavelspace/ui/how-to-register";
import { TopBar } from "@/shared/ui/top-bar";
import { Card } from "@/shared/ui/card";
import { Badge } from "@/shared/ui/badge";
import { Spinner } from "@/shared/ui/spinner";
import { LoadMore } from "@/shared/ui/load-more";
import { LoadGate } from "@/shared/ui/load-gate";
import { LoadError } from "@/shared/ui/load-error";
import { usePagedList } from "@/shared/lib/use-paged-list";

export function HomePage() {
  const navigate = useNavigate();
  const { items, isLoading, failed, error, stale, reload, hasMore, loadMore, isLoadingMore, loadMoreFailed } = usePagedList({
    queryKey: ["gavelspaces"],
    fetchPage: (cursor) => gsApi.listGavelspaces({ cursor }),
  });

  if (isLoading) {
    return (
      <div className="flex flex-col">
        <TopBar crumbs={["Home"]} />
        <div className="flex-1 p-6"><Spinner /></div>
      </div>
    );
  }

  if (failed) {
    return (
      <div className="flex flex-col">
        <TopBar crumbs={["Home"]} />
        <div className="flex-1 p-6">
          <LoadError what="gavelspaces" error={error} onRetry={reload} />
        </div>
      </div>
    );
  }

  if (items.length === 1 && !hasMore) {
    return <Navigate to={`/gavelspaces/${encodeURIComponent(items[0].name)}`} replace />;
  }

  if (items.length === 0) {
    return (
      <div className="flex flex-col">
        <TopBar crumbs={["Home"]} />
        <div className="flex-1 p-6">
          <Card className="p-6 text-center">
            <h2 className="mb-2 text-base font-semibold">No gavelspaces yet</h2>
            <p className="text-sm text-muted-foreground">
              <HowToRegister />
            </p>
          </Card>
        </div>
      </div>
    );
  }

  return (
    <div className="flex flex-col">
      <TopBar crumbs={["Home"]} />
      <div className="flex-1 overflow-auto p-6">
        {stale && (
          <LoadGate what="gavelspaces" loading={false} stale onRetry={reload}>
            {null}
          </LoadGate>
        )}
        <div className="grid grid-cols-1 gap-4 md:grid-cols-2 lg:grid-cols-3">
          {items.map((gs) => (
            <Card
              key={gs.name}
              className="cursor-pointer p-5 transition-colors duration-fast hover:bg-muted/50"
              onClick={() => void navigate(`/gavelspaces/${encodeURIComponent(gs.name)}`)}
              role="link"
            >
              <div className="mb-3 flex items-center justify-between">
                <h3 className="text-base font-semibold tracking-tight">{gs.name}</h3>
                <Badge tone="neutral">
                  {gs.projectCount} {gs.projectCount === 1 ? "project" : "projects"}
                </Badge>
              </div>
              <div className="text-xs text-muted-foreground">
                Created {new Date(gs.createdAt).toLocaleDateString()}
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
    </div>
  );
}
