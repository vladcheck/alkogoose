import { useMemo } from "react";
import { createClient } from "@/api/client";
import type { ApiClient } from "@/api/client";
import { friendlyError } from "@/api/errors";
import { getTestClient } from "@/auth/session";
import { loadTokens, saveTokens } from "@/auth/storage";

/** Test seam first, production client fallback (mirrors SessionProvider). */
export function usePrivateClient(): ApiClient {
  return useMemo<ApiClient>(() => {
    const injected = getTestClient();
    if (injected) return injected;
    return createClient({
      baseUrl: import.meta.env["VITE_API_BASE"] ?? "/v1",
      getAccess: () => loadTokens()?.access_token ?? null,
      getRefresh: () => loadTokens()?.refresh_token ?? null,
      onRefreshed: (t) => saveTokens(t),
    });
  }, []);
}

/** Never surface raw server/DB text: unknown failures map to a generic message. */
export function errorMessage(e: unknown): string {
  return friendlyError(e);
}
