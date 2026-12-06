import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { MemoryRouter, Route, Routes } from "react-router";
import { beforeEach, describe, expect, it } from "vitest";
import { createClient } from "@/api/client";
import { RequireAuth } from "@/auth/guards";
import { setTestClient, SessionProvider } from "@/auth/session";
import { server } from "@/test/handlers";
import { makeAddress, makeBuyer, makeMe, makeProfile } from "@/test/factories";
import { UserProfilePage, UserProfileView } from "@/routes/private/UserProfilePage";
import { formatAccountDate } from "@/ui/format";

function authedClient(): void {
  localStorage.setItem(
    "alkogoose.session.v1",
    JSON.stringify({ access_token: "a", refresh_token: "r" }),
  );
  server.use(http.get("/v1/me", () => HttpResponse.json(makeMe(makeBuyer()))));
  setTestClient(createClient({ baseUrl: "/v1", getAccess: () => "a", getRefresh: () => "r" }));
}

function renderProfile(path = "/profile"): void {
  render(
    <MemoryRouter initialEntries={[path]}>
      <SessionProvider>
        <Routes>
          <Route
            path="/profile"
            element={
              <RequireAuth>
                <UserProfilePage />
              </RequireAuth>
            }
          />
          <Route path="/login" element={<div data-testid="login-probe" />} />
        </Routes>
      </SessionProvider>
    </MemoryRouter>,
  );
}

describe("UserProfilePage", () => {
  beforeEach(() => {
    localStorage.clear();
    setTestClient(createClient({ baseUrl: "/v1", getAccess: () => null, getRefresh: () => null }));
  });

  it("гость перенаправляется на вход", async () => {
    renderProfile();
    expect(await screen.findByTestId("login-probe")).toBeInTheDocument();
  });

  it("показывает все поля пользователя и профиля", async () => {
    authedClient();
    renderProfile();
    expect(await screen.findByTestId("user-profile-header-email")).toHaveTextContent(
      "buyer@example.com",
    );
    expect(screen.getByTestId("user-profile-header-name")).toHaveTextContent("Иван Покупателев");
    const expectedDate = formatAccountDate(makeBuyer().created_at);
    expect(expectedDate).not.toBe("");
    expect(expectedDate).not.toContain("2026-01-01T00:00:00Z");
    expect(screen.getByTestId("user-profile-header-created")).toHaveTextContent(
      `С нами с ${expectedDate}`,
    );
    expect(screen.getByTestId("user-profile-header-created")).not.toHaveTextContent(
      "2026-01-01T00:00:00Z",
    );
    expect(screen.getByTestId("user-profile-fullname")).toHaveTextContent("Иван Покупателев");
    expect(screen.getByTestId("user-profile-birthdate")).toHaveTextContent("1990-01-01");
    expect(screen.getByTestId("user-profile-age")).toHaveTextContent("Возраст подтверждён");
    expect(screen.getByTestId("user-profile-avatar")).toHaveAttribute(
      "src",
      "https://cdn.example/a.png",
    );
  });

  it("никогда не рендерит роли", async () => {
    authedClient();
    renderProfile();
    await screen.findByTestId("user-profile-header-email");
    expect(screen.queryByText(/Роли/i)).not.toBeInTheDocument();
    expect(screen.queryByText(/roles/i)).not.toBeInTheDocument();
    expect(screen.queryByTestId("user-profile-roles")).not.toBeInTheDocument();
    expect(document.body.innerHTML).not.toMatch(/buyer<\/|"buyer"|>buyer</);
  });

  it("не рендерит пароль и секреты", async () => {
    authedClient();
    renderProfile();
    await screen.findByTestId("user-profile-header-email");
    expect(screen.queryByText(/пароль/i)).not.toBeInTheDocument();
    expect(document.body.innerHTML).not.toMatch(/password_hash|refresh_token|access_token/i);
  });

  it("показывает пустые адреса без ссылки на редактирование", async () => {
    authedClient();
    renderProfile();
    expect(await screen.findByTestId("user-profile-addresses-empty")).toBeInTheDocument();
    expect(screen.queryByTestId("user-profile-edit-link")).not.toBeInTheDocument();
  });

  it("сохраняет новое имя и подтверждает загрузку аватара", async () => {
    authedClient();
    const serial: string[] = [];
    server.use(
      http.post("/v1/uploads", () => {
        serial.push("create");
        return HttpResponse.json({ upload_id: "avatar-1" }, { status: 201 });
      }),
      http.put("/v1/uploads/avatar-1/blob", ({ request }) => {
        expect(request.headers.get("content-type")).toBe("image/png");
        serial.push("put");
        return HttpResponse.json({ media_id: "avatar-1", url: "/v1/uploads/avatar-1/blob" });
      }),
      http.post("/v1/uploads/avatar-1/confirm", () => {
        serial.push("confirm");
        return HttpResponse.json({ media_id: "avatar-1", url: "/v1/uploads/avatar-1/blob" });
      }),
      http.patch("/v1/me", async ({ request }) => {
        expect(await request.json()).toEqual({ full_name: "Анна", avatar_media_id: "avatar-1" });
        serial.push("patch");
        return HttpResponse.json({
          ...makeProfile(makeBuyer().id),
          full_name: "Анна",
          avatar_url: "/v1/uploads/avatar-1/blob",
        });
      }),
    );
    const user = userEvent.setup();
    renderProfile();
    await user.click(await screen.findByRole("button", { name: "Редактировать профиль" }));
    const name = screen.getByLabelText("Полное имя");
    await user.clear(name);
    await user.type(name, "Анна");
    await user.upload(
      screen.getByLabelText("Новый аватар"),
      new File(["image"], "avatar.png", { type: "image/png" }),
    );
    await user.click(screen.getByRole("button", { name: "Сохранить" }));
    expect(await screen.findByRole("heading", { name: "Анна" })).toBeVisible();
    expect(screen.getByTestId("user-profile-avatar")).toHaveAttribute(
      "src",
      "/v1/uploads/avatar-1/blob",
    );
    expect(serial).toEqual(["create", "put", "confirm", "patch"]);
  });

  it("показывает сохранённый адрес из GET /v1/me", async () => {
    authedClient();
    const user = makeBuyer();
    server.use(
      http.get("/v1/me", () =>
        HttpResponse.json({ ...makeMe(user), addresses: [makeAddress("a-1")] }),
      ),
    );
    renderProfile();
    expect(await screen.findByTestId("user-profile-address-a-1")).toBeInTheDocument();
    expect(screen.getByTestId("user-profile-address-label-a-1")).toHaveTextContent("Дом");
    expect(screen.getByTestId("user-profile-address-line-a-1")).toHaveTextContent("ул. Ленина, 1");
    expect(screen.getByTestId("user-profile-address-city-a-1")).toHaveTextContent("Москва");
    expect(screen.getByTestId("user-profile-address-postal-a-1")).toHaveTextContent("101000");
    expect(screen.getByTestId("user-profile-address-default-a-1")).toHaveTextContent(
      "По умолчанию",
    );
    expect(screen.queryByTestId("user-profile-addresses-empty")).not.toBeInTheDocument();
  });

  it("показывает скелетон во время загрузки", async () => {
    authedClient();
    server.use(
      http.get("/v1/me", async () => {
        const { promise, resolve } = Promise.withResolvers<undefined>();
        setTimeout(() => resolve(undefined), 50);
        await promise;
        return HttpResponse.json(makeMe(makeBuyer()));
      }),
    );
    renderProfile();
    expect(await screen.findByTestId("user-profile-loading")).toBeInTheDocument();
    expect(await screen.findByTestId("user-profile-header-email")).toBeInTheDocument();
  });

  it("показывает ошибку с повтором и повтор загружает данные", async () => {
    authedClient();
    let calls = 0;
    server.use(
      http.get("/v1/me", () => {
        calls += 1;
        if (calls === 1) return HttpResponse.json(makeMe(makeBuyer()));
        return HttpResponse.json({ code: "internal", message: "boom" }, { status: 500 });
      }),
    );
    renderProfile();
    expect(await screen.findByTestId("user-profile-error")).toBeInTheDocument();
    server.use(http.get("/v1/me", () => HttpResponse.json(makeMe(makeBuyer()))));
    await userEvent.setup().click(screen.getByTestId("banner-retry"));
    expect(await screen.findByTestId("user-profile-header-email")).toHaveTextContent(
      "buyer@example.com",
    );
  });
  it("пустые поля профиля показывают прочерк", async () => {
    authedClient();
    const user = makeBuyer();
    server.use(
      http.get("/v1/me", () =>
        HttpResponse.json({
          user,
          profile: {
            ...makeProfile(user.id),
            full_name: "",
            birthdate: undefined,
            avatar_url: undefined,
          },
          cart: makeMe(user).cart,
        }),
      ),
    );
    renderProfile();
    expect(await screen.findByTestId("user-profile-fullname")).toHaveTextContent("—");
    expect(screen.getByTestId("user-profile-birthdate")).toHaveTextContent("—");
    expect(screen.getByTestId("user-profile-avatar")).toHaveAttribute(
      "src",
      "/img/avatar-placeholder.svg",
    );
    expect(screen.getByTestId("user-profile-avatar")).toHaveAttribute("alt", "аватар");
    expect(screen.queryByTestId("user-profile-avatar-empty")).not.toBeInTheDocument();
  });
});

describe("UserProfileView", () => {
  it("показывает список адресов со всеми полями", () => {
    const user = makeBuyer();
    render(
      <MemoryRouter>
        <UserProfileView
          user={user}
          profile={makeProfile(user.id)}
          addresses={[
            makeAddress("a-1"),
            makeAddress("a-2", {
              label: "Офис",
              line: "ул. Примерная, 5",
              city: undefined,
              postal_code: undefined,
              is_default: false,
            }),
          ]}
        />
      </MemoryRouter>,
    );
    expect(screen.getByTestId("user-profile-address-label-a-1")).toHaveTextContent("Дом");
    expect(screen.getByTestId("user-profile-address-line-a-1")).toHaveTextContent("ул. Ленина, 1");
    expect(screen.getByTestId("user-profile-address-city-a-1")).toHaveTextContent("Москва");
    expect(screen.getByTestId("user-profile-address-postal-a-1")).toHaveTextContent("101000");
    expect(screen.getByTestId("user-profile-address-default-a-1")).toHaveTextContent(
      "По умолчанию",
    );
    expect(screen.getByTestId("user-profile-address-label-a-2")).toHaveTextContent("Офис");
    expect(screen.queryByTestId("user-profile-address-default-a-2")).not.toBeInTheDocument();
  });
});

describe("UserProfileView restructure", () => {
  it("header shows avatar, name, email and join date with header testids", () => {
    const user = makeBuyer();
    const profile = makeProfile(user.id);
    render(
      <MemoryRouter>
        <UserProfileView user={user} profile={profile} addresses={[]} />
      </MemoryRouter>,
    );
    expect(screen.getByTestId("user-profile-page")).toBeInTheDocument();
    expect(screen.getByTestId("user-profile-header")).toBeInTheDocument();
    expect(screen.getByTestId("user-profile-avatar-wrap")).toBeInTheDocument();
    expect(screen.getByTestId("user-profile-id")).toBeInTheDocument();
    expect(screen.getByTestId("user-profile-header-name")).toHaveTextContent("Иван Покупателев");
    expect(screen.getByTestId("user-profile-header-email")).toHaveTextContent("buyer@example.com");
    expect(screen.getByTestId("user-profile-header-created")).toHaveTextContent(
      `С нами с ${formatAccountDate(user.created_at)}`,
    );
    expect(screen.getByTestId("user-profile-avatar")).toHaveAttribute(
      "src",
      "https://cdn.example/a.png",
    );
    expect(screen.queryByTestId("user-profile-account")).not.toBeInTheDocument();
    expect(screen.queryByTestId("user-profile-account-title")).not.toBeInTheDocument();
    for (const id of [
      "user-profile-fullname",
      "user-profile-header-email",
      "user-profile-header-created",
    ]) {
      expect(document.querySelectorAll(`[data-testid="${id}"]`)).toHaveLength(1);
    }
  });

  it("shows placeholder image instead of avatar Empty", () => {
    const user = makeBuyer();
    const profile = { ...makeProfile(user.id), avatar_url: undefined };
    render(
      <MemoryRouter>
        <UserProfileView user={user} profile={profile} addresses={[]} />
      </MemoryRouter>,
    );
    const img = screen.getByTestId("user-profile-avatar");
    expect(img).toHaveAttribute("src", "/img/avatar-placeholder.svg");
    expect(img).toHaveAttribute("alt", "аватар");
    expect(screen.getByTestId("user-profile-avatar-wrap")).not.toHaveTextContent("ИП");
    expect(screen.queryByTestId("user-profile-avatar-empty")).not.toBeInTheDocument();
    expect(screen.queryByText("Аватар не загружен.")).not.toBeInTheDocument();
  });

  it("shows placeholder image regardless of name", () => {
    const user = makeBuyer();
    for (const full_name of ["", "Иван"]) {
      const profile = { ...makeProfile(user.id), avatar_url: undefined, full_name };
      const { unmount } = render(
        <MemoryRouter>
          <UserProfileView user={user} profile={profile} addresses={[]} />
        </MemoryRouter>,
      );
      const img = screen.getByTestId("user-profile-avatar");
      expect(img).toHaveAttribute("src", "/img/avatar-placeholder.svg");
      expect(img).toHaveAttribute("alt", "аватар");
      unmount();
    }
  });

  it("profile details use grid rows keeping testid semantics", () => {
    const user = makeBuyer();
    render(
      <MemoryRouter>
        <UserProfileView user={user} profile={makeProfile(user.id)} addresses={[]} />
      </MemoryRouter>,
    );
    for (const row of [
      "user-profile-row-fullname",
      "user-profile-row-birthdate",
      "user-profile-row-age",
    ]) {
      expect(screen.getByTestId(row)).toBeInTheDocument();
    }
    expect(screen.getByTestId("user-profile-fullname")).toHaveTextContent("Иван Покупателев");
    expect(screen.getByTestId("user-profile-birthdate")).toHaveTextContent("1990-01-01");
    expect(screen.getByTestId("user-profile-age")).toHaveTextContent("Возраст подтверждён");
    expect(document.querySelector("dl")).not.toBeInTheDocument();
  });

  it("addresses render as rows with text and default badge", () => {
    const user = makeBuyer();
    render(
      <MemoryRouter>
        <UserProfileView
          user={user}
          profile={makeProfile(user.id)}
          addresses={[makeAddress("a-1")]}
        />
      </MemoryRouter>,
    );
    expect(screen.getByTestId("user-profile-address-a-1")).toBeInTheDocument();
    expect(screen.getByTestId("user-profile-address-text-a-1")).toBeInTheDocument();
    expect(screen.getByTestId("user-profile-address-label-a-1")).toHaveTextContent("Дом");
    expect(screen.getByTestId("user-profile-address-default-a-1")).toHaveTextContent(
      "По умолчанию",
    );
  });
});
