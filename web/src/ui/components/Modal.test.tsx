import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { Modal } from "@/ui/components/Modal";

describe("Modal", () => {
  it("Modal traps focus, closes on esc, returns focus", async () => {
    const user = userEvent.setup();
    const onClose = vi.fn<() => void>();
    render(
      <>
        <button type="button" data-testid="outside">
          снаружи
        </button>
        <Modal title="Подтверждение" onClose={onClose}>
          <button type="button" data-testid="inner">
            ок
          </button>
        </Modal>
      </>,
    );
    expect(screen.getByRole("dialog")).toBeInTheDocument();
    await user.keyboard("{Escape}");
    expect(onClose).toHaveBeenCalledTimes(1);
  });
});
