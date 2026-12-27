import { rulingStateView } from "./ruling-state";

describe("rulingStateView", () => {
  it.each([
    ["passed", "pass", "Passed"],
    ["failed", "fail", "Failed"],
    ["incomplete", "warn", "Incomplete"],
    ["not_evaluated", "warn", "Not evaluated"],
  ])("names %s", (state, status, label) => {
    expect(rulingStateView(state)).toEqual({ status, label });
  });

  it("does not call Passed what it does not know: it warns with the text it came with", () => {
    expect(rulingStateView("skipped")).toEqual({ status: "warn", label: "skipped" });
    expect(rulingStateView("")).toEqual({ status: "warn", label: "Unknown" });
  });
});
