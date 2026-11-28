import { readFileSync } from "node:fs";
import { join } from "node:path";
import { describe, expect, it } from "vitest";
// Read the sheet as text: `?raw` CSS imports resolve to "" under this vitest
// setup, and jsdom cannot evaluate media queries anyway, so assert structure
// (one breakpoint block, full hook coverage) rather than computed layout.
// (Comments are stripped first: the header comment itself names the breakpoint.)
const css = readFileSync(join(import.meta.dirname, "responsive.css"), "utf8").replace(
  /\/\*[\s\S]*?\*\//g,
  "",
);

/**
 * Structural guard for the phone adaptation: exactly ONE viewport rule lives in the shared sheet,
 * and it names every page hook.
 */
const HOOKS = [
  "site-layout",
  "catalog-page",
  "catalog-filters",
  "catalog-filter-button",
  "catalog-filter-drawer",
  "catalog-grid",
  "product-card",
  "pagination",
  "product-meta",
  "product-purchase",
  "add-to-cart",
  "cart-stepper",
  "cart-actions",
  "cart-summary",
  "checkout-page",
  "checkout-address-row",
  "checkout-pay-row",
  "vibe-page",
  "vibe-kinds",
  "vibe-refine",
  "user-profile-page",
  "user-profile-header",
  "user-profile-row-",
  "order-detail",
  "admin-layout",
  "admin-order-lookup",
  "modal-overlay",
  "toast-list",
];

describe("phone responsive sheet", () => {
  it("defines exactly one viewport breakpoint block", () => {
    const blocks = css.match(/@media\s*\([^)]*\)/g) ?? [];
    expect(blocks).toHaveLength(1);
    expect(blocks[0]).toContain("max-width: 600px");
  });

  it("covers every page hook", () => {
    const missing = HOOKS.filter((hook) => !css.includes(hook));
    expect(missing).toEqual([]);
  });

  it("only redefines tokens inside the breakpoint", () => {
    const before = css.slice(0, css.indexOf("@media"));
    expect(before).not.toContain("--sp-");
    expect(before).not.toContain("--step-");
  });
});

describe("phone catalog grid", () => {
  it("keeps a two-column floor so 150px cards fit a 320px viewport", () => {
    expect(css).toMatch(/\[data-testid="catalog-grid"\][\s\S]*?repeat\(2,\s*minmax\(0,\s*1fr\)\)/);
    expect(css).toContain("product-card");
  });

  it("drawer replaces the inline sidebar instead of duplicating it", () => {
    expect(css).toContain("catalog-filter-button");
    expect(css).toContain("catalog-filter-drawer");
    expect(css).toContain("translateX(-100%)");
  });
});
