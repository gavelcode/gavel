import type { components } from "@/shared/api/v1.gen";
import type { Person } from "./model";

export type PersonDTO = components["schemas"]["UserSummary"];

export function toPerson(dto: PersonDTO): Person {
  return {
    id: dto.id,
    email: dto.email,
    displayName: dto.display_name,
    role: dto.role,
    isActive: dto.is_active,
    pending: dto.pending,
    createdAt: dto.created_at,
  };
}
