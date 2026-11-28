import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { Pagination } from "@/ui/components/Pagination";

describe("Pagination", () => {
  it("Pagination disables edges and calls onChange", async () => {
    const user = userEvent.setup();
    const onChange = vi.fn<() => void>();
    render(<Pagination page={1} pageSize={20} total={60} onChange={onChange} />);
    expect(screen.getByTestId("pagination-prev")).toBeDisabled();
    await user.click(screen.getByTestId("pagination-next"));
    expect(onChange).toHaveBeenCalledWith(2);
  });
});
