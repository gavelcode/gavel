import { createContext, useContext } from "react";
import type { User } from "./model";

export interface AuthState {
  user: User | null;
  loading: boolean;
  login: (email: string, password: string) => Promise<void>;
  logout: () => Promise<void>;
  sessionEnded: () => void;
}

export const AuthContext = createContext<AuthState>({
  user: null,
  loading: true,
  login: async () => {},
  logout: async () => {},
  sessionEnded: () => {},
});

export function useAuth() {
  return useContext(AuthContext);
}
