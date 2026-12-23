import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { LoadError } from "./load-error";

describe("LoadError", () => {
  it("says what could not be loaded and retries on click", async () => {
    const onRetry = vi.fn();
    render(<LoadError what="case files" onRetry={onRetry} />);
    expect(screen.getByRole("alert")).toHaveTextContent("Could not load the case files.");
    await userEvent.setup().click(screen.getByRole("button", { name: "Try again" }));
    expect(onRetry).toHaveBeenCalledTimes(1);
  });
});
