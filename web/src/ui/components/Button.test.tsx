import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { Button } from "@/ui/components/Button";

describe("Button", () => {
  it("Button shows loading spinner, aria-busy, disabled", async () => {
    const onClick = vi.fn<() => void>();
    render(
      <Button loading onClick={onClick} data-testid="btn">
        Купить
      </Button>,
    );
    const btn = screen.getByTestId("btn");
    expect(btn).toBeDisabled();
    expect(btn).toHaveAttribute("aria-busy", "true");
    expect(screen.getByTestId("button-spinner")).toBeInTheDocument();
  });

  it("Button fires click when enabled", async () => {
    const user = userEvent.setup();
    const onClick = vi.fn<() => void>();
    render(
      <Button onClick={onClick} data-testid="btn">
        Купить
      </Button>,
    );
    await user.click(screen.getByTestId("btn"));
    expect(onClick).toHaveBeenCalledTimes(1);
  });
});
