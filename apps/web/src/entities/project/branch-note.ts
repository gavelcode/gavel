export function branchNoteOf(defaultBranch: string, analysedBranch: string | null): string | null {
  if (analysedBranch === null) return null;
  return `from ${analysedBranch}: ${defaultBranch} has no run yet`;
}
