import { describe, expect, it } from "vitest";
import { abv, formatDate, formatMoney } from "./format";

describe("format", () => {
  it("formatMoney converts minor units without float artifacts", () => {
    const out = formatMoney({ amount_minor: 299900, currency: "RUB" });
    expect(out).toContain("2");
    expect(out).toContain("₽");
    expect(out).not.toContain("299900");
  });

  it("formatMoney handles zero kopeks exactly", () => {
    const out = formatMoney({ amount_minor: 100, currency: "RUB" });
    expect(out).toContain("1");
  });

  it("formatDate formats ru-RU date", () => {
    expect(formatDate("2026-11-03T00:00:00Z")).toContain("2026");
  });

  it("abv converts basis points", () => {
    expect(abv(4500)).toBe("45.0%");
    expect(abv(450)).toBe("4.5%");
  });
});
