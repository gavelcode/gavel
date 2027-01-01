import { figuresOf, reasonOfRuling } from "./ruling-figures";
import type { RulingView } from "./model";

const ruling = (over: Partial<RulingView>): RulingView => ({ subtype: "coverage", passed: true, detail: "", state: "passed", ...over });
const condition = (over: Record<string, unknown>) => ({ name: "coverage", operator: "at_least" as const, measured: 81.2, limit: 80, unit: "percent" as const, passed: true, ...over });

describe("figuresOf", () => {
  it("says a percentage rounded down and its limit exactly", () => {
    expect(figuresOf(ruling({ conditions: [condition({})] }))).toEqual(["81.2%, at least 80%"]);
    expect(figuresOf(ruling({ conditions: [condition({ measured: 79.96, passed: false })] }))).toEqual(["79.9%, at least 80%"]);
    expect(figuresOf(ruling({ conditions: [condition({ limit: 80.5 })] }))).toEqual(["81.2%, at least 80.5%"]);
  });

  it("says a count with its name, 0 included", () => {
    const errors = condition({ name: "errors", operator: "at_most", measured: 0, limit: 0, unit: "count" });
    expect(figuresOf(ruling({ subtype: "code_quality", conditions: [errors] }))).toEqual(["0 errors, at most 0"]);
  });

  it("names what a percentage measures when it is not the rule itself", () => {
    const change = condition({ name: "coverage change", measured: -1.5, limit: 0, passed: false });
    expect(figuresOf(ruling({ conditions: [change] }))).toEqual(["coverage change -1.5%, at least 0%"]);
    const fresh = condition({ name: "new code coverage", measured: 74.9, limit: 75 });
    expect(figuresOf(ruling({ subtype: "new_code_coverage", conditions: [fresh] }))).toEqual(["74.9%, at least 75%"]);
  });

  it("gives no figure to a ruling stored without them", () => {
    expect(figuresOf(ruling({}))).toEqual([]);
    expect(figuresOf(ruling({ conditions: [] }))).toEqual([]);
  });
});

describe("reasonOfRuling", () => {
  it("says the reason of a rule that was not evaluated, with the one that came", () => {
    expect(reasonOfRuling(ruling({ state: "not_evaluated" }))).toBe("this run did not collect what the rule needs");
    expect(reasonOfRuling(ruling({ state: "not_evaluated", detail: "no tests were run" }))).toBe("no tests were run");
  });

  it("says the reason of a rule left incomplete", () => {
    expect(reasonOfRuling(ruling({ state: "incomplete" }))).toBe("passed without a comparison or an analysis that it needed");
    expect(reasonOfRuling(ruling({ state: "incomplete", detail: "semgrep: timed out" }))).toBe("semgrep: timed out");
  });

  it("keeps the detail of any other rule", () => {
    expect(reasonOfRuling(ruling({ state: "failed", detail: "79.9% coverage (min 80.0%)" }))).toBe("79.9% coverage (min 80.0%)");
    expect(reasonOfRuling(ruling({}))).toBe("");
  });
});
