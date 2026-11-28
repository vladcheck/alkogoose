import { useMemo } from "react";
import { createClient } from "../../api/client";
import type { ApiClient } from "../../api/client";
import { getTestClient } from "../../auth/session";
import { loadTokens } from "../../auth/storage";

/** Test seam first, production client fallback (mirrors SessionProvider). */
export function usePrivateClient(): ApiClient {
  return useMemo<ApiClient>(() => {
    const injected = getTestClient();
    if (injected) return injected;
    return createClient({
      baseUrl: import.meta.env["VITE_API_BASE"] ?? "/v1",
      getAccess: () => loadTokens()?.access_token ?? null,
      getRefresh: () => loadTokens()?.refresh_token ?? null,
    });
  }, []);
}

export function errorMessage(e: unknown): string {
  return e instanceof Error ? e.message : "Неизвестная ошибка";
}
