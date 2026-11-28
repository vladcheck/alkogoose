import { useEffect, useState } from "react";
import type { ReactNode } from "react";
import { Link } from "react-router";
import { getMe } from "../../api/endpoints";
import type { Address, MeAggregate, Profile, User } from "../../api/types";
import { Badge, Banner, Empty, Skeleton } from "../../ui/components";
import { errorMessage, usePrivateClient } from "./client";

/**
 * Read-only view of the current user's data (everything except secrets).
 *
 * INVARIANT: the backend never returns password hashes, tokens or other
 * secrets (see `User`, `Profile`, `Address` in api/types.ts and the
 * User/Profile/Address/MeAggregate schemas in api/swagger.yaml — none of
 * them has a password/secret field). This view only renders the explicit
 * allow-list below, so even if a secret field ever appeared in a payload
 * it would never be rendered.
 *
 * NOTE: the BFF has no list-addresses operation (swagger exposes only
 * POST /v1/me/addresses and DELETE /v1/me/addresses/{id}), so the page
 * starts with an empty address list — same precedent as ProfilePage and
 * CheckoutPage. `UserProfileView` still renders full address rows
 * (label/line/city/postal/default) for addresses created in-session.
 */
export function UserProfileView({
  user,
  profile,
  addresses = [],
}: {
  user: User;
  profile: Profile;
  addresses?: Address[];
}): ReactNode {
  return (
    <div>
      <h1>Мои данные</h1>

      <section aria-label="Аккаунт">
        <h2>Аккаунт</h2>
        <dl>
          <dt>Email</dt>
          <dd data-testid="user-profile-email">{user.email}</dd>
          <dt>Роли</dt>
          <dd data-testid="user-profile-roles">{user.roles.join(", ") || "—"}</dd>
          <dt>Создан</dt>
          <dd data-testid="user-profile-created">{user.created_at}</dd>
        </dl>
      </section>

      <section aria-label="Профиль">
        <h2>Профиль</h2>
        <dl>
          <dt>Полное имя</dt>
          <dd data-testid="user-profile-fullname">{profile.full_name || "—"}</dd>
          <dt>Дата рождения</dt>
          <dd data-testid="user-profile-birthdate">{profile.birthdate || "—"}</dd>
          <dt>Подтверждение возраста</dt>
          <dd data-testid="user-profile-age">
            {profile.age_verified ? (
              <Badge tone="success">Возраст подтверждён</Badge>
            ) : (
              <Badge tone="warning">Возраст не подтверждён</Badge>
            )}
          </dd>
        </dl>
        {profile.avatar_url ? (
          <img data-testid="user-profile-avatar" src={profile.avatar_url} alt="Аватар" width={96} />
        ) : (
          <Empty text="Аватар не загружен." data-testid="user-profile-avatar-empty" />
        )}
      </section>

      <section aria-label="Адреса" data-testid="user-profile-addresses">
        <h2>Адреса</h2>
        {addresses.length === 0 ? (
          <Empty
            text="Адресов пока нет. Добавить адрес можно на странице редактирования профиля."
            data-testid="user-profile-addresses-empty"
          />
        ) : (
          <ul>
            {addresses.map((a) => (
              <li key={a.id} data-testid={`user-profile-address-${a.id}`}>
                <span data-testid={`user-profile-address-label-${a.id}`}>{a.label}</span>
                {": "}
                <span data-testid={`user-profile-address-line-${a.id}`}>{a.line}</span>
                {a.city ? (
                  <span data-testid={`user-profile-address-city-${a.id}`}>, {a.city}</span>
                ) : null}
                {a.postal_code ? (
                  <span data-testid={`user-profile-address-postal-${a.id}`}>, {a.postal_code}</span>
                ) : null}
                {a.is_default ? (
                  <Badge tone="info" data-testid={`user-profile-address-default-${a.id}`}>
                    По умолчанию
                  </Badge>
                ) : null}
              </li>
            ))}
          </ul>
        )}
        <Link to="/me" data-testid="user-profile-edit-link">
          Редактировать профиль
        </Link>
      </section>
    </div>
  );
}

export function UserProfilePage(): ReactNode {
  const client = usePrivateClient();
  const [data, setData] = useState<MeAggregate | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  async function load(): Promise<void> {
    setLoading(true);
    setError(null);
    try {
      setData(await getMe(client));
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setLoading(false);
    }
  }

  useEffect(() => {
    void load();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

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

  return <UserProfileView user={data.user} profile={data.profile} />;
}
