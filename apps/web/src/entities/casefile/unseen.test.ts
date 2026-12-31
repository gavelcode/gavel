import { incompleteReasons, isFinished, isIncomplete, lookedForFindings, sameScope, whyNoFindingsIn } from "./unseen";
import type { RulingView } from "./model";

const ruling = (over: Partial<RulingView>): RulingView => ({ subtype: "coverage", passed: true, detail: "", state: "passed", ...over });

describe("isFinished", () => {
  it("is true only for a run with a verdict", () => {
    expect(isFinished({ verdictOutcome: "pass" })).toBe(true);
    expect(isFinished({ verdictOutcome: "fail" })).toBe(true);
    expect(isFinished({ verdictOutcome: "" })).toBe(false);
    expect(isFinished({ verdictOutcome: "pending" })).toBe(false);
  });
});

describe("lookedForFindings", () => {
  it("tells a run with none from a run that did not look", () => {
    expect(lookedForFindings({ totalFindings: 0 })).toBe(true);
    expect(lookedForFindings({ totalFindings: null })).toBe(false);
  });
});

describe("isIncomplete", () => {
  it("is true when the run says so", () => {
    expect(isIncomplete({ incomplete: true, rulings: [] })).toBe(true);
  });

  it("is true when a ruling says it passed without a comparison it needed", () => {
    expect(isIncomplete({ incomplete: false, rulings: [ruling({ state: "incomplete" })] })).toBe(true);
  });

  it("is true when a tool failed", () => {
    expect(isIncomplete({ incomplete: false, rulings: [ruling({ subtype: "tool_execution", passed: false, state: "failed" })] })).toBe(true);
  });

  it("is false for a run whose other rules failed", () => {
    expect(isIncomplete({ incomplete: false, rulings: [ruling({ passed: false, state: "failed" })] })).toBe(false);
    expect(isIncomplete({ incomplete: false })).toBe(false);
  });
});

describe("incompleteReasons", () => {
  it("gives the detail of the rulings that say a tool failed", () => {
    const rulings = [
      ruling({ subtype: "tool_execution", state: "failed", detail: "semgrep: out of memory" }),
      ruling({ state: "passed", detail: "90% coverage" }),
    ];
    expect(incompleteReasons({ rulings })).toEqual(["semgrep: out of memory"]);
  });
});

describe("sameScope", () => {
  const wide = { pattern: "//app/...", excludes: [] };

  it("is the same when pattern and excludes are the same, whatever their order", () => {
    expect(sameScope({ pattern: "//a/...", excludes: ["x", "y"] }, { pattern: "//a/...", excludes: ["y", "x"] })).toBe(true);
  });

  it("differs when the pattern or the excludes differ", () => {
    expect(sameScope(wide, { pattern: "//app/api/...", excludes: [] })).toBe(false);
    expect(sameScope(wide, { ...wide, excludes: ["//app/gen/..."] })).toBe(false);
  });

  it("treats two runs without scope as the same and one without as different from one with", () => {
    expect(sameScope(null, null)).toBe(true);
    expect(sameScope(null, wide)).toBe(false);
    expect(sameScope(wide, null)).toBe(false);
  });
});

describe("whyNoFindingsIn", () => {
  it("tells a run where nobody looked from one that has not sent its findings yet", () => {
    expect(whyNoFindingsIn("base", { verdictOutcome: "pass" })).toBe("Nobody looked for findings in the base run");
    expect(whyNoFindingsIn("compare", { verdictOutcome: "" })).toBe("The compare run has not sent its findings yet");
  });
});
