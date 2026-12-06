import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { BrowserRouter } from "react-router";
import { App } from "@/App";
import { SessionProvider } from "@/auth/session";
// oxlint-disable-next-line import/no-unassigned-import -- telemetry registers itself before first render
import "@/telemetry/otel";
// oxlint-disable-next-line import/no-unassigned-import -- side-effect import applies global tokens
import "@/ui/tokens.css";
// oxlint-disable-next-line import/no-unassigned-import -- side-effect import applies global component styles
import "@/ui/components.css";
// oxlint-disable-next-line import/no-unassigned-import -- side-effect import applies the single phone breakpoint sheet
import "@/ui/responsive.css";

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
