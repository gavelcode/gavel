import { projectPath } from "@/entities/project/path";

export interface BackLink {
  to: string;
  label: string;
}

export function backLinkOf(openedFrom: string | undefined, projectKey: string | undefined): BackLink {
  const gavelspace = openedFrom?.match(/^\/gavelspaces\/([^/?#]+)/);
  if (openedFrom && gavelspace) {
    return { to: openedFrom, label: `Back to ${decodeURIComponent(gavelspace[1])}` };
  }
  if (projectKey) return { to: projectPath(projectKey), label: `Back to ${projectKey}` };
  return { to: "/gavelspaces", label: "Back to gavelspaces" };
}
