import { createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from "react";
import { ApiError, api, setUnauthorizedHandler } from "../api/client";

/**
 * checking:    asking the server whether a session cookie is still valid
 * in / out:    logged in / logged out
 * unreachable: the first check got no answer (server down, no network)
 */
export type AuthStatus = "checking" | "in" | "out" | "unreachable";

interface AuthContextValue {
  status: AuthStatus;
  /** Rejects with ApiError 401 ("invalid password") on a wrong password. */
  login(password: string): Promise<void>;
  /** Rejects, and keeps the session, when the server could not be reached. */
  logout(): Promise<void>;
  /** Repeats the session check after `unreachable`. */
  retry(): void;
}

const AuthContext = createContext<AuthContextValue | null>(null);

export function AuthProvider({ children }: { children: ReactNode }) {
  const [status, setStatus] = useState<AuthStatus>("checking");
  const [attempt, setAttempt] = useState(0);

  // The session cookie is HttpOnly, so the only way to know is to ask.
  useEffect(() => {
    const controller = new AbortController();
    api
      .me({ silent: true, signal: controller.signal })
      .then(() => setStatus("in"))
      .catch((err: unknown) => {
        if (controller.signal.aborted) return;
        setStatus(err instanceof ApiError && err.status === 401 ? "out" : "unreachable");
      });
    return () => controller.abort();
  }, [attempt]);

  // Any later 401 (expired or revoked session) drops back to the login screen.
  useEffect(() => {
    setUnauthorizedHandler(() => setStatus("out"));
    return () => setUnauthorizedHandler(null);
  }, []);

  const login = useCallback(async (password: string) => {
    await api.login(password);
    setStatus("in");
  }, []);

  const logout = useCallback(async () => {
    try {
      await api.logout();
    } catch (err) {
      // 401 means the session was already gone, which is the goal anyway.
      if (!(err instanceof ApiError && err.status === 401)) throw err;
    }
    setStatus("out");
  }, []);

  const retry = useCallback(() => {
    setStatus("checking");
    setAttempt((n) => n + 1);
  }, []);

  const value = useMemo(() => ({ status, login, logout, retry }), [status, login, logout, retry]);
  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}

export function useAuth(): AuthContextValue {
  const ctx = useContext(AuthContext);
  if (!ctx) throw new Error("useAuth must be used inside <AuthProvider>");
  return ctx;
}
