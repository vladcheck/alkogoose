import { render, screen } from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router";
import { describe, expect, it } from "vitest";
import { NotFoundPage } from "@/routes/public/NotFoundPage";

function renderNotFound(): void {
  render(
    <MemoryRouter initialEntries={["/nope"]}>
      <Routes>
        <Route path="*" element={<NotFoundPage />} />
      </Routes>
    </MemoryRouter>,
  );
}

describe("NotFoundPage", () => {
  it("показывает заголовок и ссылку на главную", () => {
    renderNotFound();
    expect(screen.getByText("Страница не найдена")).toBeInTheDocument();
    const link = screen.getByRole("link", { name: "На главную" });
    expect(link).toHaveAttribute("href", "/");
  });
});
