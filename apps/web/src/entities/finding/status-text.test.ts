import { findingStatusText } from "./status-text";

describe("findingStatusText", () => {
  it("separates the words of a status with a space", () => {
    expect(findingStatusText("not_compared")).toBe("not compared");
  });

  it("leaves a status of one word as it is", () => {
    expect(findingStatusText("new")).toBe("new");
    expect(findingStatusText("existing")).toBe("existing");
    expect(findingStatusText("resolved")).toBe("resolved");
  });
});
