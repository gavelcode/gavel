export type RuleStatus = "pass" | "fail" | "warn";

export function rulingStateView(state: string): { status: RuleStatus; label: string } {
  switch (state) {
    case "failed":
      return { status: "fail", label: "Failed" };
    case "incomplete":
      return { status: "warn", label: "Incomplete" };
    case "not_evaluated":
      return { status: "warn", label: "Not evaluated" };
    case "passed":
      return { status: "pass", label: "Passed" };
    default:
      return { status: "warn", label: state === "" ? "Unknown" : state };
  }
}
