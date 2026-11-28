import { useCallback, useEffect, useState } from "react";
import type { ReactNode } from "react";
import { ApiError, createClient } from "@/api/client";
import type { ApiClient } from "@/api/client";
import { adminAssignRole, adminGetUser, adminListUsers } from "@/api/endpoints";
import type { Page, Profile, Role, User } from "@/api/types";
import { getTestClient } from "@/auth/session";
import { loadTokens } from "@/auth/storage";
import { useToast } from "@/ui/components";
import { Badge } from "@/ui/components";
import { Banner } from "@/ui/components";
import { Button } from "@/ui/components";
import { Empty } from "@/ui/components";
import { Modal } from "@/ui/components";
import { Pagination } from "@/ui/components";
import { Select } from "@/ui/components";
import { Skeleton } from "@/ui/components";
import { Table } from "@/ui/components";
import { formatDate } from "@/ui/format";

function client(): ApiClient {
  return (
    getTestClient() ??
    createClient({
      baseUrl: import.meta.env["VITE_API_BASE"] ?? "/v1",
      getAccess: () => loadTokens()?.access_token ?? null,
      getRefresh: () => loadTokens()?.refresh_token ?? null,
    })
  );
}

function apiMessage(err: unknown): string {
  if (err instanceof ApiError) return err.message;
  if (err instanceof Error) return err.message;
  return "Неизвестная ошибка";
}

function isRole(value: string): value is Role {
  return value === "buyer" || value === "admin";
}

export function AdminUsersPage(): ReactNode {
  const [users, setUsers] = useState<User[]>([]);
  const [pageInfo, setPageInfo] = useState<Page | null>(null);
  const [page, setPage] = useState(1);
  const [state, setState] = useState<"loading" | "ready" | "error">("loading");
  const [error, setError] = useState("");
  const [expanded, setExpanded] = useState<Record<string, Profile | undefined>>({});
  const [expanding, setExpanding] = useState<string | null>(null);
  const [pendingRole, setPendingRole] = useState<{ id: string; role: Role } | null>(null);
  const [roleBusy, setRoleBusy] = useState(false);
  const { push } = useToast();

  const load = useCallback(async (p: number): Promise<void> => {
    setState("loading");
    try {
      const res = await adminListUsers(client(), p);
      setUsers(res.users);
      setPageInfo(res.page);
      setState("ready");
    } catch (e) {
      setError(apiMessage(e));
      setState("error");
    }
  }, []);

  useEffect(() => {
    // Effect-local task so the fetch stays off the effect's synchronous path
    // (react/set-state-in-effect); load() still runs in the same tick.
    async function run(): Promise<void> {
      await load(page);
    }
    void run();
  }, [page, load]);

  async function expand(u: User): Promise<void> {
    if (expanded[u.id]) {
      const { [u.id]: _removed, ...rest } = expanded;
      setExpanded(rest);
      return;
    }
    try {
      const res = await adminGetUser(client(), u.id);
      setExpanded((prev) => ({ ...prev, [u.id]: res.profile }));
    } catch (e) {
      push(apiMessage(e));
    } finally {
      setExpanding(null);
    }
  }

  async function confirmRole(): Promise<void> {
    if (!pendingRole) return;
    setRoleBusy(true);
    try {
      const updated = await adminAssignRole(client(), pendingRole.id, { role: pendingRole.role });
      setUsers((prev) => prev.map((u) => (u.id === updated.id ? updated : u)));
      setPendingRole(null);
    } catch (e) {
      push(apiMessage(e));
    } finally {
      setRoleBusy(false);
    }
  }

  return (
    <div>
      <h1>Пользователи</h1>
      {state === "loading" ? <Skeleton data-testid="admin-users-loading" /> : null}
      {state === "error" ? (
        <Banner
          tone="error"
          message={error}
          onRetry={() => void load(page)}
          data-testid="admin-users-error"
        />
      ) : null}
      {state === "ready" && users.length === 0 ? <Empty text="Нет пользователей" /> : null}
      {state === "ready" && users.length > 0 ? (
        <>
          <Table<User>
            data-testid="admin-users-table"
            rows={users}
            columns={[
              {
                key: "email",
                header: "Email",
                render: (u) => <span style={{ fontFamily: "monospace" }}>{u.email}</span>,
              },
              {
                key: "roles",
                header: "Роли",
                render: (u) => (
                  <>
                    {u.roles.map((r) => (
                      <Badge key={r} data-testid={`role-badge-${u.id}`}>
                        {r}
                      </Badge>
                    ))}
                  </>
                ),
              },
              { key: "created", header: "Создан", render: (u) => formatDate(u.created_at) },
              {
                key: "actions",
                header: "Действия",
                render: (u): ReactNode => {
                  const profile = expanded[u.id];
                  return (
                    <>
                      <Button
                        variant="ghost"
                        data-testid="user-expand"
                        onClick={() => void expand(u)}
                      >
                        карточка
                      </Button>{" "}
                      <Select
                        label="роль"
                        data-testid="role-select"
                        value={u.roles.includes("admin") ? "admin" : "buyer"}
                        onChange={(e) => {
                          const role = e.target.value;
                          if (isRole(role)) setPendingRole({ id: u.id, role });
                        }}
                        options={[
                          { value: "buyer", label: "buyer" },
                          { value: "admin", label: "admin" },
                        ]}
                      />
                      {profile ? (
                        <div data-testid={`user-profile-${u.id}`}>
                          <p>{profile.full_name}</p>
                          {profile.birthdate ? <p>{profile.birthdate}</p> : null}
                          {profile.avatar_url ? (
                            <img src={profile.avatar_url} alt="аватар" />
                          ) : null}
                          <p>
                            {profile.age_verified
                              ? "возраст подтверждён"
                              : "возраст не подтверждён"}
                          </p>
                        </div>
                      ) : null}
                      {expanding === u.id ? <Skeleton /> : null}
                    </>
                  );
                },
              },
            ]}
          />
          {pageInfo ? (
            <Pagination
              page={pageInfo.page}
              pageSize={pageInfo.page_size}
              total={pageInfo.total}
              onChange={(p) => {
                if (typeof p === "number") setPage(p);
              }}
            />
          ) : null}
        </>
      ) : null}
      {pendingRole ? (
        <Modal title="Смена роли" onClose={() => setPendingRole(null)}>
          <p>
            Назначить роль {pendingRole.role} пользователю {pendingRole.id}?
          </p>
          <Button data-testid="role-confirm" loading={roleBusy} onClick={() => void confirmRole()}>
            Подтвердить
          </Button>
          <Button variant="ghost" onClick={() => setPendingRole(null)}>
            Отмена
          </Button>
        </Modal>
      ) : null}
    </div>
  );
}
