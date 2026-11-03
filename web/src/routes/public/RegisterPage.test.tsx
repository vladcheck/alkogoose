import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { MemoryRouter, Route, Routes } from "react-router";
import { beforeEach, describe, expect, it } from "vitest";
import { createClient } from "../../api/client";
import { __setClient, SessionProvider } from "../../auth/session";
import { server } from "../../test/handlers";
import { RegisterPage } from "./RegisterPage";

function renderRegister(): void {
  render(
    <MemoryRouter initialEntries={["/register"]}>
      <SessionProvider>
        <Routes>
          <Route path="/register" element={<RegisterPage />} />
          <Route path="/" element={<div data-testid="home" />} />
        </Routes>
      </SessionProvider>
    </MemoryRouter>,
  );
}

describe("RegisterPage", () => {
  beforeEach(() => {
    __setClient(
      createClient({ baseUrl: "/v1", getAccess: () => "t", getRefresh: () => "r" }),
    );
  });

  it("успешная регистрация ведёт на главную", async () => {
    const user = userEvent.setup();
    renderRegister();
    await user.type(screen.getByLabelText("Email"), "new@example.com");
    await user.type(screen.getByLabelText("Пароль"), "password123");
    await user.click(screen.getByRole("button", { name: "Создать аккаунт" }));
    await waitFor(() => expect(screen.getByTestId("home")).toBeInTheDocument());
  });

  it("короткий пароль отклоняется на клиенте", async () => {
    const user = userEvent.setup();
    renderRegister();
    await user.type(screen.getByLabelText("Email"), "new@example.com");
    await user.type(screen.getByLabelText("Пароль"), "short");
    await user.click(screen.getByRole("button", { name: "Создать аккаунт" }));
    expect(await screen.findByTestId("register-error")).toHaveTextContent(
      "не менее 8",
    );
    expect(screen.queryByTestId("home")).not.toBeInTheDocument();
  });

  it("серверная ошибка показывается как есть", async () => {
    server.use(
      http.post("/v1/auth/register", () =>
        HttpResponse.json(
          { code: "conflict", message: "email занят" },
          { status: 409 },
        ),
      ),
    );
    const user = userEvent.setup();
    renderRegister();
    await user.type(screen.getByLabelText("Email"), "taken@example.com");
    await user.type(screen.getByLabelText("Пароль"), "password123");
    await user.click(screen.getByRole("button", { name: "Создать аккаунт" }));
    await waitFor(() =>
      expect(screen.getByTestId("register-error")).toHaveTextContent("email занят"),
    );
  });

  it("ссылается на вход", () => {
    renderRegister();
    expect(screen.getByRole("link", { name: "Войти" })).toHaveAttribute(
      "href",
      "/login",
    );
  });
});
