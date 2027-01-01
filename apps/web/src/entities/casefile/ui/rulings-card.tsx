import type { RulingView } from "../model";
import { Card } from "@/shared/ui/card";
import { CheckRow } from "@/shared/ui/check-row";
import { rulingStateView } from "@/shared/lib/ruling-state";
import { figuresOf, reasonOfRuling } from "../ruling-figures";

interface RulingsCardProps {
  rulings: RulingView[];
}

export function RulingsCard({ rulings }: RulingsCardProps) {
  if (rulings.length === 0) return null;
  return (
    <Card className="p-4" role="region" aria-label="Quality gate rulings">
      <div className="mb-1.5 text-label font-medium">Quality gate rulings</div>
      {rulings.map((ruling) => {
        const { status, label } = rulingStateView(ruling.state);
        return (
          <CheckRow
            key={ruling.subtype}
            label={ruling.subtype}
            status={status}
            statusLabel={label}
            value={reasonOfRuling(ruling)}
            figures={figuresOf(ruling)}
          />
        );
      })}
    </Card>
  );
}
