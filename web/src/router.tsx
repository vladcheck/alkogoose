import { Route, Routes } from "react-router";
import type { ReactNode } from "react";
import { RequireAdmin } from "./auth/guards";
import { AdminOrdersPage } from "./routes/admin/AdminOrdersPage";
import { AdminProductsPage } from "./routes/admin/AdminProductsPage";
import { AdminUsersPage } from "./routes/admin/AdminUsersPage";
import { AdminLayout, SiteLayout } from "./ui/layout";

function stub(testid: string): () => ReactNode {
  return () => <div data-testid={testid} />;
}

function admin(Page: () => ReactNode): () => ReactNode {
  return function AdminPage(): ReactNode {
    return (
      <RequireAdmin>
        <Page />
      </RequireAdmin>
    );
  };
}
export const routes = [
  { path: "/", element: stub("page-catalog") },
  { path: "/product/:id", element: stub("page-product") },
  { path: "/vibe", element: stub("page-vibe") },
  { path: "/login", element: stub("page-login") },
  { path: "/register", element: stub("page-register") },
  { path: "/cart", element: stub("page-cart") },
  { path: "/checkout", element: stub("page-checkout") },
  { path: "/orders", element: stub("page-orders") },
  { path: "/orders/:id", element: stub("page-order") },
  { path: "/me", element: stub("page-profile") },
  { path: "/admin/users", element: admin(AdminUsersPage) },
  { path: "/admin/products", element: admin(AdminProductsPage) },
  { path: "/admin/orders", element: admin(AdminOrdersPage) },
  { path: "*", element: stub("page-not-found") },
];

export function AppRouter(): ReactNode {
  return (
    <Routes>
      <Route element={<SiteLayout />}>
        {routes
          .filter((r) => !r.path.startsWith("/admin"))
          .map((r) => {
            const El = r.element;
            return <Route key={r.path} path={r.path} element={<El />} />;
          })}
      </Route>
      <Route path="/admin" element={<AdminLayout />}>
        {routes
          .filter((r) => r.path.startsWith("/admin"))
          .map((r) => {
            const El = r.element;
            return (
              <Route
                key={r.path}
                path={r.path.replace(/^\/admin\//, "")}
                element={<El />}
              />
            );
          })}
      </Route>
    </Routes>
  );
}
