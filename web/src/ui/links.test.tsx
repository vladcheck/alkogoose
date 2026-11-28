import { readFileSync } from "node:fs";
import { join } from "node:path";
import { describe, expect, it } from "vitest";

// Read the sheet as text: `?raw` CSS imports resolve to "" under this vitest
// setup, and jsdom cannot evaluate the cascade anyway, so assert structure
// (a global no-underline base with no competing underline rule) rather than
// computed decoration.
const css = readFileSync(join(import.meta.dirname, "components.css"), "utf8").replace(
  /\/\*[\s\S]*?\*\//g,
  "",
);

describe("global link decoration", () => {
  it("removes underlines from all links, including hover", () => {
    const base = css.match(/(^|\})\s*a\s*\{[^}]*\}/g) ?? [];
    expect(base).toHaveLength(1);
    expect(base[0]).toContain("text-decoration: none");
    const hover = css.match(/(^|\})\s*a:hover\s*\{[^}]*\}/g) ?? [];
    expect(hover).toHaveLength(1);
    expect(hover[0]).toContain("text-decoration: none");
    expect(hover[0]).not.toContain("underline;");
  });

  it("uses no !important in the global link rules", () => {
    const base = css.match(/(^|\})\s*a\s*\{[^}]*\}/g) ?? [];
    const hover = css.match(/(^|\})\s*a:hover\s*\{[^}]*\}/g) ?? [];
    for (const block of [...base, ...hover]) {
      expect(block).not.toContain("!important");
    }
  });
});
