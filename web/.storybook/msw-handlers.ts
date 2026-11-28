import { http, HttpResponse } from "msw";
import { isRecord } from "../src/api/guards";
import { makeMe, makePage, makeProductCard } from "../src/test/factories";

export const mswHandlers = [
  http.get("/v1/catalog", () =>
    HttpResponse.json({ items: [makeProductCard("p-1")], page: makePage(1, 20, 1) }),
  ),
  http.post("/v1/auth/login", async ({ request }) => {
    const body: unknown = await request.json();
    const email = isRecord(body) && typeof body["email"] === "string" ? body["email"] : undefined;
    if (email === "bad@example.com") {
      return HttpResponse.json(
        { code: "unauthorized", message: "bad credentials" },
        { status: 401 },
      );
    }
    return HttpResponse.json({
      access_token: "story-access",
      refresh_token: "story-refresh",
    });
  }),
  http.get("/v1/me", () => HttpResponse.json(makeMe())),
];
