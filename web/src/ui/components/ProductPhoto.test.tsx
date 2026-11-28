import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { ProductPhoto } from "@/ui/components/ProductPhoto";

describe("ProductPhoto", () => {
  it("ProductPhoto renders img when url present", () => {
    render(<ProductPhoto kind="wine" name="Вино" url="https://cdn.example/p.png" />);
    expect(screen.getByTestId("product-photo")).toHaveAttribute("src", "https://cdn.example/p.png");
  });

  it("ProductPhoto renders monogram fallback without url", () => {
    render(<ProductPhoto kind="wine" name="Вино" />);
    const fallback = screen.getByTestId("product-photo-fallback");
    expect(fallback).toHaveTextContent("В");
    expect(fallback).toHaveAttribute("aria-label", "Вино");
  });

  it("ProductPhoto renders monogram fallback on img load error", () => {
    render(<ProductPhoto kind="wine" name="Вино" url="https://cdn.example/dead.png" />);
    fireEvent.error(screen.getByTestId("product-photo"));
    const fallback = screen.getByTestId("product-photo-fallback");
    expect(fallback).toHaveTextContent("В");
    expect(fallback).toHaveAttribute("aria-label", "Вино");
  });
});
