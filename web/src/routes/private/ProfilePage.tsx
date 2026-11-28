import { useCallback, useEffect, useState } from "react";
import type { ReactNode } from "react";
import { useNavigate } from "react-router";
import { useDropzone } from "react-dropzone";
import type { NavigateFunction } from "react-router";
import type { FileRejection } from "react-dropzone";
import {
  addAddress,
  confirmUpload,
  createUpload,
  deleteAddress,
  deleteMe,
  getMe,
  patchMe,
  putUploadBlob,
} from "@/api/endpoints";
import type { Address } from "@/api/types";
import { Banner, Button, Card, Modal, Skeleton, TextInput } from "@/ui/components";
import { formatAccountDate } from "@/ui/format";
import { useSession } from "@/auth/session";
import { usePrivateClient, errorMessage } from "@/routes/private/client";

/** Сервер отклоняет blob больше 5MiB — проверяем заранее с понятной ошибкой. */
const MAX_AVATAR_BYTES = 5 * 1024 * 1024;

/** Читает файл как байты; FileReader — запасной путь для окружений без Blob.arrayBuffer. */
async function readFileBytes(file: File): Promise<ArrayBuffer> {
  if (typeof file.arrayBuffer === "function") return file.arrayBuffer();
  const { promise, resolve, reject } = Promise.withResolvers<ArrayBuffer>();
  const reader = new FileReader();
  reader.addEventListener(
    "load",
    () => {
      if (reader.result instanceof ArrayBuffer) resolve(reader.result);
      else reject(new Error("Не удалось прочитать файл"));
    },
    { once: true },
  );
  reader.addEventListener(
    "error",
    () => reject(reader.error ?? new Error("Не удалось прочитать файл")),
    { once: true },
  );
  reader.readAsArrayBuffer(file);
  return promise;
}
/** After account deletion the guard may unmount this page first; land on `/` once logout resolves. */
function navigateHomeOnce(startedAt: number, navigate: NavigateFunction): void {
  if (Date.now() - startedAt > 2000) return;
  void navigate("/", { replace: true });
}

/** Saved addresses come from `GET /v1/me` (`MeAggregate.addresses`). */
export function ProfilePage(): ReactNode {
  const client = usePrivateClient();
  const session = useSession();
  const navigate = useNavigate();
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [fullName, setFullName] = useState("");
  const [birthdate, setBirthdate] = useState("");
  const [avatarUrl, setAvatarUrl] = useState<string | undefined>(undefined);
  const [addresses, setAddresses] = useState<Address[]>([]);
  const [confirmDeleteId, setConfirmDeleteId] = useState<string | null>(null);
  const [label, setLabel] = useState("");
  const [line, setLine] = useState("");
  const [city, setCity] = useState("");
  const [postal, setPostal] = useState("");
  const [busy, setBusy] = useState(false);
  const [touched, setTouched] = useState(false);
  const [saved, setSaved] = useState(false);
  const [confirmDelete, setConfirmDelete] = useState(false);
  const [deleting, setDeleting] = useState(false);

  const load = useCallback(async (): Promise<void> => {
    try {
      const me = await getMe(client);
      setFullName(me.profile.full_name);
      setBirthdate(me.profile.birthdate ?? "");
      setAvatarUrl(me.profile.avatar_url);
      setAddresses(me.addresses);
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setLoading(false);
    }
  }, [client]);

  useEffect(() => {
    // Effect-local task so the fetch stays off the effect's synchronous path
    // (react/set-state-in-effect); load() still runs in the same tick.
    async function run(): Promise<void> {
      await load();
    }
    void run();
  }, [load]);

  async function saveProfile(e: React.FormEvent): Promise<void> {
    e.preventDefault();
    setTouched(true);
    if (!fullName.trim()) return;
    setBusy(true);
    setError(null);
    setSaved(false);
    try {
      const updated = await patchMe(client, {
        full_name: fullName.trim(),
        birthdate: birthdate || undefined,
      });
      setFullName(updated.full_name);
      setBirthdate(updated.birthdate ?? "");
      setAvatarUrl(updated.avatar_url);
      setSaved(true);
      await session.refreshMe().catch(() => undefined);
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  }

  async function uploadAvatar(file: File): Promise<void> {
    if (file.size > MAX_AVATAR_BYTES) {
      setError("Файл слишком большой (максимум 5 МБ)");
      return;
    }
    setBusy(true);
    setError(null);
    try {
      const up = await createUpload(client, {
        filename: file.name,
        content_type: file.type || "application/octet-stream",
        size_bytes: file.size,
      });
      await putUploadBlob(
        client,
        up.upload_id,
        await readFileBytes(file),
        file.type || "application/octet-stream",
      );
      const confirmed = await confirmUpload(client, up.upload_id);
      const updated = await patchMe(client, { avatar_media_id: confirmed.media_id });
      setAvatarUrl(updated.avatar_url ?? confirmed.url);
      await session.refreshMe().catch(() => undefined);
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  }

  function handleAvatarDrop(acceptedFiles: File[], fileRejections: FileRejection[]): void {
    if (fileRejections.length > 0) {
      const tooLarge = fileRejections.some((rejection) =>
        rejection.errors.some((e) => e.code === "file-too-large" || e.code === "too-big"),
      );
      setError(tooLarge ? "Файл слишком большой (максимум 5 МБ)" : "Выберите файл изображения");
      return;
    }
    if (acceptedFiles.length === 0) return;
    void uploadAvatar(acceptedFiles[0]);
  }

  const { getRootProps, getInputProps, isDragActive } = useDropzone({
    accept: { "image/*": [] },
    maxSize: MAX_AVATAR_BYTES,
    multiple: false,
    disabled: busy,
    onDrop: (acceptedFiles, fileRejections) => handleAvatarDrop(acceptedFiles, fileRejections),
  });

  async function addNewAddress(e: React.FormEvent): Promise<void> {
    e.preventDefault();
    if (!label.trim() || !line.trim()) {
      setError("Заполните название и адрес");
      return;
    }
    setBusy(true);
    setError(null);
    try {
      const created = await addAddress(client, {
        label: label.trim(),
        line: line.trim(),
        city: city.trim() || undefined,
        postal_code: postal.trim() || undefined,
      });
      setAddresses((prev) => [...prev, created]);
      setLabel("");
      setLine("");
      setCity("");
      setPostal("");
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  }

  async function removeAddress(id: string): Promise<void> {
    setBusy(true);
    try {
      await deleteAddress(client, id);
      setAddresses((prev) => prev.filter((a) => a.id !== id));
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(false);
      setConfirmDeleteId(null);
    }
  }

  async function logout(): Promise<void> {
    await session.logout();
    await navigate("/");
  }

  async function deleteAccount(): Promise<void> {
    setDeleting(true);
    setError(null);
    try {
      await deleteMe(client);
      // session.logout() POSTs /auth/logout but ignores errors (session is
      // dead server-side), then clears tokens + flips to guest. The guest
      // flip makes RequireAuth redirect /me to /login, which unmounts this
      // page — so navigate via a detached poll that keeps working after
      // unmount and replaces the guard redirect with / once logout lands.
      const startedAt = Date.now();
      const logoutDone = session.logout().then(
        () => true,
        () => true,
      );
      void logoutDone.then(() => {
        setTimeout(() => navigateHomeOnce(startedAt, navigate), 50);
        return undefined;
      });
      await logoutDone;
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setDeleting(false);
      setConfirmDelete(false);
    }
  }

  if (loading) return <Skeleton />;
  if (error && !fullName)
    return <Banner tone="error" message={error} onRetry={() => void load()} />;

  const { user } = session;

  return (
    <div>
      <h1>Профиль</h1>
      {error ? <Banner tone="error" message={error} /> : null}
      {saved && !error ? <p role="status">Профиль сохранён</p> : null}
      <div data-testid="avatar-upload">
        {avatarUrl ? (
          <img src={avatarUrl} alt="Аватар" width={96} onError={() => setAvatarUrl(undefined)} />
        ) : null}
        <div {...getRootProps()} data-testid="avatar-dropzone">
          <input {...getInputProps({ "aria-label": "Аватар" })} />
          <p>
            {isDragActive
              ? "Отпустите файл"
              : "Перетащите изображение сюда или нажмите, чтобы выбрать"}
          </p>
        </div>
      </div>
      {user ? (
        <Card data-testid="account-info">
          {fullName ? <h2>{fullName}</h2> : null}
          <div>
            <span>Email</span> <span>{user.email}</span>
          </div>
          <p>С нами с {formatAccountDate(user.created_at)}</p>
        </Card>
      ) : null}
      <form data-testid="profile-form" onSubmit={(e) => void saveProfile(e)}>
        <TextInput
          label="Полное имя"
          value={fullName}
          onChange={(e) => setFullName(e.target.value)}
          error={touched && !fullName.trim() ? "Укажите имя" : undefined}
          touched={touched}
        />
        <label>
          Дата рождения
          <input
            type="date"
            aria-label="Дата рождения"
            value={birthdate}
            onChange={(e) => setBirthdate(e.target.value)}
          />
        </label>
        <Button type="submit" loading={busy}>
          Сохранить
        </Button>
      </form>
      <div data-testid="address-list">
        <h2>Адреса</h2>
        {addresses.length === 0 ? <p>Адресов пока нет.</p> : null}
        <ul>
          {addresses.map((a) => (
            <li key={a.id} data-testid={`address-${a.id}`}>
              <span>
                {a.label}: {a.line}
                {a.city ? `, ${a.city}` : ""}
                {a.is_default ? " (по умолчанию)" : ""}
              </span>
              {confirmDeleteId === a.id ? (
                <>
                  <Button variant="danger" loading={busy} onClick={() => void removeAddress(a.id)}>
                    Подтвердить удаление
                  </Button>
                  <Button variant="ghost" onClick={() => setConfirmDeleteId(null)}>
                    Отмена
                  </Button>
                </>
              ) : (
                <Button variant="danger" disabled={busy} onClick={() => setConfirmDeleteId(a.id)}>
                  Удалить
                </Button>
              )}
            </li>
          ))}
        </ul>
        <form onSubmit={(e) => void addNewAddress(e)}>
          <label>
            Название
            <input
              aria-label="Название адреса"
              value={label}
              onChange={(e) => setLabel(e.target.value)}
            />
          </label>
          <label>
            Адрес
            <input
              aria-label="Адрес доставки"
              value={line}
              onChange={(e) => setLine(e.target.value)}
            />
          </label>
          <label>
            Город
            <input aria-label="Город" value={city} onChange={(e) => setCity(e.target.value)} />
          </label>
          <label>
            Индекс
            <input aria-label="Индекс" value={postal} onChange={(e) => setPostal(e.target.value)} />
          </label>
          <Button type="submit" loading={busy}>
            Добавить адрес
          </Button>
        </form>
      </div>
      <Button variant="secondary" onClick={() => void logout()}>
        Выйти
      </Button>
      <div>
        <Button
          variant="danger"
          data-testid="delete-account"
          disabled={busy || deleting}
          onClick={() => setConfirmDelete(true)}
        >
          Удалить аккаунт
        </Button>
      </div>
      {confirmDelete ? (
        <Modal title="Удалить аккаунт?" onClose={() => setConfirmDelete(false)}>
          <p>Профиль, адреса и корзина будут удалены. Заказы сохранятся в истории.</p>
          <Button
            variant="danger"
            data-testid="delete-account-confirm"
            loading={deleting}
            onClick={() => void deleteAccount()}
          >
            Удалить
          </Button>
          <Button variant="ghost" onClick={() => setConfirmDelete(false)}>
            Отмена
          </Button>
        </Modal>
      ) : null}
    </div>
  );
}
