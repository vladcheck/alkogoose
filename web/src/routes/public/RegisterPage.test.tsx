import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { UserEvent } from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { MemoryRouter, Route, Routes } from "react-router";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { createClient } from "@/api/client";
import { setTestClient, SessionProvider } from "@/auth/session";
import { server } from "@/test/handlers";
import { RegisterPage } from "@/routes/public/RegisterPage";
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

async function fillValid(user: UserEvent): Promise<void> {
  await user.type(screen.getByLabelText("Имя"), "Иван Покупателев");
  await user.type(screen.getByLabelText("Email"), "new@example.com");
  await user.type(screen.getByLabelText("Пароль"), "password123");
  await user.type(screen.getByLabelText("Дата рождения"), "2000-01-01");
}

describe("RegisterPage", () => {
  beforeEach(() => {
    setTestClient(createClient({ baseUrl: "/v1", getAccess: () => "t", getRefresh: () => "r" }));
  });

  it("успешная регистрация ведёт на главную", async () => {
    const user = userEvent.setup();
    renderRegister();
    await fillValid(user);
    await user.click(screen.getByRole("button", { name: "Создать аккаунт" }));
    await waitFor(() => expect(screen.getByTestId("home")).toBeInTheDocument());
  });

  it("показывает локализованную ошибку занятого email", async () => {
    server.use(
      http.post("/v1/auth/register", () =>
        HttpResponse.json(
          { code: "email_taken", message: "email already registered" },
          { status: 400 },
        ),
      ),
    );
    const user = userEvent.setup();
    renderRegister();
    await fillValid(user);
    await user.click(screen.getByRole("button", { name: "Создать аккаунт" }));
    expect(await screen.findByTestId("register-error")).toHaveTextContent(
      "Такой email уже зарегистрирован",
    );
  });
  it("короткий пароль отклоняется на клиенте", async () => {
    const user = userEvent.setup();
    renderRegister();
    await user.type(screen.getByLabelText("Имя"), "Иван");
    await user.type(screen.getByLabelText("Email"), "new@example.com");
    await user.type(screen.getByLabelText("Пароль"), "short");
    await user.type(screen.getByLabelText("Дата рождения"), "2000-01-01");
    await user.click(screen.getByRole("button", { name: "Создать аккаунт" }));
    expect(await screen.findByTestId("register-error")).toHaveTextContent("не менее 8");
    expect(screen.queryByTestId("home")).not.toBeInTheDocument();
  });

  it("несовершеннолетний отклоняется на клиенте без запроса", async () => {
    const post = vi.fn<() => void>();
    server.use(
      http.post("/v1/auth/register", async () => {
        post();
        return HttpResponse.json({}, { status: 201 });
      }),
    );
    const user = userEvent.setup();
    renderRegister();
    await user.type(screen.getByLabelText("Имя"), "Юный Покупатель");
    await user.type(screen.getByLabelText("Email"), "minor@example.com");
    await user.type(screen.getByLabelText("Пароль"), "password123");
    await user.type(screen.getByLabelText("Дата рождения"), "2020-01-01");
    await user.click(screen.getByRole("button", { name: "Создать аккаунт" }));
    expect(await screen.findByTestId("register-error")).toHaveTextContent("18 лет");
    expect(post).not.toHaveBeenCalled();
    expect(screen.queryByTestId("home")).not.toBeInTheDocument();
  });

  it("ровно 18 лет — регистрация уходит", async () => {
    const post = vi.fn<() => void>();
    server.use(
      http.post("/v1/auth/register", async () => {
        post();
        return HttpResponse.json(
          {
            user: {
              id: "u-1",
              email: "adult@example.com",
              roles: ["buyer"],
              created_at: "2026-01-01T00:00:00Z",
            },
            access_token: "a",
            refresh_token: "r",
          },
          { status: 201 },
        );
      }),
    );
    const today = new Date();
    const birth = `${today.getFullYear() - 18}-${String(today.getMonth() + 1).padStart(2, "0")}-${String(today.getDate()).padStart(2, "0")}`;
    const user = userEvent.setup();
    renderRegister();
    await user.type(screen.getByLabelText("Имя"), "Взрослый");
    await user.type(screen.getByLabelText("Email"), "adult@example.com");
    await user.type(screen.getByLabelText("Пароль"), "password123");
    await user.type(screen.getByLabelText("Дата рождения"), birth);
    await user.click(screen.getByRole("button", { name: "Создать аккаунт" }));
    await waitFor(() => expect(post).toHaveBeenCalled());
  });

  it("серверная ошибка показывается общим сообщением", async () => {
    server.use(
      http.post("/v1/auth/register", () =>
        HttpResponse.json({ code: "conflict", message: "email занят" }, { status: 409 }),
      ),
    );
    const user = userEvent.setup();
    renderRegister();
    await user.type(screen.getByLabelText("Имя"), "Иван");
    await user.type(screen.getByLabelText("Email"), "taken@example.com");
    await user.type(screen.getByLabelText("Пароль"), "password123");
    await user.type(screen.getByLabelText("Дата рождения"), "2000-01-01");
    await user.click(screen.getByRole("button", { name: "Создать аккаунт" }));
    await waitFor(() =>
      expect(screen.getByTestId("register-error")).toHaveTextContent("Не удалось создать аккаунт"),
    );
  });

  it("ссылается на вход", () => {
    renderRegister();
    expect(screen.getByRole("link", { name: "Войти" })).toHaveAttribute("href", "/login");
  });
});
