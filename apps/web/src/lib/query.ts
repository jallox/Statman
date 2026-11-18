import { QueryClient, useQuery } from "@tanstack/react-query";
import { useCallback, useState } from "react";
import { ApiError } from "./api";

export const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      refetchOnWindowFocus: false,
      staleTime: 15_000,
      retry: (failureCount, error) => {
        if (error instanceof ApiError) {
          return error.status >= 500 && failureCount < 1;
        }
        return false;
      },
    },
  },
});

export interface Page<T> {
  items: T[];
  next_cursor?: string | null;
}

export interface PaginatedQueryResult<T> {
  items: T[];
  pageIndex: number;
  hasNext: boolean;
  hasPrevious: boolean;
  isLoading: boolean;
  isError: boolean;
  error: unknown;
  isFetching: boolean;
  isEmpty: boolean;
  nextPage: () => void;
  previousPage: () => void;
  reset: () => void;
  refetch: () => void;
}

export function usePaginatedQuery<T>(
  key: readonly unknown[],
  fetchPage: (cursor?: string) => Promise<Page<T>>,
): PaginatedQueryResult<T> {
  const [cursors, setCursors] = useState<string[]>([]);
  const cursor = cursors.length > 0 ? cursors[cursors.length - 1] : undefined;

  const query = useQuery({
    queryKey: [...key, cursor ?? null],
    queryFn: () => fetchPage(cursor),
  });

  const nextCursor = query.data?.next_cursor ?? null;
  const items = query.data?.items ?? [];

  const nextPage = useCallback(() => {
    if (nextCursor) setCursors((previous) => [...previous, nextCursor]);
  }, [nextCursor]);
  const previousPage = useCallback(
    () => setCursors((previous) => previous.slice(0, -1)),
    [],
  );
  const reset = useCallback(() => setCursors([]), []);
  const refetchQuery = query.refetch;
  const refetch = useCallback(() => {
    void refetchQuery();
  }, [refetchQuery]);

  return {
    items,
    pageIndex: cursors.length,
    hasNext: Boolean(nextCursor),
    hasPrevious: cursors.length > 0,
    isLoading: query.isLoading,
    isError: query.isError,
    error: query.error,
    isFetching: query.isFetching,
    isEmpty: !query.isLoading && !query.isError && items.length === 0,
    nextPage,
    previousPage,
    reset,
    refetch,
  };
}
