const STORAGE_KEY = "gavel.organization";

export function organizationOf(typed: string): string {
  return typed.trim().toLowerCase();
}

export function rememberedOrganization(): string {
  try {
    return localStorage.getItem(STORAGE_KEY) ?? "";
  } catch {
    return "";
  }
}

export function rememberOrganization(organization: string): void {
  try {
    if (organization === "") localStorage.removeItem(STORAGE_KEY);
    else localStorage.setItem(STORAGE_KEY, organization);
  } catch {
    return;
  }
}
