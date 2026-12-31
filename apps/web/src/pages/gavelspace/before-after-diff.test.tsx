import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { BeforeAfterDiff } from "./before-after-diff";

describe("BeforeAfterDiff", () => {
  it("says not measured when nobody looked for findings in the last run", () => {
    render(<BeforeAfterDiff before={3} after={null} />);

    expect(screen.getByTestId("overview-before-after-diff")).toHaveTextContent("after: not measured");
  });
});
