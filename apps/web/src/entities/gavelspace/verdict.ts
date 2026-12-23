import type { ProjectRef } from "./model";

export function failingProjects(projects: ProjectRef[]): ProjectRef[] {
  return projects.filter((p) => p.latestVerdict === "fail");
}

export function gavelspaceVerdict(projects: ProjectRef[]): string {
  if (failingProjects(projects).length > 0) return "fail";
  return projects.some((p) => p.latestVerdict !== "") ? "pass" : "";
}
