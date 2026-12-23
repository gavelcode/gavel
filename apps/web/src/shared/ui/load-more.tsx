import { Button } from "./button";

interface LoadMoreProps {
  shown: number;
  hasMore: boolean;
  onLoadMore: () => void;
  isLoading?: boolean;
  failed?: boolean;
}

export function LoadMore({ shown, hasMore, onLoadMore, isLoading, failed }: LoadMoreProps) {
  if (!hasMore) return null;
  return (
    <div className="flex flex-col items-center gap-2 p-4 text-xs text-muted-foreground">
      <span>Showing the first {shown}</span>
      {failed && !isLoading && (
        <span role="alert" className="text-danger">
          Could not load more. Try again.
        </span>
      )}
      <Button variant="outline" size="sm" onClick={onLoadMore} loading={isLoading}>
        Load more
      </Button>
    </div>
  );
}
