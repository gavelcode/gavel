import { FINDINGS_NOT_MEASURED } from "@/entities/casefile/unseen";
import type { ProjectSummary } from "./model";

const NAMES_SHOWN = 3;

type Figured = Pick<ProjectSummary, "name" | "latestVerdict" | "totalFindings">;

export function findingsTextOf(project: Pick<ProjectSummary, "latestVerdict" | "totalFindings">): string {
  if (project.latestVerdict === "") return "Not analysed yet";
  if (project.totalFindings === null) return FINDINGS_NOT_MEASURED;
  return `${project.totalFindings} findings`;
}

export interface FindingsFigure {
  total: number | null;
  notMeasured: string[];
  notAnalysed: string[];
}

export function findingsFigureOf(projects: Figured[]): FindingsFigure {
  const notAnalysed = projects.filter((project) => project.latestVerdict === "");
  const analysed = projects.filter((project) => project.latestVerdict !== "");
  const measured = analysed.filter((project) => project.totalFindings !== null);
  return {
    total: measured.length === 0 ? null : measured.reduce((sum, project) => sum + (project.totalFindings ?? 0), 0),
    notMeasured: namesOf(analysed.filter((project) => project.totalFindings === null)),
    notAnalysed: namesOf(notAnalysed),
  };
}

function namesOf(projects: Figured[]): string[] {
  return projects.map((project) => project.name).sort();
}

function namedWhat(names: string[], what: string): string {
  const noun = names.length === 1 ? "project" : "projects";
  const shown = names.slice(0, NAMES_SHOWN).join(", ");
  const rest = names.length - NAMES_SHOWN;
  return `${names.length} ${noun} ${what}: ${shown}${rest > 0 ? ` and ${rest} more` : ""}`;
}

export function unseenNotesOf(figure: FindingsFigure): { notMeasured: string | null; notAnalysed: string | null } {
  return {
    notMeasured: figure.notMeasured.length === 0 ? null : namedWhat(figure.notMeasured, "not measured"),
    notAnalysed: figure.notAnalysed.length === 0 ? null : namedWhat(figure.notAnalysed, "not analysed yet"),
  };
}

export function findingsCountText(count: number): string {
  return `${count} ${count === 1 ? "finding" : "findings"}`;
}
