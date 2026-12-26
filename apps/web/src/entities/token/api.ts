import { request } from "@/shared/api/client";
import { listAll, listResource, type ListOptions } from "@/shared/api/pagination";
import { v1Path, type PaginatedResponse } from "@/shared/api/types";
import type { Token, CreateTokenResult } from "./model";
import { type TokenDTO, type CreateTokenDTO, toToken, toCreateTokenResult } from "./mappers";

export async function listTokens(options: ListOptions = {}): Promise<PaginatedResponse<Token>> {
  return listResource<TokenDTO, Token>({ subpath: "/me/tokens" }, toToken, options);
}

export async function createToken(
  name: string,
  scopes: string[],
  expiresInDays?: number,
): Promise<CreateTokenResult> {
  const dto = await request<CreateTokenDTO>(v1Path("/me/tokens"), {
    method: "POST",
    body: JSON.stringify({
      name,
      scopes,
      expires_in_days: expiresInDays,
    }),
  });
  return toCreateTokenResult(dto);
}

export async function deleteToken(id: string): Promise<void> {
  await request<void>(v1Path(`/me/tokens/${id}`), { method: "DELETE" });
}

export async function countWorkingTokens(): Promise<number> {
  const tokens = await listAll((cursor) => listTokens({ cursor }));
  return tokens.filter((token) => !token.isRevoked && !token.isExpired).length;
}
