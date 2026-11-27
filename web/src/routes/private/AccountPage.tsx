import { Link, useNavigate } from "react-router";
import type { ReactNode } from "react";
import { useSession } from "../../auth/session";
import { Button } from "../../ui/components";

export function AccountPage(): ReactNode {
  const { user, profile, logout } = useSession();
  const navigate = useNavigate();
  async function signOut(): Promise<void> {
    navigate("/", { replace: true });
    await logout();
  }
  return (
    <div>
      <h1>Аккаунт</h1>
      <dl>
        <dt>Имя</dt>
        <dd data-testid="account-name">{profile?.full_name || "—"}</dd>
        <dt>Email</dt>
        <dd data-testid="account-email">{user?.email}</dd>
      </dl>
      <nav aria-label="Аккаунт">
        <Link to="/orders" data-testid="account-orders">
          Мои заказы
        </Link>{" "}
        <Link to="/me" data-testid="account-profile">
          Редактировать профиль
        </Link>
      </nav>
      <Button variant="secondary" data-testid="account-logout" onClick={() => void signOut()}>
        Выйти
      </Button>
    </div>
  );
}
