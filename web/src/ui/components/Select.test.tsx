import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { Select } from "@/ui/components/Select";

describe("Select", () => {
  it("Select renders options with label", () => {
    render(<Select label="Слот" options={[{ value: "a", label: "Утро" }]} data-testid="slot" />);
    expect(screen.getByLabelText("Слот")).toBeInTheDocument();
    expect(screen.getByRole("option", { name: "Утро" })).toBeInTheDocument();
  });
});
