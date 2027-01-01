import { describeRule } from "./gate-rule-words";
import type { QualityGateRuleView } from "./model";

const rule = (over: Partial<QualityGateRuleView>): QualityGateRuleView => ({
  subtype: "code_quality",
  strategyType: "count_by_severity",
  strategy: { type: "count_by_severity" },
  ...over,
});

describe("describeRule", () => {
  it("says the three limits of count_by_severity, 0 included", () => {
    const words = describeRule(rule({ strategy: { type: "count_by_severity", count_by_severity: { max_error: 0, max_warning: 5, max_note: 10 } } }));
    expect(words).toBe("at most 0 errors, 5 warnings and 10 notes");
  });

  it("says zero_tolerance as at most 0 findings", () => {
    expect(describeRule(rule({ strategyType: "zero_tolerance", strategy: { type: "zero_tolerance" } }))).toBe("at most 0 findings");
  });

  it("shows a percentage exactly and 0 as 0", () => {
    const strategy = (min: number) => ({ type: "min_percentage" as const, min_percentage: { min } });
    expect(describeRule(rule({ strategyType: "min_percentage", strategy: strategy(80.5) }))).toBe("at least 80.5%");
    expect(describeRule(rule({ strategyType: "min_percentage", strategy: strategy(80) }))).toBe("at least 80%");
    expect(describeRule(rule({ strategyType: "min_percentage", strategy: strategy(0) }))).toBe("at least 0%");
  });

  it("says forbidden_list, max_violations and min_new_code_coverage", () => {
    expect(describeRule(rule({ strategyType: "forbidden_list", strategy: { type: "forbidden_list", forbidden_list: { forbidden: ["GPL-3.0", "AGPL-3.0"] } } }))).toBe("none of GPL-3.0, AGPL-3.0");
    expect(describeRule(rule({ strategyType: "max_violations", strategy: { type: "max_violations", max_violations: { max: 0 } } }))).toBe("at most 0 violations");
    expect(describeRule(rule({ strategyType: "min_new_code_coverage", strategy: { type: "min_new_code_coverage", min_new_code_coverage: { min: 75 } } }))).toBe("at least 75% on new code");
  });

  it("adds the two comparisons, 0 included", () => {
    const strategy = { type: "zero_tolerance" as const };
    expect(describeRule(rule({ strategyType: "zero_tolerance", strategy, minResolved: 0 }))).toBe("at most 0 findings, and at least 0 resolved");
    expect(describeRule(rule({ subtype: "coverage", strategyType: "min_percentage", strategy: { type: "min_percentage", min_percentage: { min: 80 } }, minDelta: 0 }))).toBe("at least 80%, and a change of at least 0%");
    expect(describeRule(rule({ subtype: "coverage", strategyType: "min_percentage", strategy: { type: "min_percentage", min_percentage: { min: 80 } }, minDelta: -1.5 }))).toBe("at least 80%, and a change of at least -1.5%");
  });

  it("names a strategy it does not know and says that its limits are not shown", () => {
    expect(describeRule(rule({ strategyType: "tomorrow", strategy: { type: "tomorrow" as never } }))).toBe("tomorrow (its limits are not shown here)");
  });

  it("names a known strategy whose limits did not come", () => {
    expect(describeRule(rule({ strategyType: "min_percentage", strategy: { type: "min_percentage" } }))).toBe("min_percentage (its limits are not shown here)");
  });

  it("does not break on a rule that came without its strategy", () => {
    const bare = { subtype: "coverage", strategyType: "min_percentage" } as unknown as QualityGateRuleView;
    expect(describeRule(bare)).toBe("min_percentage (its limits are not shown here)");
  });
});
