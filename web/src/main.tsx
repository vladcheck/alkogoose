import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { BrowserRouter } from "react-router";
import { App } from "@/App";
import { SessionProvider } from "@/auth/session";
import { initFromConfig } from "@/telemetry/otel";
// oxlint-disable-next-line import/no-unassigned-import -- side-effect import applies global tokens
import "@/ui/tokens.css";
// oxlint-disable-next-line import/no-unassigned-import -- side-effect import applies global component styles
import "@/ui/components.css";
// oxlint-disable-next-line import/no-unassigned-import -- side-effect import applies the single phone breakpoint sheet
import "@/ui/responsive.css";

// Telemetry init completes before the first render so the app's initial
// /v1 fetches already carry traceparent (module: src/telemetry/otel.ts).
// Resolves to a no-op when the config route fails — never blocks the app.
await initFromConfig();

const root = document.getElementById("root");
if (!root) throw new Error("#root not found");

createRoot(root).render(
  <StrictMode>
    <BrowserRouter>
      <SessionProvider>
        <App />
      </SessionProvider>
    </BrowserRouter>
  </StrictMode>,
);
