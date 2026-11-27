import { http, HttpResponse } from "msw";
import { makeMe, makePage, makeProductCard } from "../src/test/factories";

export const mswHandlers = [
  http.get("/v1/catalog", () =>
    HttpResponse.json({ items: [makeProductCard("p-1")], page: makePage(1, 20, 1) }),
  ),
  http.post("/v1/auth/login", async ({ request }) => {
    const body = (await request.json()) as { email?: string; password?: string };
    if (body.email === "bad@example.com") {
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
