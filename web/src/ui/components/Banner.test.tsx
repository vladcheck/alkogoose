import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { Banner } from "@/ui/components/Banner";

describe("Banner", () => {
  it("Banner shows message with retry", async () => {
    const user = userEvent.setup();
    const onRetry = vi.fn<() => void>();
    render(<Banner tone="error" message="упало" onRetry={onRetry} />);
    expect(screen.getByRole("alert")).toHaveTextContent("упало");
    await user.click(screen.getByTestId("banner-retry"));
    expect(onRetry).toHaveBeenCalledTimes(1);
  });
});
