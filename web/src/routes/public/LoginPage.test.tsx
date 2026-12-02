import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter, Route, Routes, useLocation } from "react-router";
import { beforeEach, describe, expect, it } from "vitest";
import { createClient } from "@/api/client";
import { setTestClient, SessionProvider } from "@/auth/session";
import { LoginPage } from "@/routes/public/LoginPage";

function LocationProbe(): React.JSX.Element {
  const loc = useLocation();
  return <span data-testid="loc">{`${loc.pathname}${loc.search}`}</span>;
}

function renderLogin(route = "/login"): void {
  render(
    <MemoryRouter initialEntries={[route]}>
      <SessionProvider>
        <LocationProbe />
        <Routes>
          <Route path="/login" element={<LoginPage />} />
          <Route path="/" element={<div data-testid="home" />} />
          <Route path="/cart" element={<div data-testid="cart-page" />} />
        </Routes>
      </SessionProvider>
    </MemoryRouter>,
  );
}

describe("LoginPage", () => {
  beforeEach(() => {
    setTestClient(createClient({ baseUrl: "/v1", getAccess: () => "t", getRefresh: () => "r" }));
  });

  it("успешный вход ведёт на главную", async () => {
    const user = userEvent.setup();
    renderLogin();
    await user.type(screen.getByLabelText("Email"), "buyer@example.com");
    await user.type(screen.getByLabelText("Пароль"), "password123");
    await user.click(screen.getByRole("button", { name: "Войти" }));
    await waitFor(() => expect(screen.getByTestId("home")).toBeInTheDocument());
  });

  it("учитывает ?next= при редиректе", async () => {
    const user = userEvent.setup();
    renderLogin("/login?next=%2Fcart");
    await user.type(screen.getByLabelText("Email"), "buyer@example.com");
    await user.type(screen.getByLabelText("Пароль"), "password123");
    await user.click(screen.getByRole("button", { name: "Войти" }));
    await waitFor(() => expect(screen.getByTestId("cart-page")).toBeInTheDocument());
  });

  it("показывает серверную ошибку под формой", async () => {
    const user = userEvent.setup();
    renderLogin();
    await user.type(screen.getByLabelText("Email"), "bad@example.com");
    await user.type(screen.getByLabelText("Пароль"), "wrong");
    await user.click(screen.getByRole("button", { name: "Войти" }));
    await waitFor(() =>
      expect(screen.getByTestId("login-error")).toHaveTextContent("Неверный email или пароль"),
    );
    expect(screen.queryByTestId("home")).not.toBeInTheDocument();
  });

  it("валидирует пустые поля", async () => {
    const user = userEvent.setup();
    renderLogin();
    await user.click(screen.getByRole("button", { name: "Войти" }));
    expect(await screen.findByTestId("login-error")).toHaveTextContent(/заполните/i);
  });

  it("ссылается на регистрацию", () => {
    renderLogin();
    expect(screen.getByRole("link", { name: "Создать аккаунт" })).toHaveAttribute(
      "href",
      "/register",
    );
  });
});
