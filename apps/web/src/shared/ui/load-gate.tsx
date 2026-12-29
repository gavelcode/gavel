import type { ReactNode } from "react";
import { ApiErrorResponse } from "@/shared/api/client";
import { Button } from "./button";
import { LoadError } from "./load-error";
import { Spinner } from "./spinner";

interface LoadGateProps {
  what: string;
  loading: boolean;
  error?: unknown;
  onRetry: () => void;
  stale?: boolean;
  notFound?: ReactNode;
  loadingView?: ReactNode;
  isEmpty?: boolean;
  empty?: ReactNode;
  children: ReactNode;
}

export function LoadGate({
  what,
  loading,
  error,
  onRetry,
  stale,
  notFound,
  loadingView,
  isEmpty,
  empty,
  children,
}: LoadGateProps) {
  if (loading) return <>{loadingView ?? <Spinner />}</>;
  if (error !== undefined && error !== null) {
    if (notFound && error instanceof ApiErrorResponse && error.status === 404) return <>{notFound}</>;
    return <LoadError what={what} error={error} onRetry={onRetry} />;
  }
  if (isEmpty) return <>{empty}</>;
  return (
    <>
      {stale && (
        <div role="alert" className="flex items-center justify-between gap-3 border-b border-border bg-warning/10 px-4 py-2 text-xs">
          <span>The {what} could not be refreshed; this is what was loaded earlier.</span>
          <Button variant="outline" size="sm" onClick={onRetry}>
            Try again
          </Button>
        </div>
      )}
      {children}
    </>
  );
}
