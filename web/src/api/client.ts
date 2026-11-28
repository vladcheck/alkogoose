import type { ApiError as ApiErrorType, RefreshTokens } from "./types";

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
}

export class ApiError extends Error implements ApiErrorType {
  status: number;
  code: string;
  detail: unknown;

  constructor(status: number, code: string, message: string, detail?: unknown) {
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
    const data = (await res.json()) as { code?: string; message?: string };
    detail = data;
    if (typeof data.code === "string") code = data.code;
    if (typeof data.message === "string") message = data.message;
  } catch {
    // keep fallback
  }
  return new ApiError(res.status, code, message, detail);
}

export interface ApiClient {
  request<T>(method: HttpMethod, path: string, opts?: RequestOptions): Promise<T>;
}

export function createClient(options: ClientOptions): ApiClient {
  const { baseUrl, getAccess, getRefresh, onUnauthorized } = options;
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
        return (await res.json()) as RefreshTokens;
      })();
      refreshPromise = p;
      try {
        await p;
      } finally {
        if (refreshPromise === p) refreshPromise = null;
      }
      return;
    }
    await refreshPromise;
  }

  async function rawRequest<T>(
    method: HttpMethod,
    path: string,
    opts: RequestOptions | undefined,
    token: string | null,
  ): Promise<T> {
    const headers: Record<string, string> = {};
    if (token) headers["Authorization"] = `Bearer ${token}`;
    const isRaw = opts?.raw !== undefined;
    if (isRaw) {
      if (opts?.contentType) headers["Content-Type"] = opts.contentType;
    } else {
      headers["Content-Type"] = "application/json";
    }
    const res = await fetch(buildUrl(baseUrl, path, opts?.query), {
      method,
      headers,
      body: isRaw ? opts?.raw : opts?.body !== undefined ? JSON.stringify(opts.body) : undefined,
      signal: opts?.signal,
    });
    if (res.status === 204) return undefined as T;
    if (!res.ok) throw await parseError(res);
    const text = await res.text();
    if (!text) return undefined as T;
    return JSON.parse(text) as T;
  }

  async function request<T>(method: HttpMethod, path: string, opts?: RequestOptions): Promise<T> {
    const isAuthPath = path.startsWith("/auth/");
    try {
      return await rawRequest<T>(method, path, opts, getAccess());
    } catch (err) {
      if (err instanceof ApiError && err.status === 401 && !isAuthPath) {
        try {
          await refreshOnce();
        } catch {
          onUnauthorized?.();
          throw err;
        }
        try {
          return await rawRequest<T>(method, path, opts, getAccess());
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
