import { http, HttpResponse } from "msw";
import { describe, expect, it, vi } from "vitest";
import { ApiError, type ApiClient, createClient } from "@/api/client";
import { server } from "@/test/handlers";

function authed(): ApiClient {
  return createClient({
    baseUrl: "/v1",
    getAccess: () => "access-1",
    getRefresh: () => "refresh-1",
    onUnauthorized: () => undefined,
  });
}

describe("api client", () => {
  it("attaches Bearer and parses JSON", async () => {
    let auth: string | null = null;
    server.use(
      http.get("/v1/ping", ({ request }) => {
        auth = request.headers.get("Authorization");
        return HttpResponse.json({ ok: true });
      }),
    );
    const res = await authed().request<{ ok: boolean }>("GET", "/ping");
    expect(res).toEqual({ ok: true });
    expect(auth).toBe("Bearer access-1");
  });

  it("parses the error envelope, falls back to HTTP status", async () => {
    server.use(
      http.get("/v1/missing", () =>
        HttpResponse.json({ code: "not_found", message: "нет такого" }, { status: 404 }),
      ),
      http.get("/v1/plain", () => new HttpResponse("oops", { status: 500 })),
    );
    const client = authed();
    const err = await client.request("GET", "/missing").catch((e: unknown) => e);
    expect(err).toBeInstanceOf(ApiError);
    expect(err).toMatchObject({ code: "not_found", message: "нет такого" });
    const plain = await client.request("GET", "/plain").catch((e: unknown) => e);
    expect(plain).toBeInstanceOf(ApiError);
    expect(plain).toMatchObject({ message: "HTTP 500" });
  });

  it("returns undefined on 204", async () => {
    server.use(http.delete("/v1/gone", () => new HttpResponse(null, { status: 204 })));
    await expect(authed().request("DELETE", "/gone")).resolves.toBeUndefined();
  });

  it("refreshes once on 401 and retries, queueing concurrent calls", async () => {
    let refreshes = 0;
    let hits = 0;
    server.use(
      http.get("/v1/protected", ({ request }) => {
        hits += 1;
        if (request.headers.get("Authorization") === "Bearer access-2") {
          return HttpResponse.json({ ok: true });
        }
        return HttpResponse.json({ code: "unauthorized", message: "expired" }, { status: 401 });
      }),
      http.post("/v1/auth/refresh", () => {
        refreshes += 1;
        return HttpResponse.json({ access_token: "access-2", refresh_token: "refresh-2" });
      }),
    );
    const tokens = { access: "access-stale" };
    const client = createClient({
      baseUrl: "/v1",
      getAccess: () => (hits > 0 && refreshes > 0 ? "access-2" : tokens.access),
      getRefresh: () => "refresh-1",
      onUnauthorized: () => undefined,
    });
    const [a, b] = await Promise.all([
      client.request<{ ok: boolean }>("GET", "/protected"),
      client.request<{ ok: boolean }>("GET", "/protected"),
    ]);
    expect(a).toEqual({ ok: true });
    expect(b).toEqual({ ok: true });
    expect(refreshes).toBe(1);
  });

  it("calls onUnauthorized when refresh fails, does not retry auth paths", async () => {
    const onUnauthorized = vi.fn<() => void>();
    server.use(
      http.post("/v1/auth/login", () =>
        HttpResponse.json({ code: "unauthorized", message: "expired" }, { status: 401 }),
      ),
      http.post("/v1/auth/refresh", () =>
        HttpResponse.json({ code: "unauthorized", message: "expired" }, { status: 401 }),
      ),
    );
    const client = createClient({
      baseUrl: "/v1",
      getAccess: () => "access-1",
      getRefresh: () => "bad",
      onUnauthorized,
    });
    await expect(client.request("POST", "/auth/login", { body: {} })).rejects.toBeInstanceOf(
      ApiError,
    );
    expect(onUnauthorized).not.toHaveBeenCalled();
    server.use(
      http.get("/v1/protected", () =>
        HttpResponse.json({ code: "unauthorized", message: "expired" }, { status: 401 }),
      ),
    );
    await expect(client.request("GET", "/protected")).rejects.toBeInstanceOf(ApiError);
    expect(onUnauthorized).toHaveBeenCalledTimes(1);
  });

  it("passes AbortSignal through", async () => {
    server.use(
      http.get("/v1/slow", async ({ request }) => {
        const { promise, reject } = Promise.withResolvers<Response>();
        request.signal.addEventListener("abort", () => reject(request.signal.reason));
        return promise;
      }),
    );
    const c = new AbortController();
    const p = authed().request("GET", "/slow", { signal: c.signal });
    c.abort(new Error("torn down"));
    await expect(p).rejects.toThrow("torn down");
  });
});
