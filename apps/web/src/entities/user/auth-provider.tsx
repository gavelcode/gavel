import { useState, useEffect, useCallback, useRef, type ReactNode } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { ApiErrorResponse, setUnauthorizedHandler } from "@/shared/api/client";
import type { User } from "./model";
import { AuthContext, type SessionEnd } from "./use-auth";
import * as userApi from "./api";

export function AuthProvider({ children }: { children: ReactNode }) {
  const queryClient = useQueryClient();
  const [user, setUserState] = useState<User | null>(null);
  const [loading, setLoading] = useState(true);
  const [endReason, setEndReason] = useState<SessionEnd | null>(null);
  const [unreachable, setUnreachable] = useState(false);
  const current = useRef<User | null>(null);

  const setUser = useCallback(
    (next: User | null) => {
      if (current.current?.id !== next?.id) queryClient.clear();
      current.current = next;
      setUserState(next);
    },
    [queryClient],
  );

  const load = useCallback(() => {
    userApi
      .me()
      .then(setUser)
      .catch((e: unknown) => {
        if (e instanceof ApiErrorResponse && e.status === 401) setUser(null);
        else setUnreachable(true);
      })
      .finally(() => setLoading(false));
  }, [setUser]);

  useEffect(() => {
    load();
  }, [load]);

  const retry = useCallback(() => {
    setLoading(true);
    setUnreachable(false);
    load();
  }, [load]);

  const endSession = useCallback(
    (reason: SessionEnd | null) => {
      queryClient.clear();
      current.current = null;
      setUserState(null);
      setEndReason(reason);
    },
    [queryClient],
  );

  useEffect(() => {
    setUnauthorizedHandler(() => {
      if (current.current) endSession("expired");
    });
    return () => setUnauthorizedHandler(null);
  }, [endSession]);

  const login = useCallback(
    async (email: string, password: string, organization = "") => {
      const loggedIn = await userApi.login(email, password, organization);
      setEndReason(null);
      setUser(loggedIn);
    },
    [setUser],
  );

  const logout = useCallback(async () => {
    try {
      await userApi.logout();
    } catch (e) {
      if (!(e instanceof ApiErrorResponse && e.status === 401)) throw e;
    }
    endSession(null);
  }, [endSession]);

  const sessionEnded = useCallback(
    (reason: SessionEnd = "expired") => endSession(reason),
    [endSession],
  );

  const refresh = useCallback(async () => {
    try {
      setUser(await userApi.me());
    } catch (e) {
      if (e instanceof ApiErrorResponse && e.status === 401) endSession("expired");
    }
  }, [setUser, endSession]);

  return (
    <AuthContext
      value={{ user, loading, endReason, unreachable, retry, login, logout, sessionEnded, refresh }}
    >
      {children}
    </AuthContext>
  );
}
