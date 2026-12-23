import { Button } from "./button";

interface LoadErrorProps {
  what: string;
  onRetry: () => void;
}

export function LoadError({ what, onRetry }: LoadErrorProps) {
  return (
    <div role="alert" className="flex flex-col items-center gap-3 p-6 text-sm text-danger">
      <span>Could not load the {what}.</span>
      <Button variant="outline" size="sm" onClick={onRetry}>
        Try again
      </Button>
    </div>
  );
}
