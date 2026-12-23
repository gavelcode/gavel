import { conditionValue } from "./format";

describe("conditionValue", () => {
  it("prints value, operator and threshold", () => {
    expect(
      conditionValue({ value: "88.0%", operator: ">=", threshold: "90.0%" }),
    ).toBe("88.0% >= 90.0%");
  });

  it("prints only the value when the condition has no operator", () => {
    expect(
      conditionValue({
        value: "coverage was not measured: no tests found",
        operator: "",
        threshold: "",
      }),
    ).toBe("coverage was not measured: no tests found");
  });

  it("prints nothing for a condition without numbers or detail", () => {
    expect(conditionValue({ value: "", operator: "", threshold: "" })).toBe("");
  });
});
