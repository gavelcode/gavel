import { request } from "@/shared/api/client";
import { listAll, listResource, type ListOptions } from "@/shared/api/pagination";
import { v1Path, type PaginatedResponse } from "@/shared/api/types";
import type { Person } from "./model";
import { toToken, type TokenDTO } from "@/entities/token/mappers";
import { type PersonDTO, toPerson } from "./mappers";

export async function listPeople(text: string, options: ListOptions = {}): Promise<PaginatedResponse<Person>> {
  return listResource<PersonDTO, Person>({ subpath: "/admin/users", extraQuery: { q: text } }, toPerson, options);
}

async function change(id: string, body: { role?: string; is_active?: boolean }): Promise<Person> {
  const dto = await request<PersonDTO>(v1Path(`/admin/users/${id}`), {
    method: "PATCH",
    body: JSON.stringify(body),
  });
  return toPerson(dto);
}

export function changeRole(id: string, role: string): Promise<Person> {
  return change(id, { role });
}

export function setActive(id: string, isActive: boolean): Promise<Person> {
  return change(id, { is_active: isActive });
}

export async function giveTemporaryPassword(id: string, password: string): Promise<void> {
  await request<void>(v1Path(`/admin/users/${id}/password`), {
    method: "POST",
    body: JSON.stringify({ password }),
  });
}

export async function revokeTokens(id: string): Promise<number> {
  const body = await request<{ revoked: number }>(v1Path(`/admin/users/${id}/tokens`), {
    method: "DELETE",
  });
  return body.revoked;
}

export async function countWorkingTokens(id: string): Promise<number> {
  const tokens = await listAll((cursor) =>
    listResource<TokenDTO, ReturnType<typeof toToken>>({ subpath: `/admin/users/${id}/tokens` }, toToken, { cursor }),
  );
  return tokens.filter((token) => !token.isRevoked && !token.isExpired).length;
}
