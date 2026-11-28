import { readFileSync } from "node:fs";
import { join } from "node:path";
import { render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { CatalogFilters, type CatalogFilterValues } from "@/ui/catalog";

// jsdom has no layout engine, so pixel sizes are unassertable here. Instead this
// guards the sizing contract structurally: both action buttons must reach the
// browser with identical sizing hooks (same element, same size, no inline style
// overrides), leaving the single page-scoped `.filter-actions > button` rule as
// the only sizing authority — tone (variant) is the sole allowed difference.
const EMPTY_VALUES: CatalogFilterValues = {
  kind: "",
  brand: "",
  min_price: "",
  max_price: "",
  min_abv: "",
  max_abv: "",
  min_vintage: "",
  max_vintage: "",
  q: "",
};

function renderFilters(): { apply: HTMLElement; reset: HTMLElement } {
  render(
    <CatalogFilters
      values={EMPTY_VALUES}
      onChange={vi.fn<(patch: Record<string, string>) => void>()}
      onReset={vi.fn<() => void>()}
    />,
  );
  return { apply: screen.getByTestId("filter-apply"), reset: screen.getByTestId("filter-reset") };
}

// Read the sheets as text: `?raw` CSS imports resolve to "" under this vitest
// setup, and jsdom cannot evaluate the cascade anyway, so assert structure
// (one shared sizing block, no per-button overrides) rather than computed layout.
const uiDir = join(import.meta.dirname);
const componentCss = readFileSync(join(uiDir, "components.css"), "utf8").replace(
  /\/\*[\s\S]*?\*\//g,
  "",
);
const responsiveCss = readFileSync(join(uiDir, "responsive.css"), "utf8").replace(
  /\/\*[\s\S]*?\*\//g,
  "",
);

describe("catalog filter action buttons share one sizing path", () => {
  it("renders both buttons without inline style overrides", () => {
    const { apply, reset } = renderFilters();
    expect(apply.tagName).toBe("BUTTON");
    expect(reset.tagName).toBe("BUTTON");
    expect(apply).not.toHaveAttribute("style");
    expect(reset).not.toHaveAttribute("style");
  });

  it("differs in tone only: same size hook, primary vs secondary variant", () => {
    const { apply, reset } = renderFilters();
    expect(apply).toHaveAttribute("data-size", "md");
    expect(reset).toHaveAttribute("data-size", "md");
    expect(apply).toHaveAttribute("data-variant", "primary");
    expect(reset).toHaveAttribute("data-variant", "secondary");
    expect(apply.className).toBe(reset.className);
  });

  it("sizes both buttons from a single shared page-scoped rule", () => {
    const sheets = [componentCss, responsiveCss];
    // No per-button or per-variant sizing escape hatches anywhere.
    for (const css of sheets) {
      expect(css).not.toContain("filter-apply");
      expect(css).not.toContain("filter-reset");
    }
    const blocks =
      componentCss.match(
        /\[data-testid="catalog-filters"\]\s*\.filter-actions\s*>\s*button\s*\{[^}]*\}/g,
      ) ?? [];
    expect(blocks).toHaveLength(1);
    const [block] = blocks;
    if (!block) throw new Error("expected shared filter-actions button rule");
    for (const prop of [
      "flex:",
      "height:",
      "box-sizing:",
      "padding:",
      "font-size:",
      "border-radius:",
    ]) {
      expect(block).toContain(prop);
    }
  });
});
