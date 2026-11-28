import path from "node:path";
import react from "@vitejs/plugin-react";
import { defineConfig } from "vite";

const dirname = import.meta.dirname;

export default defineConfig({
  plugins: [react()],
  resolve: { alias: { "@": path.join(dirname, "src") } },
  server: {
    proxy: {
      "/v1": { target: process.env.VITE_API_TARGET ?? "http://localhost:8080", changeOrigin: true },
    },
  },
});
