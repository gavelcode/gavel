import { exactPercentText, percentText } from "@/shared/lib/percent";
import type { RulingCondition, RulingView } from "./model";

const OPERATOR_WORDS: Record<RulingCondition["operator"], string> = {
  at_most: "at most",
  at_least: "at least",
};

const NOT_EVALUATED_REASON = "this run did not collect what the rule needs";
const INCOMPLETE_REASON = "passed without a comparison or an analysis that it needed";

function figureOf(subtype: string, condition: RulingCondition): string {
  const operator = OPERATOR_WORDS[condition.operator];
  if (condition.unit === "count") return `${condition.measured} ${condition.name}, ${operator} ${condition.limit}`;
  const measured = `${percentText(condition.measured)}%`;
  const names = condition.name === subtype.replaceAll("_", " ") ? measured : `${condition.name} ${measured}`;
  return `${names}, ${operator} ${exactPercentText(condition.limit)}`;
}

export function figuresOf(ruling: RulingView): string[] {
  return (ruling.conditions ?? []).map((condition) => figureOf(ruling.subtype, condition));
}

export function reasonOfRuling(ruling: RulingView): string {
  if (ruling.detail !== "") return ruling.detail;
  if (ruling.state === "not_evaluated") return NOT_EVALUATED_REASON;
  if (ruling.state === "incomplete") return INCOMPLETE_REASON;
  return "";
}
