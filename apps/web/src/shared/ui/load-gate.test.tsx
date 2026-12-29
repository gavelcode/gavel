import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { ApiErrorResponse } from "@/shared/api/client";
import { LoadGate } from "./load-gate";

const base = { what: "tokens", loading: false, onRetry: () => {} };

describe("LoadGate", () => {
  it("says it is loading", () => {
    render(<LoadGate {...base} loading><p>content</p></LoadGate>);
    expect(screen.getByText("Loading...")).toBeInTheDocument();
    expect(screen.queryByText("content")).not.toBeInTheDocument();
  });

  it("says what failed, why, and retries", async () => {
    const onRetry = vi.fn();
    render(
      <LoadGate {...base} onRetry={onRetry} error={new ApiErrorResponse(500, "database is down")}>
        <p>content</p>
      </LoadGate>,
    );
    expect(screen.getByRole("alert")).toHaveTextContent("Could not load the tokens.");
    expect(screen.getByRole("alert")).toHaveTextContent("database is down");
    await userEvent.setup().click(screen.getByRole("button", { name: "Try again" }));
    expect(onRetry).toHaveBeenCalledTimes(1);
  });

  it("does not call a failure not found", () => {
    render(
      <LoadGate {...base} error={new ApiErrorResponse(500, "boom")} notFound={<p>gone</p>}>
        <p>content</p>
      </LoadGate>,
    );
    expect(screen.queryByText("gone")).not.toBeInTheDocument();
    expect(screen.getByRole("alert")).toBeInTheDocument();
  });

  it("says not found only for a 404", () => {
    render(
      <LoadGate {...base} error={new ApiErrorResponse(404, "no such thing")} notFound={<p>gone</p>}>
        <p>content</p>
      </LoadGate>,
    );
    expect(screen.getByText("gone")).toBeInTheDocument();
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
  });

  it("says there is none", () => {
    render(<LoadGate {...base} isEmpty empty="No tokens yet."><p>content</p></LoadGate>);
    expect(screen.getByText("No tokens yet.")).toBeInTheDocument();
    expect(screen.queryByText("content")).not.toBeInTheDocument();
  });

  it("shows what it has with a notice when the refresh failed", async () => {
    const onRetry = vi.fn();
    render(<LoadGate {...base} onRetry={onRetry} stale><p>content</p></LoadGate>);
    expect(screen.getByText("content")).toBeInTheDocument();
    expect(screen.getByRole("alert")).toHaveTextContent("could not be refreshed");
    await userEvent.setup().click(screen.getByRole("button", { name: "Try again" }));
    expect(onRetry).toHaveBeenCalledTimes(1);
  });

  it("shows the content when there is nothing to say", () => {
    render(<LoadGate {...base}><p>content</p></LoadGate>);
    expect(screen.getByText("content")).toBeInTheDocument();
  });
});
