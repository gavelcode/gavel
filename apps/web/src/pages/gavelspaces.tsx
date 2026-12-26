import { useNavigate } from "react-router-dom";
import * as gsApi from "@/entities/gavelspace/api";
import { TopBar } from "@/shared/ui/top-bar";
import { Badge } from "@/shared/ui/badge";
import { Card } from "@/shared/ui/card";
import { SkeletonCard } from "@/shared/ui/skeleton";
import { HowToRegister } from "@/entities/gavelspace/ui/how-to-register";
import { LoadMore } from "@/shared/ui/load-more";
import { LoadError } from "@/shared/ui/load-error";
import { usePagedList } from "@/shared/lib/use-paged-list";

export function GavelspacesPage() {
  const navigate = useNavigate();
  const { items, isLoading, failed, reload, hasMore, loadMore, isLoadingMore, loadMoreFailed } = usePagedList({
    queryKey: ["gavelspaces"],
    fetchPage: (cursor) => gsApi.listGavelspaces({ cursor }),
  });

  return (
    <div className="flex flex-col">
      <TopBar crumbs={["Gavelspaces"]} />
      <div className="flex-1 overflow-auto p-6">
        {isLoading && (
          <div className="space-y-3">
            {Array.from({ length: 3 }, (_, i) => (
              <SkeletonCard key={i} />
            ))}
          </div>
        )}
        {failed && <LoadError what="gavelspaces" onRetry={reload} />}
        {!isLoading && !failed && items.length === 0 && (
          <div className="flex flex-col items-center py-12 text-center">
            <h3 className="text-sm font-medium text-foreground">No gavelspaces found</h3>
            <p className="mt-1 max-w-xl text-sm text-muted-foreground">
              <HowToRegister />
            </p>
          </div>
        )}
        <div className="space-y-3">
          {items.map((gs) => (
            <Card
              key={gs.name}
              className="cursor-pointer p-4 transition-colors duration-fast hover:bg-muted/50"
              onClick={() => void navigate(`/gavelspaces/${encodeURIComponent(gs.name)}`)}
              role="link"
            >
              <div className="flex items-center justify-between">
                <div className="flex items-center gap-3">
                  <span className="text-sm font-medium">{gs.name}</span>
                </div>
                <div className="flex items-center gap-4 text-xs text-muted-foreground">
                  <Badge tone="neutral">
                    {gs.projectCount} {gs.projectCount === 1 ? "project" : "projects"}
                  </Badge>
                  <span>Created {new Date(gs.createdAt).toLocaleDateString()}</span>
                </div>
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
