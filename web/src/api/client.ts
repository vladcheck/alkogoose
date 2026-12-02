import { isRecord } from "@/api/guards";
import type { ApiError as ApiErrorType, RefreshTokens } from "@/api/types";

export type HttpMethod = "GET" | "POST" | "PUT" | "PATCH" | "DELETE";

export interface RequestOptions {
  body?: unknown;
  query?: Record<string, string | number | boolean | undefined>;
  signal?: AbortSignal;
  /** Raw binary body (e.g. upload bytes); when set, `body` is ignored. */
  raw?: BodyInit;
  /** Content-Type for `raw`; unset leaves fetch inference (Blob) in place. */
  contentType?: string;
}

export interface ClientOptions {
  baseUrl: string;
  getAccess: () => string | null;
  getRefresh?: () => string | null;
  onUnauthorized?: () => void;
  /** Persist rotated tokens after a successful refresh (B2: refresh was dropped). */
  onRefreshed?: (tokens: RefreshTokens) => void;
}

export class ApiError extends Error implements ApiErrorType {
  public status: number;
  public code: string;
  public detail: unknown;

  public constructor(status: number, code: string, message: string, detail?: unknown) {
    super(message);
    this.name = "ApiError";
    this.status = status;
    this.code = code;
    this.detail = detail;
  }
}

function buildUrl(baseUrl: string, path: string, query?: RequestOptions["query"]): string {
  const normalized = path.startsWith("/") ? path : `/${path}`;
  const qs = query
    ? Object.entries(query)
        .filter(([, v]) => v !== undefined)
        .map(([k, v]) => `${encodeURIComponent(k)}=${encodeURIComponent(String(v))}`)
        .join("&")
    : "";
  return qs ? `${baseUrl}${normalized}?${qs}` : `${baseUrl}${normalized}`;
}

async function parseError(res: Response): Promise<ApiError> {
  let code = "unknown";
  let message = `HTTP ${res.status}`;
  let detail: unknown;
  try {
    const data: unknown = await res.json();
    detail = data;
    if (isRecord(data)) {
      if (typeof data["code"] === "string") code = data["code"];
      if (typeof data["message"] === "string") message = data["message"];
    }
  } catch {
    // keep fallback
  }
  return new ApiError(res.status, code, message, detail);
}

export interface ApiClient {
  request<T>(method: HttpMethod, path: string, opts?: RequestOptions): Promise<T>;
}

export function createClient(options: ClientOptions): ApiClient {
  const { baseUrl, getAccess, getRefresh, onUnauthorized, onRefreshed } = options;
  let refreshPromise: Promise<RefreshTokens> | null = null;

  async function refreshOnce(): Promise<void> {
    if (!refreshPromise) {
      const refreshToken = getRefresh?.() ?? null;
      const p = (async (): Promise<RefreshTokens> => {
        const res = await fetch(buildUrl(baseUrl, "/auth/refresh"), {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ refresh_token: refreshToken }),
        });
        if (!res.ok) throw await parseError(res);
        const data: unknown = await res.json();
        if (
          isRecord(data) &&
          typeof data["access_token"] === "string" &&
          typeof data["refresh_token"] === "string"
        ) {
          return { access_token: data["access_token"], refresh_token: data["refresh_token"] };
        }
        throw new ApiError(res.status, "invalid_response", "Invalid refresh response", data);
      })();
      refreshPromise = p;
      try {
        const tokens = await p;
        // Rotation is server-side only unless the new pair is persisted:
        // the retry below re-reads getAccess(), so persist first.
        onRefreshed?.(tokens);
      } finally {
        if (refreshPromise === p) refreshPromise = null;
      }
      return;
    }
    await refreshPromise;
  }

  async function rawRequest(
    method: HttpMethod,
    path: string,
    opts: RequestOptions | undefined,
    token: string | null,
  ): Promise<unknown> {
    const headers: Record<string, string> = {};
    if (token) headers["Authorization"] = `Bearer ${token}`;
    const isRaw = opts?.raw !== undefined;
    if (isRaw) {
      if (opts.contentType) headers["Content-Type"] = opts.contentType;
    } else {
      headers["Content-Type"] = "application/json";
    }
    const res = await fetch(buildUrl(baseUrl, path, opts?.query), {
      method,
      headers,
      body: isRaw ? opts.raw : opts?.body !== undefined ? JSON.stringify(opts.body) : undefined,
      signal: opts?.signal,
    });
    if (res.status === 204) return undefined;
    if (!res.ok) throw await parseError(res);
    const text = await res.text();
    if (!text) return undefined;
    const data: unknown = JSON.parse(text);
    return data;
  }

  async function request<T>(method: HttpMethod, path: string, opts?: RequestOptions): Promise<T>;
  async function request(
    method: HttpMethod,
    path: string,
    opts?: RequestOptions,
  ): Promise<unknown> {
    const isAuthPath = path.startsWith("/auth/");
    try {
      return await rawRequest(method, path, opts, getAccess());
    } catch (err) {
      if (err instanceof ApiError && err.status === 401 && !isAuthPath) {
        try {
          await refreshOnce();
        } catch {
          onUnauthorized?.();
          throw err;
        }
        try {
          return await rawRequest(method, path, opts, getAccess());
        } catch (retryErr) {
          if (retryErr instanceof ApiError && retryErr.status === 401) {
            onUnauthorized?.();
          }
          throw retryErr;
        }
      }
      throw err;
    }
  }

  return { request };
}
