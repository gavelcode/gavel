import { useMemo } from "react";
import { useInfiniteQuery, type QueryKey } from "@tanstack/react-query";
import type { PaginatedResponse } from "@/shared/api/types";

interface PagedListOptions<T> {
  queryKey: QueryKey;
  fetchPage: (cursor?: string) => Promise<PaginatedResponse<T>>;
  enabled?: boolean;
}

export function usePagedList<T>({ queryKey, fetchPage, enabled }: PagedListOptions<T>) {
  const query = useInfiniteQuery({
    queryKey,
    queryFn: ({ pageParam }) => fetchPage(pageParam ?? undefined),
    initialPageParam: null as string | null,
    getNextPageParam: (last) => last.nextCursor ?? null,
    enabled,
  });

  const items = useMemo(
    () => query.data?.pages.flatMap((page) => page.items) ?? [],
    [query.data],
  );

  return {
    items,
    isLoading: query.isLoading,
    failed: query.isError && !query.data,
    stale: query.isError && !!query.data && !query.isFetchNextPageError,
    error: query.isError && !query.data ? query.error : undefined,
    reload: () => void query.refetch(),
    hasMore: query.hasNextPage,
    loadMore: () => void query.fetchNextPage(),
    isLoadingMore: query.isFetchingNextPage,
    loadMoreFailed: query.isFetchNextPageError,
  };
}
