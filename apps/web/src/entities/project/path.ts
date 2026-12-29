export function projectPath(key: string): string {
  return `/projects/${encodeURIComponent(key)}`;
}
