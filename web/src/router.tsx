import { Route, Routes } from "react-router";
import type { ReactNode } from "react";
import { RequireAdmin, RequireAuth } from "./auth/guards";
import { AdminOrdersPage } from "./routes/admin/AdminOrdersPage";
import { AdminProductsPage } from "./routes/admin/AdminProductsPage";
import { AdminUsersPage } from "./routes/admin/AdminUsersPage";
import { AccountPage } from "./routes/private/AccountPage";
import { CartPage } from "./routes/private/CartPage";
import { CheckoutPage } from "./routes/private/CheckoutPage";
import { OrderPage } from "./routes/private/OrderPage";
import { OrdersPage } from "./routes/private/OrdersPage";
import { ProfilePage } from "./routes/private/ProfilePage";
import { UserProfilePage } from "./routes/private/UserProfilePage";
import { CatalogPage } from "./routes/public/CatalogPage";
import { LoginPage } from "./routes/public/LoginPage";
import { NotFoundPage } from "./routes/public/NotFoundPage";
import { ProductPage } from "./routes/public/ProductPage";
import { RegisterPage } from "./routes/public/RegisterPage";
import { VibePage } from "./routes/public/VibePage";
import { AdminLayout, SiteLayout } from "./ui/layout";

function admin(Page: () => ReactNode): () => ReactNode {
  return function AdminPage(): ReactNode {
    return (
      <RequireAdmin>
        <Page />
      </RequireAdmin>
    );
  };
}

function authed(Page: () => ReactNode): () => ReactNode {
  return function AuthedPage(): ReactNode {
    return (
      <RequireAuth>
        <Page />
      </RequireAuth>
    );
  };
}
export const routes = [
  { path: "/", element: CatalogPage },
  { path: "/product/:id", element: ProductPage },
  { path: "/vibe", element: VibePage },
  { path: "/login", element: LoginPage },
  { path: "/register", element: RegisterPage },
  { path: "/account", element: authed(AccountPage) },
  { path: "/cart", element: authed(CartPage) },
  { path: "/profile", element: authed(UserProfilePage) },
  { path: "/checkout", element: authed(CheckoutPage) },
  { path: "/orders", element: authed(OrdersPage) },
  { path: "/orders/:id", element: authed(OrderPage) },
  { path: "/me", element: authed(ProfilePage) },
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
            return <Route key={r.path} path={r.path.replace(/^\/admin\//, "")} element={<El />} />;
          })}
      </Route>
    </Routes>
  );
}
