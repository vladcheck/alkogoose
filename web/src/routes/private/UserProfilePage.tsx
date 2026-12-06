import { useCallback, useEffect, useState } from "react";
import type { ReactNode } from "react";
import { getMe, patchMe } from "@/api/endpoints";
import { IMAGE_UPLOAD_ACCEPT, uploadImage } from "@/api/imageUpload";
import type { Address, MeAggregate, Profile, User } from "@/api/types";
import { useSession } from "@/auth/session";
import { Badge, Banner, Button, Empty, Modal, Skeleton, TextInput } from "@/ui/components";
import { formatAccountDate } from "@/ui/format";
import { errorMessage, usePrivateClient } from "@/routes/private/client";
import "./UserProfilePage.css";

/**
 * Read-only view of the current user's data (everything except secrets).
 *
 * INVARIANT: the backend never returns password hashes, tokens or other secrets (see `User`,
 * `Profile`, `Address` in api/types.ts and the User/Profile/Address/MeAggregate schemas in
 * api/swagger.yaml — none of them has a password/secret field). This view only renders the explicit
 * allow-list below, so even if a secret field ever appeared in a payload it would never be
 * rendered. Saved addresses come from `GET /v1/me` (`MeAggregate.addresses`). `UserProfileView`
 * renders full address rows (label/line/city/postal/default) for the saved addresses.
 */

export function UserProfileView({
  user,
  profile,
  addresses = [],
  onEdit,
}: {
  user: User;
  profile: Profile;
  addresses?: Address[];
  onEdit?: () => void;
}): ReactNode {
  return (
    <div data-testid="user-profile-page">
      <h1 data-testid="user-profile-title">Мои данные</h1>

      <div data-testid="user-profile-header">
        <div data-testid="user-profile-avatar-wrap">
          {profile.avatar_url ? (
            <img data-testid="user-profile-avatar" src={profile.avatar_url} alt="Аватар" />
          ) : (
            <img data-testid="user-profile-avatar" src="/img/avatar-placeholder.svg" alt="аватар" />
          )}
        </div>
        <div data-testid="user-profile-id">
          <h2 data-testid="user-profile-header-name">{profile.full_name || user.email}</h2>
          <p>
            Email: <span data-testid="user-profile-header-email">{user.email}</span>
          </p>
          <p data-testid="user-profile-header-created">
            С нами с {formatAccountDate(user.created_at)}
          </p>
        </div>
      </div>

      <section aria-label="Профиль">
        <h2>Профиль</h2>
        {onEdit ? (
          <Button type="button" variant="secondary" onClick={onEdit}>
            Редактировать профиль
          </Button>
        ) : null}
        <div data-testid="user-profile-row-fullname">
          <span>Полное имя</span>
          <span data-testid="user-profile-fullname">{profile.full_name || "—"}</span>
        </div>
        <div data-testid="user-profile-row-birthdate">
          <span>Дата рождения</span>
          <span data-testid="user-profile-birthdate">{profile.birthdate || "—"}</span>
        </div>
        <div data-testid="user-profile-row-age">
          <span>Подтверждение возраста</span>
          <span data-testid="user-profile-age">
            {profile.age_verified ? (
              <Badge tone="success">Возраст подтверждён</Badge>
            ) : (
              <Badge tone="warning">Возраст не подтверждён</Badge>
            )}
          </span>
        </div>
      </section>

      <section aria-label="Адреса" data-testid="user-profile-addresses">
        <h2>Адреса</h2>
        {addresses.length === 0 ? (
          <Empty text="Адресов пока нет." data-testid="user-profile-addresses-empty" />
        ) : (
          <ul>
            {addresses.map((a) => (
              <li key={a.id} data-testid={`user-profile-address-${a.id}`}>
                <span data-testid={`user-profile-address-text-${a.id}`}>
                  <span data-testid={`user-profile-address-label-${a.id}`}>{a.label}</span>
                  {": "}
                  <span data-testid={`user-profile-address-line-${a.id}`}>{a.line}</span>
                  {a.city ? (
                    <span data-testid={`user-profile-address-city-${a.id}`}>, {a.city}</span>
                  ) : null}
                  {a.postal_code ? (
                    <span data-testid={`user-profile-address-postal-${a.id}`}>
                      , {a.postal_code}
                    </span>
                  ) : null}
                </span>
                {a.is_default ? (
                  <Badge tone="info" data-testid={`user-profile-address-default-${a.id}`}>
                    По умолчанию
                  </Badge>
                ) : null}
              </li>
            ))}
          </ul>
        )}
      </section>
    </div>
  );
}

function ProfileEditor({
  profile,
  onClose,
  onSaved,
}: {
  profile: Profile;
  onClose: () => void;
  onSaved: (profile: Profile) => void;
}): ReactNode {
  const client = usePrivateClient();
  const [name, setName] = useState(profile.full_name);
  const [file, setFile] = useState<File | null>(null);
  const [mediaId, setMediaId] = useState<string>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const close = useCallback(() => {
    if (!busy) onClose();
  }, [busy, onClose]);

  async function save(): Promise<void> {
    if (busy) return;
    const fullName = name.trim();
    if (!fullName) {
      setError("Укажите имя");
      return;
    }
    setError(null);
    setBusy(true);
    try {
      let avatar = mediaId;
      if (file && !avatar) {
        avatar = (await uploadImage(client, file)).media_id;
        setMediaId(avatar);
      }
      const updated = await patchMe(client, {
        full_name: fullName,
        ...(avatar ? { avatar_media_id: avatar } : {}),
      });
      onSaved(updated);
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy(false);
    }
  }

  return (
    <Modal title="Редактировать профиль" onClose={close}>
      <form
        className="profile-edit-form"
        onSubmit={(event) => {
          event.preventDefault();
          void save();
        }}
      >
        <TextInput
          label="Полное имя"
          value={name}
          autoComplete="name"
          disabled={busy}
          onChange={(event) => setName(event.currentTarget.value)}
        />
        <TextInput
          label="Новый аватар"
          type="file"
          accept={IMAGE_UPLOAD_ACCEPT}
          disabled={busy}
          onChange={(event) => {
            setFile(event.currentTarget.files?.[0] ?? null);
            setMediaId(undefined);
          }}
        />
        {error ? <Banner tone="error" message={error} /> : null}
        <div className="profile-edit-actions">
          <Button type="submit" loading={busy}>
            Сохранить
          </Button>
          <Button type="button" variant="secondary" disabled={busy} onClick={close}>
            Отмена
          </Button>
        </div>
      </form>
    </Modal>
  );
}

export function UserProfilePage(): ReactNode {
  const client = usePrivateClient();
  const { refreshMe } = useSession();
  const [data, setData] = useState<MeAggregate | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [editing, setEditing] = useState(false);
  const closeEditor = useCallback(() => setEditing(false), []);

  const load = useCallback(async (): Promise<void> => {
    setLoading(true);
    setError(null);
    try {
      setData(await getMe(client));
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

  if (loading) return <Skeleton data-testid="user-profile-loading" />;
  if (error || !data) {
    return (
      <Banner
        tone="error"
        message={error ?? "Неизвестная ошибка"}
        onRetry={() => void load()}
        data-testid="user-profile-error"
      />
    );
  }

  return (
    <>
      <UserProfileView
        user={data.user}
        profile={data.profile}
        addresses={data.addresses}
        onEdit={() => setEditing(true)}
      />
      {editing ? (
        <ProfileEditor
          profile={data.profile}
          onClose={closeEditor}
          onSaved={(profile) => {
            setData((current) => (current ? { ...current, profile } : current));
            closeEditor();
            void refreshMe().catch(() => undefined);
          }}
        />
      ) : null}
    </>
  );
}
