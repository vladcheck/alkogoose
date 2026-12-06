import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { MemoryRouter } from "react-router";
import { beforeEach, describe, expect, it } from "vitest";
import { createClient } from "@/api/client";
import { setTestClient, SessionProvider } from "@/auth/session";
import { ShopPickProvider } from "@/shop/ShopPickContext";
import { server } from "@/test/handlers";
import { VibePage } from "@/routes/public/VibePage";

function renderVibe(): void {
  render(
    <MemoryRouter>
      <SessionProvider>
        <ShopPickProvider>
          <VibePage />
        </ShopPickProvider>
      </SessionProvider>
    </MemoryRouter>,
  );
}

describe("VibePage", () => {
  beforeEach(() => {
    localStorage.clear();
    setTestClient(createClient({ baseUrl: "/v1", getAccess: () => "t", getRefresh: () => "r" }));
  });

  it("sends one description and displays reasons and product links", async () => {
    let body: unknown;
    server.use(
      http.post("/v1/vibe/recommendations", async ({ request }) => {
        body = await request.json();
        return HttpResponse.json({
          status: "matched",
          summary: ["Кино дома", "сухое"],
          request_id: "r",
          shop: { id: "s", name: "Центр" },
          items: [
            {
              card: {
                id: "p-1",
                name: "Вино",
                kind: "wine",
                price: { amount_minor: 150000, currency: "RUB" },
                in_stock: true,
                stock_qty: 2,
              },
              score: 0.9,
              reason: "Сухое вино",
            },
          ],
        });
      }),
    );
    const user = userEvent.setup();
    renderVibe();
    await user.type(screen.getByLabelText("Ваш вайб"), "Кино дома");
    await user.click(screen.getByRole("button", { name: "Подобрать" }));
    expect(await screen.findByText("Сухое вино")).toBeInTheDocument();
    expect(body).toEqual({ vibe_text: "Кино дома", limit: 3 });
    expect(screen.queryByText("Кино дома · сухое")).not.toBeInTheDocument();
    expect(screen.getByText("Наличие в магазине: Центр")).toBeInTheDocument();
    expect(screen.getByText("В наличии · 2 шт.")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Вино" })).toHaveAttribute("href", "/product/p-1");
    expect(screen.queryByTestId("vibe-score")).not.toBeInTheDocument();
  });

  it("keeps the original editable after an empty result", async () => {
    server.use(
      http.post("/v1/vibe/recommendations", () =>
        HttpResponse.json({
          status: "no_match",
          summary: [],
          items: [],
          request_id: "r",
          message: "Товаров в этом бюджете нет",
        }),
      ),
    );
    const user = userEvent.setup();
    renderVibe();
    await user.type(screen.getByLabelText("Ваш вайб"), "Вечер дома");
    await user.click(screen.getByRole("button", { name: "Подобрать" }));
    expect(await screen.findByText("Товаров в этом бюджете нет")).toBeInTheDocument();
    expect(screen.getByLabelText("Ваш вайб")).toHaveValue("Вечер дома");
    await user.type(screen.getByLabelText("Ваш вайб"), ", сухое");
    expect(screen.getByLabelText("Ваш вайб")).toHaveValue("Вечер дома, сухое");
  });

  it("shows no match and preserves text on retry after an error", async () => {
    let calls = 0;
    server.use(
      http.post("/v1/vibe/recommendations", () =>
        ++calls === 1
          ? HttpResponse.json({}, { status: 500 })
          : HttpResponse.json({
              status: "no_match",
              summary: [],
              items: [],
              request_id: "r",
              message: "Попробуйте иначе",
            }),
      ),
    );
    const user = userEvent.setup();
    renderVibe();
    await user.type(screen.getByLabelText("Ваш вайб"), "вечер");
    await user.click(screen.getByRole("button", { name: "Подобрать" }));
    await screen.findByRole("alert");
    await user.click(screen.getByRole("button", { name: /повтор/i }));
    expect(await screen.findByText("Попробуйте иначе")).toBeInTheDocument();
    expect(screen.getByLabelText("Ваш вайб")).toHaveValue("вечер");
    await waitFor(() => expect(calls).toBe(2));
  });
});
