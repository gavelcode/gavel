import type { UserRole } from "@/entities/user/model";

export interface Person {
  id: string;
  email: string;
  displayName: string;
  role: UserRole;
  isActive: boolean;
  pending: boolean;
  createdAt: string;
}

export const ROLES: readonly UserRole[] = ["viewer", "maintainer", "admin"];
