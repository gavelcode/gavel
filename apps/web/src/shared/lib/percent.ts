const guard = 1e-9;

export function floorToTenth(value: number): number {
  return Math.floor(value * 10 + guard) / 10;
}

export function percentText(value: number): string {
  return floorToTenth(value).toFixed(1);
}

export function exactPercentText(value: number): string {
  return `${value}%`;
}
