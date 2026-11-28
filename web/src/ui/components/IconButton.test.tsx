import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { Plus } from "lucide-react";
import { describe, expect, it, vi } from "vitest";
import { IconButton } from "@/ui/components/IconButton";

describe("IconButton", () => {
  it("renders icon with accessible label", () => {
    render(
      <IconButton label="Добавить в корзину" data-testid="add">
        <Plus size={20} aria-hidden="true" />
      </IconButton>,
    );
    expect(screen.getByRole("button", { name: "Добавить в корзину" })).toBeInTheDocument();
  });

  it("fires click when enabled", async () => {
    const user = userEvent.setup();
    const onClick = vi.fn<() => void>();
    render(
      <IconButton label="Добавить" onClick={onClick} data-testid="add">
        <Plus size={20} aria-hidden="true" />
      </IconButton>,
    );
    await user.click(screen.getByTestId("add"));
    expect(onClick).toHaveBeenCalledTimes(1);
  });

  it("blocks click when disabled", async () => {
    const user = userEvent.setup();
    const onClick = vi.fn<() => void>();
    render(
      <IconButton label="Добавить" disabled onClick={onClick} data-testid="add">
        <Plus size={20} aria-hidden="true" />
      </IconButton>,
    );
    expect(screen.getByTestId("add")).toBeDisabled();
    await user.click(screen.getByTestId("add"));
    expect(onClick).not.toHaveBeenCalled();
  });

  it("shows loading spinner, aria-busy, disabled", () => {
    const onClick = vi.fn<() => void>();
    render(
      <IconButton label="Добавить" loading onClick={onClick} data-testid="add">
        <Plus size={20} aria-hidden="true" />
      </IconButton>,
    );
    const btn = screen.getByTestId("add");
    expect(btn).toBeDisabled();
    expect(btn).toHaveAttribute("aria-busy", "true");
    expect(screen.getByTestId("button-spinner")).toBeInTheDocument();
  });
});
