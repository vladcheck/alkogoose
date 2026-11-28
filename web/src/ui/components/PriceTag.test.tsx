import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { PriceTag } from "@/ui/components/PriceTag";

describe("PriceTag", () => {
  it("PriceTag formats money", () => {
    render(<PriceTag money={{ amount_minor: 299900, currency: "RUB" }} data-testid="price" />);
    expect(screen.getByTestId("price")).not.toHaveTextContent("299900");
  });
});
