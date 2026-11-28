import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { Table } from "@/ui/components/Table";

describe("Table", () => {
  it("Table renders typed rows with sticky header", () => {
    render(
      <Table
        data-testid="t"
        columns={[
          { key: "n", header: "Название", render: (r): string => r.name },
          { key: "p", header: "Цена", render: (r): string => r.price, numeric: true },
        ]}
        rows={[{ id: "1", name: "Виски", price: "100 ₽" }]}
      />,
    );
    expect(screen.getByText("Виски")).toBeInTheDocument();
    expect(document.querySelector("thead")).not.toHaveAttribute("style");
    expect(screen.getByText("Цена")).toHaveAttribute("data-numeric", "true");
  });
});
