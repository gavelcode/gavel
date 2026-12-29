import type { ProjectRef } from "./model";

const NAMES_SHOWN = 3;

export function failingProjects(projects: ProjectRef[]): ProjectRef[] {
  return projects.filter((p) => p.latestVerdict === "fail");
}

function withoutVerdict(projects: ProjectRef[]): ProjectRef[] {
  return projects.filter((p) => p.latestVerdict === "");
}

export function gavelspaceVerdict(projects: ProjectRef[]): string {
  if (failingProjects(projects).length > 0) return "fail";
  if (projects.length === 0 || withoutVerdict(projects).length > 0) return "";
  return "pass";
}

export function passingWithoutGate(projects: ProjectRef[]): number {
  return projects.filter((p) => p.latestVerdict === "pass" && !p.judgedByGate).length;
}

export function pendingNote(projects: ProjectRef[]): string {
  const unjudged = withoutVerdict(projects);
  if (gavelspaceVerdict(projects) !== "" || unjudged.length === 0 || unjudged.length === projects.length) {
    return "";
  }
  const noun = unjudged.length === 1 ? "project" : "projects";
  const names = unjudged.slice(0, NAMES_SHOWN).map((p) => p.name).join(", ");
  const rest = unjudged.length - NAMES_SHOWN;
  const tail = rest > 0 ? ` and ${rest} more` : "";
  return `${unjudged.length} ${noun} without a verdict: ${names}${tail}`;
}
