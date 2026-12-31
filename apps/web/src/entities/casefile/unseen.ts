import type { CaseFile, RulingView, RunScope } from "./model";

export const NOT_KNOWN_SCOPE = "Not known what it looked at";
export const NOT_FINISHED = "Not finished: it is still receiving evidence and has no verdict yet.";
export const INCOMPLETE_WARNING = "It analysed only part of the project: what is missing in it may be not seen, not fixed.";
export const NOT_MEASURED_WORDS = "not measured";
export const FINDINGS_NOT_MEASURED = "Findings not measured";


export function isFinished(run: Pick<CaseFile, "verdictOutcome">): boolean {
  return run.verdictOutcome === "pass" || run.verdictOutcome === "fail";
}

export function whyNoFindingsIn(which: string, run: Pick<CaseFile, "verdictOutcome">): string {
  return isFinished(run) ? `Nobody looked for findings in the ${which} run` : `The ${which} run has not sent its findings yet`;
}

export function lookedForFindings(run: Pick<CaseFile, "totalFindings">): boolean {
  return run.totalFindings !== null;
}

function toolFailed(ruling: RulingView): boolean {
  return ruling.state === "incomplete" || (ruling.subtype === "tool_execution" && ruling.state === "failed");
}

export function isIncomplete(run: Pick<CaseFile, "incomplete"> & { rulings?: RulingView[] }): boolean {
  return run.incomplete || (run.rulings ?? []).some(toolFailed);
}

export function incompleteReasons(run: { rulings?: RulingView[] }): string[] {
  return (run.rulings ?? []).filter(toolFailed).map((ruling) => ruling.detail).filter((detail) => detail !== "");
}

export function sameScope(a: RunScope | null, b: RunScope | null): boolean {
  if (a === null || b === null) return a === b;
  if (a.pattern !== b.pattern) return false;
  const left = [...a.excludes].sort();
  const right = [...b.excludes].sort();
  return left.length === right.length && left.every((exclude, index) => exclude === right[index]);
}
