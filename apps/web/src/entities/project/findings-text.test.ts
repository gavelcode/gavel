import { findingsCountText, findingsFigureOf, findingsTextOf, unseenNotesOf } from "./findings-text";

const project = (name: string, latestVerdict: string, totalFindings: number | null) => ({ name, latestVerdict, totalFindings });

describe("findingsFigureOf", () => {
  it("adds only the projects whose last run looked for findings and names the others", () => {
    const figure = findingsFigureOf([
      project("pay", "pass", 10),
      project("auth", "fail", null),
      project("ledger", "pass", 2),
      project("new", "", 0),
    ]);
    expect(figure).toEqual({ total: 12, notMeasured: ["auth"], notAnalysed: ["new"] });
  });

  it("has no total when no project was measured, not 0", () => {
    expect(findingsFigureOf([project("auth", "fail", null), project("new", "", 0)]).total).toBeNull();
    expect(findingsFigureOf([]).total).toBeNull();
  });

  it("keeps a measured 0 as 0", () => {
    expect(findingsFigureOf([project("pay", "pass", 0)]).total).toBe(0);
  });
});

describe("unseenNotesOf", () => {
  it("says nothing when everything was measured", () => {
    expect(unseenNotesOf({ total: 3, notMeasured: [], notAnalysed: [] })).toEqual({ notMeasured: null, notAnalysed: null });
  });

  it("names the projects that fit and counts the rest", () => {
    const notes = unseenNotesOf({ total: 1, notMeasured: ["a", "b", "c", "d"], notAnalysed: ["z"] });
    expect(notes.notMeasured).toBe("4 projects not measured: a, b, c and 1 more");
    expect(notes.notAnalysed).toBe("1 project not analysed yet: z");
  });
});

describe("findingsTextOf and findingsCountText", () => {
  it("keeps its words", () => {
    expect(findingsTextOf({ latestVerdict: "", totalFindings: 0 })).toBe("Not analysed yet");
    expect(findingsTextOf({ latestVerdict: "pass", totalFindings: null })).toBe("Findings not measured");
    expect(findingsTextOf({ latestVerdict: "pass", totalFindings: 4 })).toBe("4 findings");
    expect(findingsCountText(1)).toBe("1 finding");
  });
});
