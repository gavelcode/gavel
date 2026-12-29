import type { Finding } from "./model";

export function findingPath(gavelspace: string, finding: Pick<Finding, "fingerprint" | "projectKey">): string {
  const base = `/gavelspaces/${encodeURIComponent(gavelspace)}/findings/${encodeURIComponent(finding.fingerprint)}`;
  return `${base}?project=${encodeURIComponent(finding.projectKey)}`;
}

export function sameFinding(a: Pick<Finding, "fingerprint" | "projectKey">, b: Pick<Finding, "fingerprint" | "projectKey">): boolean {
  return a.fingerprint === b.fingerprint && a.projectKey === b.projectKey;
}
