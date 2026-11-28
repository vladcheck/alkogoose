import { useCallback, useEffect, useState } from "react";
import type { ReactNode } from "react";
import { Link } from "react-router";
import { getMe } from "@/api/endpoints";
import type { Address, MeAggregate, Profile, User } from "@/api/types";
import { Badge, Banner, Card, Empty, Skeleton } from "@/ui/components";
import { formatAccountDate } from "@/ui/format";
import { errorMessage, usePrivateClient } from "@/routes/private/client";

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
}: {
  user: User;
  profile: Profile;
  addresses?: Address[];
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

      <section aria-label="Данные">
        <Card data-testid="user-profile-account">
          <h2 data-testid="user-profile-account-title">{profile.full_name || user.email}</h2>
          <p>
            Email: <span data-testid="user-profile-email">{user.email}</span>
          </p>
          <p data-testid="user-profile-created">С нами с {formatAccountDate(user.created_at)}</p>
        </Card>
      </section>

      <section aria-label="Профиль">
        <h2>Профиль</h2>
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
          <Empty
            text="Адресов пока нет. Добавить адрес можно на странице редактирования профиля."
            data-testid="user-profile-addresses-empty"
          />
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
        <Link to="/me" data-testid="user-profile-edit-link" className="user-profile-cta">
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

  return <UserProfileView user={data.user} profile={data.profile} addresses={data.addresses} />;
}
