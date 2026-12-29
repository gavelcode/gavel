import { render, screen } from "@testing-library/react";
import { VerdictBadge } from "./verdict-badge";

describe("VerdictBadge says what a gate decided, and when none did", () => {
  it("a passed run that a gate judged is Passed", () => {
    render(<VerdictBadge outcome="pass" judgedByGate />);
    expect(screen.getByText("Passed")).toBeInTheDocument();
  });

  it("a passed run that no gate judged is No quality gate, never Passed", () => {
    render(<VerdictBadge outcome="pass" judgedByGate={false} />);
    expect(screen.getByText("No quality gate")).toBeInTheDocument();
    expect(screen.queryByText("Passed")).not.toBeInTheDocument();
  });

  it("a failed run stays Failed whether or not a gate judged it", () => {
    const { rerender } = render(<VerdictBadge outcome="fail" judgedByGate={false} />);
    expect(screen.getByText("Failed")).toBeInTheDocument();
    rerender(<VerdictBadge outcome="fail" judgedByGate />);
    expect(screen.getByText("Failed")).toBeInTheDocument();
  });

  it("a run with no verdict is Pending", () => {
    render(<VerdictBadge outcome="" judgedByGate={false} />);
    expect(screen.getByText("Pending")).toBeInTheDocument();
  });

  it("the no-gate badge is neutral, not green", () => {
    render(<VerdictBadge outcome="pass" judgedByGate={false} />);
    expect(screen.getByText("No quality gate").className).not.toContain("success");
  });

  it("a pass that a gate judged says how many other projects had no gate", () => {
    render(<VerdictBadge outcome="pass" judgedByGate withoutGate={2} />);
    expect(screen.getByText("Passed, 2 without a quality gate")).toBeInTheDocument();
  });

  it("says Passed alone when none lacked a gate", () => {
    render(<VerdictBadge outcome="pass" judgedByGate withoutGate={0} />);
    expect(screen.getByText("Passed")).toBeInTheDocument();
  });
});
