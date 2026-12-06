// App-level error boundary (ticket #72, ADR-0004): catches render crashes
// below it and renders the app's own error Banner as the fallback. The
// Sentry SDK's ErrorBoundary reports through its built-in capture
// (componentDidCatch → captureReactException, mechanism
// auto.function.react.error_boundary) — no manual captureException here,
// which is also what keeps boundary-caught errors from being reported
// twice in React 19: the root option onCaughtError fires for the same
// error (main.tsx), and the SDK's default Dedupe integration drops that
// duplicate event (same message + stack).
import { ErrorBoundary } from "@sentry/react";
import type { ReactNode } from "react";
import { Banner } from "@/ui/components";

/** AppErrorBoundary guards the whole app tree below it. */
export function AppErrorBoundary({ children }: { children: ReactNode }): ReactNode {
  return (
    <ErrorBoundary
      // A render crash rarely recovers in place, so retry means a page
      // reload (Banner's Повторить button).
      fallback={
        <Banner
          tone="error"
          message="Что-то пошло не так. Перезагрузите страницу, чтобы продолжить."
          onRetry={() => window.location.reload()}
        />
      }
    >
      {children}
    </ErrorBoundary>
  );
}
