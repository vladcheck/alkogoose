import { Route, Routes } from "react-router";
import type { ReactNode } from "react";
import { RequireAdmin } from "./auth/guards";
import { AdminOrdersPage } from "./routes/admin/AdminOrdersPage";
import { AdminProductsPage } from "./routes/admin/AdminProductsPage";
import { AdminUsersPage } from "./routes/admin/AdminUsersPage";
import { CatalogPage } from "./routes/public/CatalogPage";
import { LoginPage } from "./routes/public/LoginPage";
import { NotFoundPage } from "./routes/public/NotFoundPage";
import { ProductPage } from "./routes/public/ProductPage";
import { RegisterPage } from "./routes/public/RegisterPage";
import { VibePage } from "./routes/public/VibePage";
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
  { path: "/", element: CatalogPage },
  { path: "/product/:id", element: ProductPage },
  { path: "/vibe", element: VibePage },
  { path: "/login", element: LoginPage },
  { path: "/register", element: RegisterPage },
  { path: "/cart", element: stub("page-cart") },
  { path: "/checkout", element: stub("page-checkout") },
  { path: "/orders", element: stub("page-orders") },
  { path: "/orders/:id", element: stub("page-order") },
  { path: "/me", element: stub("page-profile") },
  { path: "/admin/users", element: admin(AdminUsersPage) },
  { path: "/admin/products", element: admin(AdminProductsPage) },
  { path: "/admin/orders", element: admin(AdminOrdersPage) },
  { path: "*", element: NotFoundPage },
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
