import path from "node:path";
import { defineConfig } from "vitest/config";
import react from "@vitejs/plugin-react";

const dirname = import.meta.dirname;
export default defineConfig({
  plugins: [react()],
  resolve: { alias: { "@": path.join(dirname, "src") } },
  test: {
    environment: "jsdom",
    isolate: false,
    setupFiles: ["./src/test/setup.ts"],
    exclude: ["e2e/**", "node_modules/**"],
    coverage: { include: ["src/api/**/*.ts", "src/auth/**/*.{ts,tsx}", "src/ui/**/*.ts*"] },
  },
});
