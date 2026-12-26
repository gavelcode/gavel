import type { RulingView } from "../model";
import { Card } from "@/shared/ui/card";
import { CheckRow } from "@/shared/ui/check-row";

interface RulingsCardProps {
  rulings: RulingView[];
}

function stateOf(ruling: RulingView): { status: "pass" | "fail" | "warn"; label: string } {
  switch (ruling.state) {
    case "failed":
      return { status: "fail", label: "Failed" };
    case "incomplete":
      return { status: "warn", label: "Incomplete" };
    case "not_evaluated":
      return { status: "warn", label: "Not evaluated" };
    default:
      return { status: "pass", label: "Passed" };
  }
}

export function RulingsCard({ rulings }: RulingsCardProps) {
  if (rulings.length === 0) return null;
  return (
    <Card className="p-4" role="region" aria-label="Quality gate rulings">
      <div className="mb-1.5 text-label font-medium">Quality gate rulings</div>
      {rulings.map((ruling) => {
        const { status, label } = stateOf(ruling);
        return (
          <CheckRow
            key={ruling.subtype}
            label={ruling.subtype}
            status={status}
            statusLabel={label}
            value={ruling.detail}
          />
        );
      })}
    </Card>
  );
}
