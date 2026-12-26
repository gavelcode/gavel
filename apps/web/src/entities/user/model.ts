export type UserRole = "viewer" | "maintainer" | "admin";

export interface User {
  id: string;
  email: string;
  displayName: string;
  role: UserRole;
  mustChangePassword: boolean;
  permissions: string[];
}

export function mayDo(user: User | null, permission: string): boolean {
  return user?.permissions.includes(permission) ?? false;
}
