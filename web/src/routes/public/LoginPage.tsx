import { useState } from "react";
import { Link, useNavigate, useSearchParams } from "react-router";
import type { ReactNode } from "react";

import { friendlyError } from "@/api/errors";
import { useSession } from "@/auth/session";
import { Button, TextInput } from "@/ui/components";
import { isEmailLike } from "@/routes/public/RegisterPage";

/** Register URL preserving the login deep link (R1 B3); only same-origin paths survive. */
export function registerHref(next: string | null): string {
  if (next && next.startsWith("/")) return `/register?next=${encodeURIComponent(next)}`;
  return "/register";
}

export function LoginPage(): ReactNode {
  const { login } = useSession();
  const navigate = useNavigate();
  const [params] = useSearchParams();
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  async function submit(): Promise<void> {
    if (!email.trim() || !password) {
      setError("Заполните email и пароль");
      return;
    }
    if (!isEmailLike(email)) {
      setError("Введите корректный email");
      return;
    }
    setError(null);
    setBusy(true);
    try {
      await login(email.trim(), password);
      await navigate(params.get("next") ?? "/", { replace: true });
    } catch (err: unknown) {
      setError(friendlyError(err, "Не удалось войти"));
    } finally {
      setBusy(false);
    }
  }

  return (
    <div>
      <h1>Вход</h1>
      <form
        onSubmit={(e) => {
          e.preventDefault();
          void submit();
        }}
      >
        <TextInput
          label="Email"
          type="email"
          data-testid="login-email"
          value={email}
          onChange={(e) => setEmail(e.target.value)}
        />
        <TextInput
          label="Пароль"
          type="password"
          data-testid="login-password"
          value={password}
          onChange={(e) => setPassword(e.target.value)}
        />
        {error ? (
          <p data-testid="login-error" role="alert">
            {error}
          </p>
        ) : null}
        <Button type="submit" loading={busy} data-testid="login-submit">
          Войти
        </Button>
      </form>
      <p>
        Нет аккаунта? <Link to={registerHref(params.get("next"))}>Создать аккаунт</Link>
      </p>
    </div>
  );
}
