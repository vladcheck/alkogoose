import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { MemoryRouter, Route, Routes } from "react-router";
import { beforeEach, describe, expect, it } from "vitest";
import { createClient } from "../../api/client";
import { __setClient, SessionProvider } from "../../auth/session";
import { server } from "../../test/handlers";
import { makeBuyer, makeMe } from "../../test/factories";
import { AccountPage } from "./AccountPage";
import { RequireAuth } from "../../auth/guards";

function authedClient(): void {
  localStorage.setItem(
    "alkogoose.session.v1",
    JSON.stringify({ access_token: "a", refresh_token: "r" }),
  );
  server.use(http.get("/v1/me", () => HttpResponse.json(makeMe(makeBuyer()))));
  __setClient(createClient({ baseUrl: "/v1", getAccess: () => "a", getRefresh: () => "r" }));
}

function renderAccount(path = "/account"): void {
  render(
    <MemoryRouter initialEntries={[path]}>
      <SessionProvider>
        <Routes>
          <Route
            path="/account"
            element={
              <RequireAuth>
                <AccountPage />
              </RequireAuth>
            }
          />
          <Route path="/login" element={<div data-testid="login-probe" />} />
          <Route path="/" element={<div data-testid="home" />} />
        </Routes>
      </SessionProvider>
    </MemoryRouter>,
  );
}

describe("AccountPage", () => {
  beforeEach(() => {
    localStorage.clear();
    __setClient(createClient({ baseUrl: "/v1", getAccess: () => null, getRefresh: () => null }));
  });

  it("гость перенаправляется на вход", async () => {
    renderAccount();
    expect(await screen.findByTestId("login-probe")).toBeInTheDocument();
  });

  it("показывает имя и email, ссылки на заказы и профиль", async () => {
    authedClient();
    renderAccount();
    expect(await screen.findByTestId("account-email")).toHaveTextContent("buyer@example.com");
    expect(screen.getByTestId("account-name")).toHaveTextContent("Иван Покупателев");
    expect(screen.getByTestId("account-orders")).toHaveAttribute("href", "/orders");
    expect(screen.getByTestId("account-profile")).toHaveAttribute("href", "/me");
  });

  it("выход ведёт на главную", async () => {
    authedClient();
    renderAccount();
    await userEvent.setup().click(await screen.findByTestId("account-logout"));
    await waitFor(() => expect(screen.getByTestId("home")).toBeInTheDocument());
  });
});
