import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { MemoryRouter, Route, Routes } from "react-router";
import { describe, expect, it } from "vitest";
import { createClient } from "@/api/client";
import { RequireAuth } from "@/auth/guards";
import { setTestClient, SessionProvider } from "@/auth/session";
import { server } from "@/test/handlers";
import {
  makeAddress,
  makeBuyer,
  makeMe,
  makeMediaConfirm,
  makeProfile,
  makeUpload,
} from "@/test/factories";
import { ProfilePage } from "@/routes/private/ProfilePage";

function authed(): void {
  localStorage.setItem(
    "alkogoose.session.v1",
    JSON.stringify({ access_token: "a", refresh_token: "r" }),
  );
  server.use(http.get("/v1/me", () => HttpResponse.json(makeMe(makeBuyer()))));
  setTestClient(createClient({ baseUrl: "/v1", getAccess: () => "a", getRefresh: () => "r" }));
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

/** React-dropzone читает файлы дропа из dataTransfer.items (file-selector), не из .files. */
function dropDataTransfer(files: File[]): object {
  return {
    dataTransfer: {
      files,
      items: files.map((file) => ({ kind: "file", type: file.type, getAsFile: () => file })),
      types: ["Files"],
    },
  };
}

describe("ProfilePage", () => {
  it("renders user block and profile form", async () => {
    authed();
    renderProfile();
    expect(await screen.findByTestId("profile-form")).toBeInTheDocument();
    expect(await screen.findByText("buyer@example.com")).toBeInTheDocument();
  });

  it("never renders user roles in buyer-facing UI", async () => {
    authed();
    renderProfile();
    await screen.findByTestId("profile-form");
    expect(screen.queryByText("Роли")).not.toBeInTheDocument();
    expect(screen.queryByText("buyer")).not.toBeInTheDocument();
  });

  it("renders account creation date formatted, not raw ISO", async () => {
    authed();
    renderProfile();
    await screen.findByTestId("profile-form");
    expect(await screen.findByText("С нами с 1 января 2026")).toBeInTheDocument();
    expect(screen.queryByText("2026-01-01T00:00:00Z")).not.toBeInTheDocument();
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
      http.patch("/v1/me", () => HttpResponse.json({ ...makeProfile(), full_name: "Новое Имя" })),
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
        HttpResponse.json(makeMediaConfirm(String(params["id"]))),
      ),
      http.patch("/v1/me", () =>
        HttpResponse.json({ ...makeProfile(), avatar_url: "https://cdn.example/m.png" }),
      ),
    );
    const file = new File(["x"], "ava.png", { type: "image/png" });
    await user.upload(screen.getByLabelText("Аватар"), file);
    expect(await screen.findByRole("img", { name: "Аватар" })).toBeInTheDocument();
  });

  it("uploads avatar bytes via PUT before confirm", async () => {
    const user = userEvent.setup();
    authed();
    renderProfile();
    await screen.findByTestId("avatar-upload");
    let putBytes: ArrayBuffer | null = null;
    let putContentType: string | null = null;
    server.use(
      http.post("/v1/uploads", () => HttpResponse.json(makeUpload(), { status: 201 })),
      http.put("/v1/uploads/:id/blob", async ({ request }) => {
        putBytes = await request.arrayBuffer();
        putContentType = request.headers.get("content-type");
        return new HttpResponse(null, { status: 204 });
      }),
      http.post("/v1/uploads/:id/confirm", ({ params }) =>
        HttpResponse.json(makeMediaConfirm(String(params["id"]))),
      ),
      http.patch("/v1/me", () =>
        HttpResponse.json({ ...makeProfile(), avatar_url: "https://cdn.example/m.png" }),
      ),
    );
    const file = new File(["bytes"], "ava.png", { type: "image/png" });
    await user.upload(screen.getByLabelText("Аватар"), file);
    expect(await screen.findByRole("img", { name: "Аватар" })).toHaveAttribute(
      "src",
      "https://cdn.example/m.png",
    );
    expect(putContentType).toBe("image/png");
    const bytes = putBytes as ArrayBuffer | null;
    expect(bytes ? new TextDecoder().decode(bytes) : null).toBe("bytes");
  });

  it("stays on upload step on confirm conflict without patching", async () => {
    const user = userEvent.setup();
    authed();
    renderProfile();
    await screen.findByTestId("avatar-upload");
    let patched = false;
    server.use(
      http.post("/v1/uploads", () => HttpResponse.json(makeUpload(), { status: 201 })),
      http.put("/v1/uploads/:id/blob", () => new HttpResponse(null, { status: 204 })),
      http.post("/v1/uploads/:id/confirm", () =>
        HttpResponse.json({ code: "conflict", message: "Нет загруженных данных" }, { status: 409 }),
      ),
      http.patch("/v1/me", () => {
        patched = true;
        return HttpResponse.json(makeProfile());
      }),
    );
    const file = new File(["x"], "ava.png", { type: "image/png" });
    await user.upload(screen.getByLabelText("Аватар"), file);
    expect(await screen.findByText("Нет загруженных данных")).toBeInTheDocument();
    expect(screen.getByRole("img", { name: "Аватар" })).toHaveAttribute(
      "src",
      "https://cdn.example/a.png",
    );
    expect(patched).toBe(false);
  });

  it("rejects avatar larger than 5MiB before upload", async () => {
    const user = userEvent.setup();
    authed();
    renderProfile();
    await screen.findByTestId("avatar-upload");
    let created = false;
    server.use(
      http.post("/v1/uploads", () => {
        created = true;
        return HttpResponse.json(makeUpload(), { status: 201 });
      }),
    );
    const big = new File([new Uint8Array(5 * 1024 * 1024 + 1)], "big.png", {
      type: "image/png",
    });
    await user.upload(screen.getByLabelText("Аватар"), big);
    expect(await screen.findByText("Файл слишком большой (максимум 5 МБ)")).toBeInTheDocument();
    expect(created).toBe(false);
  });

  it("shows avatar block directly under the heading, ahead of the edit form", async () => {
    authed();
    renderProfile();
    await screen.findByTestId("avatar-upload");
    const heading = await screen.findByRole("heading", { name: "Профиль" });
    const avatar = screen.getByTestId("avatar-upload");
    const form = screen.getByTestId("profile-form");
    expect(heading.compareDocumentPosition(avatar) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(avatar.compareDocumentPosition(form) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
  });

  it("uploads a dropped file via the dropzone", async () => {
    authed();
    renderProfile();
    await screen.findByTestId("avatar-upload");
    server.use(
      http.post("/v1/uploads", () => HttpResponse.json(makeUpload(), { status: 201 })),
      http.post("/v1/uploads/:id/confirm", ({ params }) =>
        HttpResponse.json(makeMediaConfirm(String(params["id"]))),
      ),
      http.patch("/v1/me", () =>
        HttpResponse.json({ ...makeProfile(), avatar_url: "https://cdn.example/m.png" }),
      ),
    );
    const file = new File(["x"], "ava.png", { type: "image/png" });
    const dropzone = await screen.findByTestId("avatar-dropzone");
    fireEvent.drop(dropzone, dropDataTransfer([file]));
    await waitFor(() =>
      expect(screen.getByRole("img", { name: "Аватар" })).toHaveAttribute(
        "src",
        "https://cdn.example/m.png",
      ),
    );
  });

  it("rejects a dropped oversized file with the friendly error", async () => {
    authed();
    renderProfile();
    await screen.findByTestId("avatar-upload");
    let created = false;
    server.use(
      http.post("/v1/uploads", () => {
        created = true;
        return HttpResponse.json(makeUpload(), { status: 201 });
      }),
    );
    const big = new File([new Uint8Array(5 * 1024 * 1024 + 1)], "big.png", {
      type: "image/png",
    });
    const dropzone = await screen.findByTestId("avatar-dropzone");
    fireEvent.drop(dropzone, dropDataTransfer([big]));
    expect(await screen.findByText("Файл слишком большой (максимум 5 МБ)")).toBeInTheDocument();
    expect(created).toBe(false);
  });

  it("shows drag-active hint text while dragging over the dropzone", async () => {
    authed();
    renderProfile();
    const dropzone = await screen.findByTestId("avatar-dropzone");
    const file = new File(["x"], "ava.png", { type: "image/png" });
    fireEvent.dragEnter(dropzone, dropDataTransfer([file]));
    expect(await within(dropzone).findByText("Отпустите файл")).toBeInTheDocument();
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
