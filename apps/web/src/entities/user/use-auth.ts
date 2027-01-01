import { createContext, useContext } from "react";
import type { User } from "./model";

export type SessionEnd = "expired" | "password-changed";

export interface AuthState {
  user: User | null;
  loading: boolean;
  endReason: SessionEnd | null;
  unreachable: boolean;
  retry: () => void;
  login: (email: string, password: string, organization?: string) => Promise<void>;
  logout: () => Promise<void>;
  sessionEnded: (reason?: SessionEnd) => void;
  refresh: () => Promise<void>;
}

export const AuthContext = createContext<AuthState>({
  user: null,
  loading: true,
  endReason: null,
  unreachable: false,
  retry: () => {},
  login: async () => {},
  logout: async () => {},
  sessionEnded: () => {},
  refresh: async () => {},
});

export function useAuth() {
  return useContext(AuthContext);
}
