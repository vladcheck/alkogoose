import { Navigate, useLocation } from "react-router";
import type { ReactNode } from "react";
import { useSession } from "./session";

export function RequireAuth({ children }: { children: ReactNode }): ReactNode {
  const { status } = useSession();
  const location = useLocation();
  if (status === "loading") return <div data-testid="auth-loading" />;
  if (status === "guest") {
    return (
      <Navigate
        to={`/login?next=${encodeURIComponent(location.pathname)}`}
        replace
      />
    );
  }
  return <>{children}</>;
}

export function RequireAdmin({ children }: { children: ReactNode }): ReactNode {
  const { status } = useSession();
  const location = useLocation();
  if (status === "loading") return <div data-testid="auth-loading" />;
  if (status === "guest") {
    return (
      <Navigate
        to={`/login?next=${encodeURIComponent(location.pathname)}`}
        replace
      />
    );
  }
  if (status !== "admin") {
    return <Navigate to="/?notice=forbidden" replace />;
  }
  return <>{children}</>;
}
