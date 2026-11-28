import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { MemoryRouter, Route, Routes } from "react-router";
import { beforeEach, describe, expect, it } from "vitest";
import { createClient } from "@/api/client";
import { setTestClient, SessionProvider } from "@/auth/session";
import { server } from "@/test/handlers";
import { VibePage } from "@/routes/public/VibePage";

function renderVibe(): void {
  render(
    <MemoryRouter initialEntries={["/vibe"]}>
      <SessionProvider>
        <Routes>
          <Route path="/vibe" element={<VibePage />} />
        </Routes>
      </SessionProvider>
    </MemoryRouter>,
  );
}

describe("VibePage", () => {
  beforeEach(() => {
    setTestClient(createClient({ baseUrl: "/v1", getAccess: () => "t", getRefresh: () => "r" }));
  });

  it("рекомендации с оценкой и поводом", async () => {
    const user = userEvent.setup();
    renderVibe();
    await waitFor(() => expect(screen.getByTestId("vibe-form")).toBeInTheDocument());
    await user.type(screen.getByTestId("vibe-text"), "уютный вечер у камина");
    await user.click(screen.getByRole("button", { name: "Подобрать" }));
    await waitFor(() => expect(screen.getByTestId("vibe-results")).toBeInTheDocument());
    expect(screen.getAllByTestId("vibe-card").length).toBeGreaterThan(0);
    expect(screen.getAllByTestId("vibe-score").length).toBeGreaterThan(0);
  });

  it("пустая выдача даёт подсказку", async () => {
    server.use(
      http.post("/v1/vibe/recommendations", () =>
        HttpResponse.json({ items: [], request_id: "req-empty" }),
      ),
    );
    const user = userEvent.setup();
    renderVibe();
    await user.type(screen.getByTestId("vibe-text"), "что-то редкое");
    await user.click(screen.getByRole("button", { name: "Подобрать" }));
    await waitFor(() => expect(screen.getByTestId("vibe-empty-hint")).toBeInTheDocument());
  });

  it("ошибка показывает баннер", async () => {
    server.use(
      http.post("/v1/vibe/recommendations", () =>
        HttpResponse.json({ code: "internal", message: "вайб сломался" }, { status: 500 }),
      ),
    );
    const user = userEvent.setup();
    renderVibe();
    await user.type(screen.getByTestId("vibe-text"), "вечер");
    await user.click(screen.getByRole("button", { name: "Подобрать" }));
    await waitFor(() => expect(screen.getByRole("alert")).toHaveTextContent("вайб сломался"));
  });

  it("валидация пустого запроса", async () => {
    const user = userEvent.setup();
    renderVibe();
    await user.click(screen.getByRole("button", { name: "Подобрать" }));
    expect(await screen.findByTestId("vibe-error")).toHaveTextContent(/опишите/i);
  });

  it("показывает подсказку про русский и английский", async () => {
    renderVibe();
    expect(await screen.findByTestId("vibe-lang-hint")).toHaveTextContent(/русские и английские/);
  });
  it("уточнение дописывает текст и переспрашивает", async () => {
    const user = userEvent.setup();
    renderVibe();
    await user.type(screen.getByTestId("vibe-text"), "вечер");
    await user.click(screen.getByRole("button", { name: "Подобрать" }));
    await waitFor(() => expect(screen.getByTestId("vibe-results")).toBeInTheDocument());
    await user.type(screen.getByTestId("vibe-followup"), "послаще");
    await user.click(screen.getByRole("button", { name: "Уточнить" }));
    await waitFor(() => expect(screen.getByTestId("vibe-results")).toBeInTheDocument());
    expect(screen.getByTestId<HTMLTextAreaElement>("vibe-text").value).toContain("послаще");
  });
  it("page wrapper и row-хуки для стилизации", async () => {
    renderVibe();
    expect(await screen.findByTestId("vibe-page")).toBeInTheDocument();
    expect(await screen.findByTestId("vibe-kind-row-wine")).toBeInTheDocument();
    await waitFor(() => expect(screen.getByTestId("vibe-occasion-row-dinner")).toBeInTheDocument());
  });

  it("price label и placeholder по спеке", async () => {
    renderVibe();
    expect(await screen.findByText("МАКСИМАЛЬНАЯ ЦЕНА (₽)")).toBeInTheDocument();
    expect(screen.getByTestId("vibe-max-price")).toHaveAttribute("placeholder", "Например: 5000");
  });
});
