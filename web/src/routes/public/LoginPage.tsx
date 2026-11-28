import { useState } from "react";
import { Link, useNavigate, useSearchParams } from "react-router";
import type { ReactNode } from "react";

import { useSession } from "../../auth/session";
import { Button, TextInput } from "../../ui/components";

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
    setError(null);
    setBusy(true);
    try {
      await login(email.trim(), password);
      await navigate(params.get("next") ?? "/", { replace: true });
    } catch (err: unknown) {
      setError(err instanceof Error ? err.message : "Не удалось войти");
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
        Нет аккаунта? <Link to="/register">Создать аккаунт</Link>
      </p>
    </div>
  );
}
