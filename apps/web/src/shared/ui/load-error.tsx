import { reasonOf } from "@/shared/api/client";
import { Button } from "./button";

interface LoadErrorProps {
  what: string;
  onRetry: () => void;
  error?: unknown;
}

export function LoadError({ what, onRetry, error }: LoadErrorProps) {
  return (
    <div role="alert" className="flex flex-col items-center gap-2 p-6 text-sm text-danger">
      <span>Could not load the {what}.</span>
      {error !== undefined && error !== null && (
        <span className="text-xs text-muted-foreground">{reasonOf(error)}</span>
      )}
      <Button variant="outline" size="sm" onClick={onRetry}>
        Try again
      </Button>
    </div>
  );
}
