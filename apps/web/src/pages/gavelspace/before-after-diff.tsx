import { cn } from "@/shared/lib/utils";
import { NOT_MEASURED_WORDS } from "@/entities/casefile/unseen";

interface BeforeAfterDiffProps {
  before: number | null;
  after: number | null;
}

export function BeforeAfterDiff({ before, after }: BeforeAfterDiffProps) {
  const delta = before === null || after === null ? 0 : after - before;
  return (
    <div
      data-testid="overview-before-after-diff"
      className="flex items-center gap-2 text-xs"
    >
      {before !== null && (
        <>
          <span className="text-muted-foreground">before: {before}</span>
          <span className="text-muted-foreground">→</span>
        </>
      )}
      <span
        className={cn(
          "font-medium",
          delta > 0 ? "text-danger" : delta < 0 ? "text-success" : "text-muted-foreground",
        )}
      >
        after: {after ?? NOT_MEASURED_WORDS}
      </span>
    </div>
  );
}
