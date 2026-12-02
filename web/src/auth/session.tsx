import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useRef,
  useState,
} from "react";
import type { ReactNode } from "react";
import type { ApiClient } from "@/api/client";
import { createClient } from "@/api/client";
import {
  getMe,
  login as apiLogin,
  logout as apiLogout,
  register as apiRegister,
} from "@/api/endpoints";
import type { Cart, Profile, RegisterBody, User } from "@/api/types";
import { clearTokens, loadTokens, saveTokens } from "@/auth/storage";
export type SessionStatus = "loading" | "guest" | "user" | "admin";

export interface SessionValue {
  status: SessionStatus;
  user: User | null;
  profile: Profile | null;
  cart: Cart | null;
  login: (email: string, password: string) => Promise<void>;
  register: (input: RegisterBody) => Promise<void>;
  logout: () => Promise<void>;
  refreshMe: () => Promise<void>;
}

const SessionContext = createContext<SessionValue | null>(null);

let testClient: ApiClient | null = null;

/** Test seam: zones/MSW tests inject a client pointed at the mock server. */
export function setTestClient(client: ApiClient | null): void {
  testClient = client;
}

export function getTestClient(): ApiClient | null {
  return testClient;
}

function baseUrl(): string {
  return import.meta.env["VITE_API_BASE"] ?? "/v1";
}

export function SessionProvider({ children }: { children: ReactNode }): ReactNode {
  const [status, setStatus] = useState<SessionStatus>(() => (loadTokens() ? "loading" : "guest"));
  const [user, setUser] = useState<User | null>(null);
  const [profile, setProfile] = useState<Profile | null>(null);
  const [cart, setCart] = useState<Cart | null>(null);
  const mounted = useRef(true);

  useEffect(() => {
    mounted.current = true;
    return (): void => {
      mounted.current = false;
    };
  }, []);

  const client = useMemo<ApiClient>(
    () =>
      testClient ??
      createClient({
        baseUrl: baseUrl(),
        getAccess: () => loadTokens()?.access_token ?? null,
        getRefresh: () => loadTokens()?.refresh_token ?? null,
        onRefreshed: (t) => saveTokens(t),
        onUnauthorized: () => {
          clearTokens();
          if (mounted.current) {
            setUser(null);
            setProfile(null);
            setCart(null);
            setStatus("guest");
          }
        },
      }),
    [],
  );

  const applyMe = useCallback(async () => {
    const me = await getMe(client);
    if (!mounted.current) return;
    setUser(me.user);
    setProfile(me.profile);
    setCart(me.cart);
    setStatus(me.user.roles.includes("admin") ? "admin" : "user");
  }, [client]);

  const refreshMe = useCallback(async () => {
    await applyMe();
  }, [applyMe]);

  useEffect(() => {
    if (!loadTokens()) {
      return;
    }
    applyMe().catch(() => {
      if (mounted.current) setStatus("guest");
    });
  }, [applyMe]);

  const login = useCallback(
    async (email: string, password: string) => {
      const tokens = await apiLogin(client, { email, password });
      saveTokens({
        access_token: tokens.access_token,
        refresh_token: tokens.refresh_token,
      });
      await applyMe();
    },
    [applyMe, client],
  );

  const register = useCallback(
    async (input: RegisterBody) => {
      const tokens = await apiRegister(client, input);
      saveTokens({
        access_token: tokens.access_token,
        refresh_token: tokens.refresh_token,
      });
      await applyMe();
    },
    [applyMe, client],
  );

  const logout = useCallback(async () => {
    const tokens = loadTokens();
    if (tokens) {
      try {
        await apiLogout(client, { refresh_token: tokens.refresh_token });
      } catch {
        // ignore logout errors
      }
    }
    clearTokens();
    if (mounted.current) {
      setUser(null);
      setProfile(null);
      setCart(null);
      setStatus("guest");
    }
  }, [client]);

  const value = useMemo<SessionValue>(
    () => ({ status, user, profile, cart, login, register, logout, refreshMe }),
    [status, user, profile, cart, login, register, logout, refreshMe],
  );

  return <SessionContext.Provider value={value}>{children}</SessionContext.Provider>;
}

export function useSession(): SessionValue {
  const ctx = useContext(SessionContext);
  if (!ctx) throw new Error("useSession must be used within SessionProvider");
  return ctx;
}
