import { exactPercentText } from "@/shared/lib/percent";
import type { QualityGateRuleView } from "./model";

function limitsOf(rule: QualityGateRuleView): string | null {
  const strategy: Partial<QualityGateRuleView["strategy"]> = rule.strategy ?? {};
  switch (rule.strategyType) {
    case "count_by_severity": {
      const limits = strategy.count_by_severity;
      return limits ? `at most ${limits.max_error} errors, ${limits.max_warning} warnings and ${limits.max_note} notes` : null;
    }
    case "zero_tolerance":
      return "at most 0 findings";
    case "min_percentage": {
      const limit = strategy.min_percentage;
      return limit ? `at least ${exactPercentText(limit.min)}` : null;
    }
    case "forbidden_list": {
      const limit = strategy.forbidden_list;
      return limit ? `none of ${limit.forbidden.join(", ")}` : null;
    }
    case "max_violations": {
      const limit = strategy.max_violations;
      return limit ? `at most ${limit.max} violations` : null;
    }
    case "min_new_code_coverage": {
      const limit = strategy.min_new_code_coverage;
      return limit ? `at least ${exactPercentText(limit.min)} on new code` : null;
    }
    default:
      return null;
  }
}

export function describeRule(rule: QualityGateRuleView): string {
  const limits = limitsOf(rule);
  if (limits === null) return `${rule.strategyType} (its limits are not shown here)`;
  const comparisons: string[] = [];
  if (rule.minResolved !== undefined) comparisons.push(`at least ${rule.minResolved} resolved`);
  if (rule.minDelta !== undefined) comparisons.push(`a change of at least ${exactPercentText(rule.minDelta)}`);
  return [limits, ...comparisons].join(", and ");
}
