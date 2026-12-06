import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import * as Sentry from "@sentry/react";
import { BrowserRouter } from "react-router";
import { App } from "@/App";
import { SessionProvider } from "@/auth/session";
import { AppErrorBoundary } from "@/telemetry/errorBoundary";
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

const container = document.getElementById("root");
if (!container) throw new Error("#root not found");

// React 19 root error hooks (docs §Capture React Errors): each hook routes
// through Sentry's reactErrorHandler, so every render error reaches Sentry
// whether or not a boundary caught it. console.error keeps React's default
// dev visibility of the two crashing-hook paths. Errors caught by the
// AppErrorBoundary fire BOTH its built-in capture and onCaughtError — the
// SDK's default Dedupe integration drops the duplicate event (same message
// and stack), so each error is reported once.
const root = createRoot(container, {
  onUncaughtError: Sentry.reactErrorHandler((error, errorInfo) => {
    console.error(error, errorInfo.componentStack);
  }),
  onCaughtError: Sentry.reactErrorHandler((error, errorInfo) => {
    console.error(error, errorInfo.componentStack);
  }),
  onRecoverableError: Sentry.reactErrorHandler(),
});

root.render(
  <StrictMode>
    <AppErrorBoundary>
      <BrowserRouter>
        <SessionProvider>
          <App />
        </SessionProvider>
      </BrowserRouter>
    </AppErrorBoundary>
  </StrictMode>,
);
