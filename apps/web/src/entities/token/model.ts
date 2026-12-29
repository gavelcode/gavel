export interface Token {
  id: string;
  name: string;
  prefix: string;
  scopes: string[];
  createdAt: string;
  lastUsedAt?: string;
  expiresAt?: string;
  isRevoked: boolean;
  isExpired: boolean;
}

export interface CreateTokenResult {
  id: string;
  name: string;
  scopes: string[];
  token: string;
  prefix: string;
}

export type TokenState = "working" | "revoked" | "expired";

export function tokenState(token: Pick<Token, "isRevoked" | "isExpired">): TokenState {
  if (token.isRevoked) return "revoked";
  if (token.isExpired) return "expired";
  return "working";
}
