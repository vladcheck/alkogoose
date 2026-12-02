import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { MemoryRouter, Route, Routes } from "react-router";
import { describe, expect, it } from "vitest";
import { createClient } from "@/api/client";
import { RequireAdmin } from "@/auth/guards";
import { setTestClient, SessionProvider } from "@/auth/session";
import { server } from "@/test/handlers";
import { makeAdminUser, makeBuyer, makeMe } from "@/test/factories";
import { AdminOrdersPage } from "@/routes/admin/AdminOrdersPage";

function renderPage(me = makeMe(makeAdminUser())): void {
  localStorage.setItem(
    "alkogoose.session.v1",
    JSON.stringify({ access_token: "a", refresh_token: "r" }),
  );
  server.use(http.get("/v1/me", () => HttpResponse.json(me)));
  setTestClient(createClient({ baseUrl: "/v1", getAccess: () => "a", getRefresh: () => "r" }));
  render(
    <MemoryRouter initialEntries={["/admin/orders"]}>
      <SessionProvider>
        <Routes>
          <Route path="/" element={<div data-testid="home-page" />} />
          <Route
            path="/admin/orders"
            element={
              <RequireAdmin>
                <AdminOrdersPage />
              </RequireAdmin>
            }
          />
        </Routes>
      </SessionProvider>
    </MemoryRouter>,
  );
}

describe("AdminOrdersPage", () => {
  it("показывает поиск по id и пустое состояние", async () => {
    renderPage();
    expect(await screen.findByTestId("admin-order-lookup")).toBeInTheDocument();
    expect(screen.getByTestId("status-select")).toBeInTheDocument();
    expect(screen.getByTestId("refund-form")).toBeInTheDocument();
    expect(screen.getByText("введите id заказа")).toBeInTheDocument();
  });

  it("обновляет статус заказа", async () => {
    const user = userEvent.setup();
    renderPage();
    await user.type(await screen.findByTestId("order-id-input"), "o-1");
    await user.selectOptions(screen.getByTestId("status-select"), "delivering");
    await user.click(screen.getByTestId("status-submit"));
    expect(await screen.findByTestId("order-result")).toBeInTheDocument();
    expect(screen.getByTestId("order-result")).toHaveTextContent("delivering");
  });

  it("возвращает деньги с подтверждением", async () => {
    const user = userEvent.setup();
    renderPage();
    await user.type(await screen.findByTestId("order-id-input"), "o-1");
    await user.type(screen.getByTestId("refund-amount"), "10000");
    await user.click(screen.getByTestId("refund-submit"));
    expect(await screen.findByTestId("refund-confirm")).toBeInTheDocument();
    await user.click(screen.getByTestId("refund-confirm"));
    expect(await screen.findByTestId("refund-result")).toBeInTheDocument();
    expect(screen.getByTestId("refund-result")).toHaveTextContent("refunded");
  });

  it("показывает загрузку во время запроса", async () => {
    server.use(
      http.patch("/v1/admin/orders/:id/status", async () => new Promise<Response>(() => undefined)),
    );
    const user = userEvent.setup();
    renderPage();
    await user.type(await screen.findByTestId("order-id-input"), "o-1");
    await user.click(screen.getByTestId("status-submit"));
    expect(screen.getByTestId("status-submit")).toBeDisabled();
  });

  it("показывает ошибку бэкенда общим сообщением", async () => {
    server.use(
      http.patch("/v1/admin/orders/:id/status", () =>
        HttpResponse.json({ code: "internal", message: "boom-status" }, { status: 500 }),
      ),
    );
    const user = userEvent.setup();
    renderPage();
    await user.type(await screen.findByTestId("order-id-input"), "o-1");
    await user.click(screen.getByTestId("status-submit"));
    // Unknown server failures map to the generic message (R1 B1), never raw text.
    expect(await screen.findByText("Что-то пошло не так. Попробуйте ещё раз.")).toBeInTheDocument();
  });

  it("смена заказа сбрасывает сумму возврата к полному", async () => {
    const user = userEvent.setup();
    renderPage();
    await user.type(await screen.findByTestId("order-id-input"), "o-1");
    await user.type(screen.getByTestId("refund-amount"), "-100");
    expect(screen.getByTestId("refund-amount")).toHaveValue("-100");
    await user.clear(screen.getByTestId("order-id-input"));
    await user.type(screen.getByTestId("order-id-input"), "o-2");
    expect(screen.getByTestId("refund-amount")).toHaveValue("");
    await user.click(screen.getByTestId("refund-submit"));
    expect(await screen.findByRole("dialog")).toHaveTextContent("полный возврат");
  });
  it("успешный возврат сбрасывает сумму к полному", async () => {
    const user = userEvent.setup();
    renderPage();
    await user.type(await screen.findByTestId("order-id-input"), "o-1");
    await user.type(screen.getByTestId("refund-amount"), "10000");
    await user.click(screen.getByTestId("refund-submit"));
    await user.click(await screen.findByTestId("refund-confirm"));
    expect(await screen.findByTestId("refund-result")).toBeInTheDocument();
    expect(screen.getByTestId("refund-amount")).toHaveValue("");
  });
  it("редиректит покупателя на главную", async () => {
    renderPage(makeMe(makeBuyer()));
    expect(await screen.findByTestId("home-page")).toBeInTheDocument();
    expect(screen.queryByTestId("admin-order-lookup")).not.toBeInTheDocument();
  });
});
