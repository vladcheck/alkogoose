import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { MemoryRouter, Route, Routes } from "react-router";
import { describe, expect, it } from "vitest";
import { createClient } from "../../api/client";
import { RequireAuth } from "../../auth/guards";
import { __setClient, SessionProvider } from "../../auth/session";
import { server } from "../../test/handlers";
import {
  makeAddress,
  makeBuyer,
  makeMe,
  makeMediaConfirm,
  makeProfile,
  makeUpload,
} from "../../test/factories";
import { ProfilePage } from "./ProfilePage";

function authed(): void {
  localStorage.setItem(
    "alkogoose.session.v1",
    JSON.stringify({ access_token: "a", refresh_token: "r" }),
  );
  server.use(http.get("/v1/me", () => HttpResponse.json(makeMe(makeBuyer()))));
  __setClient(
    createClient({ baseUrl: "/v1", getAccess: () => "a", getRefresh: () => "r" }),
  );
}

function renderProfile(path = "/me"): void {
  render(
    <MemoryRouter initialEntries={[path]}>
      <SessionProvider>
        <Routes>
          <Route path="/login" element={<div data-testid="login-page" />} />
          <Route path="/" element={<div data-testid="home-page" />} />
          <Route
            path="/me"
            element={
              <RequireAuth>
                <ProfilePage />
              </RequireAuth>
            }
          />
        </Routes>
      </SessionProvider>
    </MemoryRouter>,
  );
}

describe("ProfilePage", () => {
  it("renders user block and profile form", async () => {
    authed();
    renderProfile();
    expect(await screen.findByTestId("profile-form")).toBeInTheDocument();
    expect(await screen.findByText("buyer@example.com")).toBeInTheDocument();
  });

  it("shows inline error when save fails", async () => {
    const user = userEvent.setup();
    authed();
    renderProfile();
    await screen.findByTestId("profile-form");
    server.use(
      http.patch("/v1/me", () =>
        HttpResponse.json({ code: "bad_request", message: "плохое имя" }, { status: 400 }),
      ),
    );
    await user.clear(screen.getByLabelText("Полное имя"));
    await user.type(screen.getByLabelText("Полное имя"), "!!!");
    await user.click(screen.getByText("Сохранить"));
    expect(await screen.findByRole("alert")).toBeInTheDocument();
  });

  it("saves profile name", async () => {
    const user = userEvent.setup();
    authed();
    renderProfile();
    server.use(
      http.patch("/v1/me", () =>
        HttpResponse.json({ ...makeProfile(), full_name: "Новое Имя" }),
      ),
    );
    await user.clear(await screen.findByLabelText("Полное имя"));
    await user.type(screen.getByLabelText("Полное имя"), "Новое Имя");
    await user.click(screen.getByText("Сохранить"));
    expect(await screen.findByRole("status")).toHaveTextContent("Профиль сохранён");
  });
  it("uploads avatar via create+confirm+patch", async () => {
    const user = userEvent.setup();
    authed();
    renderProfile();
    await screen.findByTestId("avatar-upload");
    server.use(
      http.post("/v1/uploads", () => HttpResponse.json(makeUpload(), { status: 201 })),
      http.post("/v1/uploads/:id/confirm", ({ params }) =>
        HttpResponse.json(makeMediaConfirm(String(params["id"])))),
      http.patch("/v1/me", () =>
        HttpResponse.json({ ...makeProfile(), avatar_url: "https://cdn.example/m.png" }),
      ),
    );
    const file = new File(["x"], "ava.png", { type: "image/png" });
    await user.upload(screen.getByLabelText("Аватар"), file);
    expect(await screen.findByRole("img", { name: "Аватар" })).toBeInTheDocument();
  });

  it("adds and deletes address", async () => {
    const user = userEvent.setup();
    authed();
    renderProfile();
    await screen.findByTestId("address-list");
    server.use(
      http.post("/v1/me/addresses", () => HttpResponse.json(makeAddress("a-1"))),
      http.delete("/v1/me/addresses/:id", () => new HttpResponse(null, { status: 204 })),
    );
    await user.type(screen.getByLabelText("Название адреса"), "Дом");
    await user.type(screen.getByLabelText("Адрес доставки"), "ул. Ленина, 1");
    await user.click(screen.getByText("Добавить адрес"));
    expect(await screen.findByTestId("address-a-1")).toBeInTheDocument();
    await user.click(screen.getByText("Удалить"));
    await user.click(screen.getByText("Подтвердить удаление"));
  });

  it("logs out to login guard", async () => {
    const user = userEvent.setup();
    authed();
    renderProfile();
    await screen.findByTestId("profile-form");
    await user.click(screen.getByText("Выйти"));
    expect(await screen.findByTestId("login-page")).toBeInTheDocument();
  });

  it("deletes account and redirects home as guest", async () => {
    const user = userEvent.setup();
    authed();
    let seen = 0;
    server.use(
      http.delete("/v1/me", () => {
        seen += 1;
        return new HttpResponse(null, { status: 204 });
      }),
      http.post("/v1/auth/logout", () =>
        HttpResponse.json({ code: "gone", message: "gone" }, { status: 410 }),
      ),
    );
    renderProfile();
    await screen.findByTestId("profile-form");
    await user.click(screen.getByTestId("delete-account"));
    await user.click(screen.getByTestId("delete-account-confirm"));
    expect(await screen.findByTestId("home-page")).toBeInTheDocument();
    expect(seen).toBe(1);
    expect(localStorage.getItem("alkogoose.session.v1")).toBeNull();
  });

  it("redirects guests to login", async () => {
    localStorage.clear();
    renderProfile();
    expect(await screen.findByTestId("login-page")).toBeInTheDocument();
  });
});
