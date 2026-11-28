import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { TextInput } from "@/ui/components/TextInput";

describe("TextInput", () => {
  it("TextInput shows error only after touch", () => {
    const { rerender } = render(<TextInput label="Email" error="неверный" data-testid="email" />);
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    rerender(<TextInput label="Email" error="неверный" touched data-testid="email" />);
    expect(screen.getByRole("alert")).toHaveTextContent("неверный");
    expect(screen.getByTestId("email")).toHaveAttribute("aria-invalid", "true");
  });
});
