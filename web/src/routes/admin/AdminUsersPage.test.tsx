import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { MemoryRouter, Route, Routes } from "react-router";
import { describe, expect, it } from "vitest";
import { createClient } from "@/api/client";
import { RequireAdmin } from "@/auth/guards";
import { setTestClient, SessionProvider } from "@/auth/session";
import { server } from "@/test/handlers";
import { makeAdminUser, makeBuyer, makeMe, makePage } from "@/test/factories";
import { AdminUsersPage } from "@/routes/admin/AdminUsersPage";

function renderPage(me = makeMe(makeAdminUser())): void {
  localStorage.setItem(
    "alkogoose.session.v1",
    JSON.stringify({ access_token: "a", refresh_token: "r" }),
  );
  server.use(http.get("/v1/me", () => HttpResponse.json(me)));
  setTestClient(createClient({ baseUrl: "/v1", getAccess: () => "a", getRefresh: () => "r" }));
  render(
    <MemoryRouter initialEntries={["/admin/users"]}>
      <SessionProvider>
        <Routes>
          <Route path="/" element={<div data-testid="home-page" />} />
          <Route
            path="/admin/users"
            element={
              <RequireAdmin>
                <AdminUsersPage />
              </RequireAdmin>
            }
          />
        </Routes>
      </SessionProvider>
    </MemoryRouter>,
  );
}

describe("AdminUsersPage", () => {
  it("показывает таблицу пользователей", async () => {
    renderPage();
    expect(await screen.findByTestId("admin-users-table")).toBeInTheDocument();
    expect(screen.getByText("buyer@example.com")).toBeInTheDocument();
    expect(screen.getByText("admin@example.com")).toBeInTheDocument();
  });

  it("раскрывает карточку профиля", async () => {
    const user = userEvent.setup();
    renderPage();
    const expands = await screen.findAllByTestId("user-expand");
    await user.click(expands[0]);
    expect(await screen.findByText("Иван Покупателев")).toBeInTheDocument();
  });

  it("меняет роль через подтверждение", async () => {
    const user = userEvent.setup();
    renderPage();
    const selects = await screen.findAllByTestId("role-select");
    await user.selectOptions(selects[0], "admin");
    expect(await screen.findByTestId("role-confirm")).toBeInTheDocument();
    await user.click(screen.getByTestId("role-confirm"));
    await waitFor(() => expect(screen.queryByTestId("role-confirm")).not.toBeInTheDocument());
  });

  it("показывает загрузку", async () => {
    server.use(http.get("/v1/admin/users", async () => new Promise<Response>(() => undefined)));
    renderPage();
    expect(await screen.findByTestId("admin-users-loading")).toBeInTheDocument();
  });

  it("показывает пустое состояние", async () => {
    server.use(
      http.get("/v1/admin/users", () => HttpResponse.json({ users: [], page: makePage(1, 20, 0) })),
    );
    renderPage();
    expect(await screen.findByText("Нет пользователей")).toBeInTheDocument();
  });

  it("показывает ошибку бэкенда общим сообщением", async () => {
    server.use(
      http.get("/v1/admin/users", () =>
        HttpResponse.json({ code: "internal", message: "boom-users" }, { status: 500 }),
      ),
    );
    renderPage();
    // Unknown server failures map to the generic message (R1 B1), never raw text.
    expect(await screen.findByText("Что-то пошло не так. Попробуйте ещё раз.")).toBeInTheDocument();
  });

  it("редиректит покупателя на главную", async () => {
    renderPage(makeMe(makeBuyer()));
    expect(await screen.findByTestId("home-page")).toBeInTheDocument();
    expect(screen.queryByTestId("admin-users-table")).not.toBeInTheDocument();
  });
});
