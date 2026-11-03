import { useState } from "react";
import { Link, useNavigate } from "react-router";
import type { ReactNode } from "react";
import { useSession } from "../../auth/session";
import { Button, TextInput } from "../../ui/components";

export function RegisterPage(): ReactNode {
  const { register } = useSession();
  const navigate = useNavigate();
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  async function submit(): Promise<void> {
    if (password.length < 8) {
      setError("Пароль — не менее 8 символов");
      return;
    }
    setError(null);
    setBusy(true);
    try {
      await register(email.trim(), password);
      navigate("/", { replace: true });
    } catch (err: unknown) {
      setError(err instanceof Error ? err.message : "Не удалось создать аккаунт");
    } finally {
      setBusy(false);
    }
  }

  return (
    <div>
      <h1>Регистрация</h1>
      <form
        onSubmit={(e) => {
          e.preventDefault();
          void submit();
        }}
      >
        <TextInput
          label="Email"
          type="email"
          data-testid="register-email"
          value={email}
          onChange={(e) => setEmail(e.target.value)}
        />
        <TextInput
          label="Пароль"
          type="password"
          data-testid="register-password"
          value={password}
          onChange={(e) => setPassword(e.target.value)}
        />
        {error ? (
          <p data-testid="register-error" role="alert">
            {error}
          </p>
        ) : null}
        <Button type="submit" loading={busy} data-testid="register-submit">
          Создать аккаунт
        </Button>
      </form>
      <p>
        Уже есть аккаунт? <Link to="/login">Войти</Link>
      </p>
    </div>
  );
}
