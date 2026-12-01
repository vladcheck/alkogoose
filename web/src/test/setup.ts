// oxlint-disable-next-line import/no-unassigned-import -- side-effect import registers jest-dom matchers
import "@testing-library/jest-dom/vitest";
import { afterAll, afterEach, beforeAll } from "vitest";
import { cleanup } from "@testing-library/react";
import { resetServerState, server } from "@/test/handlers";

function ensureLocalStorage(): void {
  if (typeof localStorage !== "undefined" && typeof localStorage.clear === "function") return;
  const store = new Map<string, string>();
  Object.defineProperty(globalThis, "localStorage", {
    value: {
      getItem: (k: string): string | null => store.get(k) ?? null,
      setItem: (k: string, v: string): void => {
        store.set(k, v);
      },
      removeItem: (k: string): void => {
        store.delete(k);
      },
      clear: (): void => {
        store.clear();
      },
      key: (i: number): string | null => [...store.keys()][i] ?? null,
      get length(): number {
        return store.size;
      },
    },
    configurable: true,
    writable: true,
  });
}

beforeAll(() => {
  ensureLocalStorage();
  server.listen({ onUnhandledFrame: "error" });
});
afterEach(() => {
  resetServerState();
  server.resetHandlers();
  cleanup();
  localStorage.clear();
});
afterAll(() => server.close());
