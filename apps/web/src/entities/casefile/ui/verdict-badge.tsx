import { CheckCircle2, XCircle, MinusCircle } from "lucide-react";

interface VerdictBadgeProps {
  outcome: string;
  judgedByGate: boolean;
  withoutGate?: number;
  incomplete?: boolean;
}

export function VerdictBadge({ outcome, judgedByGate, withoutGate = 0, incomplete = false }: VerdictBadgeProps) {
  return (
    <span className="inline-flex items-center gap-1.5">
      <Verdict outcome={outcome} judgedByGate={judgedByGate} withoutGate={withoutGate} />
      {incomplete && (
        <span className="rounded-full bg-warning/15 px-2 py-0.5 text-xs font-medium text-warning">Incomplete</span>
      )}
    </span>
  );
}

function Verdict({ outcome, judgedByGate, withoutGate }: { outcome: string; judgedByGate: boolean; withoutGate: number }) {
  if (outcome === "pass" && !judgedByGate) {
    return (
      <span className="inline-flex items-center gap-1 rounded-full bg-muted px-2.5 py-0.5 text-xs font-medium text-muted-foreground">
        <MinusCircle className="h-3.5 w-3.5" />
        No quality gate
      </span>
    );
  }

  if (outcome === "pass") {
    return (
      <span className="inline-flex items-center gap-1 rounded-full bg-success/15 px-2.5 py-0.5 text-xs font-medium text-success">
        <CheckCircle2 className="h-3.5 w-3.5" />
        {withoutGate > 0 ? `Passed, ${withoutGate} without a quality gate` : "Passed"}
      </span>
    );
  }


  if (outcome === "fail") {
    return (
      <span className="inline-flex items-center gap-1 rounded-full bg-danger/15 px-2.5 py-0.5 text-xs font-medium text-danger">
        <XCircle className="h-3.5 w-3.5" />
        Failed
      </span>
    );
  }

  return (
    <span className="inline-flex items-center gap-1 rounded-full bg-muted px-2.5 py-0.5 text-xs font-medium text-muted-foreground">
      <MinusCircle className="h-3.5 w-3.5" />
      Pending
    </span>
  );
}
