import type { ProjectSummary } from "./model";

export function findingsTextOf(project: Pick<ProjectSummary, "latestVerdict" | "totalFindings">): string {
  if (project.latestVerdict === "") return "Not analysed yet";
  if (project.totalFindings === null) return "Findings not measured";
  return `${project.totalFindings} findings`;
}
