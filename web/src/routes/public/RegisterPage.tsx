import { useState } from "react";
import { Link, useNavigate } from "react-router";
import type { ReactNode } from "react";
import { useSession } from "../../auth/session";
import { Banner, Button, TextInput } from "../../ui/components";

/** True when birthdate (YYYY-MM-DD) is at least 18 years before today. */
export function isAdult(birthdate: string, today: Date = new Date()): boolean {
  const parts = birthdate.split("-").map(Number);
  if (parts.length !== 3 || parts.some((n) => !Number.isInteger(n))) return false;
  const y = parts.at(0);
  const m = parts.at(1);
  const d = parts.at(2);
  if (y === undefined || m === undefined || d === undefined) return false;
  const birth = new Date(y, m - 1, d);
  if (birth.getFullYear() !== y || birth.getMonth() !== m - 1 || birth.getDate() !== d) {
    return false;
  }
  const cutoff = new Date(today.getFullYear() - 18, today.getMonth(), today.getDate());
  return birth <= cutoff;
}

export function RegisterPage(): ReactNode {
  const { register } = useSession();
  const navigate = useNavigate();
  const [name, setName] = useState("");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [birthdate, setBirthdate] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  async function submit(): Promise<void> {
    if (!name.trim()) {
      setError("Укажите имя");
      return;
    }
    if (password.length < 8) {
      setError("Пароль — не менее 8 символов");
      return;
    }
    if (!birthdate || !isAdult(birthdate)) {
      setError("Регистрация доступна только с 18 лет");
      return;
    }
    setError(null);
    setBusy(true);
    try {
      await register({
        email: email.trim(),
        password,
        full_name: name.trim(),
        birthdate,
      });
      await navigate("/", { replace: true });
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
          label="Имя"
          data-testid="register-name"
          value={name}
          onChange={(e) => setName(e.target.value)}
        />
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
        <label>
          Дата рождения
          <input
            type="date"
            aria-label="Дата рождения"
            data-testid="register-birthdate"
            value={birthdate}
            onChange={(e) => setBirthdate(e.target.value)}
          />
        </label>
        {error ? <Banner tone="error" message={error} data-testid="register-error" /> : null}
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
