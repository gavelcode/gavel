export function placeOf(filePath: string, line: number): string {
  return line > 0 ? `${filePath}:${line}` : filePath;
}

export function placeWithLineOf(filePath: string, line: number): string {
  return line > 0 ? `${filePath} · line ${line}` : filePath;
}
