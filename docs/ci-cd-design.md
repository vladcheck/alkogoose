# CI/CD дизайн — alkogoose

> Статус: черновик. Деплоя на живой сервер нет, секреты не созданы.
> `cd.yml` по умолчанию инертен: без явно включённого `vars.DEPLOY_ENABLED == 'true'`
> и настроенного environment-защиты production ничего никуда не деплоится.

## 1. Конвейер (как задумано)

```text
CI (ci.yml, 8 jobs) ──успех──▶ build+push образа в GHCR ──▶ SSH-деплой на prod-хост
                                                                    │
                                              ┌─────────────────────┼─────────────────────┐
                                              ▼                     ▼                     ▼
                                         migrate up              smoke              rollback (вручную)
```

Этапы:

1. **CI (существующий, `.github/workflows/ci.yml`).** 8 jobs: backend-lint,
   backend-format, backend-test (postgres:16 + `migrate up` + `go test -race`),
   backend-vet (continue-on-error), frontend-lint, frontend-format,
   frontend-typecheck, frontend-test (build + coverage). CD запускается только
   после зелёного CI на той же ветке/коммите.
2. **Сборка и публикация образа.** `docker build` корневого `Dockerfile`
   (стадии `webbuild` → `build` → `alpine`; фронт собирается через pnpm и
   вшивается тегом `embedweb`), затем `push` в GHCR
   (`ghcr.io/<owner>/alkogoose-gateway:<sha>` + тег `:latest` только для main).
   Теги GHCR — аудит-артефакты и будущий pull-based путь, не входы деплой-джоб.
3. **Деплой по SSH на prod-хост.** На хосте — checkout нужного коммита и
   пересборка (`docker compose --profile frontend up -d --build`),
   зеркало `scripts/redeploy.sh`, шаги 4–5.
4. **Миграции.** `make migrate-up` (`go run ./cmd/migrate up`, goose-трекинг,
   идемпотентно) — до или сразу после подъёма gateway, но строго до smoke;
   при ошибке миграции — жёсткий стоп, деплой считается неуспешным.
5. **Smoke.** Проверки из `scripts/redeploy.sh`, шаг 6, против prod-URL:
   `GET /v1/catalog` (`page.total == 203`), login сид-покупателя,
   `GET /v1/me` (Moscow `is_default:true` адрес), HTTP 200 storybook/swagger
   (если подняты на хосте).
6. **Откат.** Автоматического отката нет (осознанно): при красном smoke —
   вручную checkout предыдущего известного-зелёного SHA + пересборка
   + повтор `migrate up` (down-миграции только вручную и только после ревью,
   данные дороже простоя). Pull-откат на GHCR-тег возможен только после
   появления `image:` в compose.

## 2. Jobs в `cd.yml` (черновик)

| Job | Что делает | Условие запуска |
|---|---|---|
| `build` | buildx-сборка + push в GHCR (`:sha`, `:latest` на main) | `vars.DEPLOY_ENABLED == 'true'` |
| `deploy-staging` | SSH-деплой коммита `:sha` на staging: checkout + пересборка (опционально) | тот же guard + `environment: staging`, `needs: [build]` |
| `deploy-prod` | SSH-деплой + `migrate up` + smoke на prod | тот же guard + `environment: production`, `needs: [build]` (staging — опциональный предшественник, см. §4) |

Все jobs имеют `if: vars.DEPLOY_ENABLED == 'true'` — это первый затвор.
Второй затвор — GitHub environment protection (`production` с required
reviewers). Без обоих затворов workflow завершается «успешным ничегонеделанием».

## 3. Триггеры и почему по умолчанию ничего не происходит

- `push` на `main`: workflow стартует, jobs оценивают `if` → guard ложен →
  jobs скипаются. Образ не собирается, деплоя нет.
- `workflow_dispatch` (ручная кнопка без inputs — прогоняет всю цепочку для
  текущего SHA): то же самое — без `DEPLOY_ENABLED=true` jobs скипаются.
- Никаких триггеров на `pull_request` и на `feat/**` — CD не должен реагировать
  на ветки разработки вообще.
- Включение деплоя = два ручных действия в настройках репозитория:
  1) repo/org variable `DEPLOY_ENABLED=true`; 2) environment `production`
  (и при желании `staging`) с required reviewers. Оба действия — вне кода,
  поэтому форк/копия репозитория деплоить не может.

## 4. Environments

- **staging (опциональный).** Отдельный хост (или тот же хост, другой compose-проект/
  порты). Без required reviewers, авто-деплой коммита `:sha` (checkout +
  пересборка) после build. Цель —
  прогнать `migrate up` + smoke до prod. Пока сервера нет — не настроен,
  job заскипован guard'ом.
- **production (защищённый).** Только после зелёного `build` (и staging, если он
  включён — тогда `needs: [build, deploy-staging]`). Environment protection:
  required reviewers (минимум 1), опционально wait-timer и ограничение веток
  (`main`). Деплой всегда из checkout конкретного `:sha`, никогда `:latest`
  (воспроизводимость и честный откат).

## 5. Secrets и vars (только имена, значений здесь нет и быть не должно)

Repo/org **variables**: `DEPLOY_ENABLED`, `PROD_HOST_URL` (база для smoke),
опционально `STAGING_HOST_URL`.

**Secrets** (все — в GitHub Settings → Secrets, никогда в коде):

- `PROD_SSH_HOST`, `PROD_SSH_USER`, `PROD_SSH_KEY` (приватный ключ), опционально
  `PROD_SSH_PORT`;
- `STAGING_SSH_HOST`, `STAGING_SSH_USER`, `STAGING_SSH_KEY` (если staging отделён);
- `GHCR` использует встроенный `GITHUB_TOKEN` (права `packages: write`) —
  отдельный секрет не нужен;
- Значения compose-окружения на хосте (`POSTGRES_PASSWORD`, `JWT_SECRET`,
  `SEED_ADMIN_PASSWORD`, `SEED_BUYER_PASSWORD`) живут **только в `.env` на самом
  хосте**, в GitHub Secrets не дублируются (исключение — если smoke-логин идёт
  из runner'а, тогда нужен `SEED_BUYER_PASSWORD` как secret; по умолчанию
  smoke выполняется на хосте и секрет не покидает его).

## 6. Деплой + migrate + smoke + rollback (детально)

1. `git fetch && git checkout <sha>`.
2. `docker compose up -d db`, ожидание `healthy` (как в redeploy.sh, шаги 2–3).
3. `make migrate-up` — идемпотентно; ошибка = стоп, дальше не идём.
   Хосту нужны Go-тулчейн (`go run ./cmd/migrate up`) и доступ к БД
   (`DATABASE_URL` или `PG*`/`.env`, ср. redeploy.sh).
4. `docker compose --profile frontend up -d --build`.
5. Ожидание готовности: db healthy + gateway отвечает + каталог доступен
   (bounded retry ~5 мин, как в redeploy.sh, шаг 5).
6. Smoke (шаг 6 redeploy.sh против `$PROD_HOST_URL`):
   `GET /v1/catalog` → `page.total == 203`; buyer-login → `access_token`;
   `GET /v1/me` → Moscow `is_default:true`; storybook/swagger → HTTP 200
   (если есть на хосте). Любая проверка красная — деплой красный.
7. Откат — вручную: checkout предыдущего известного-зелёного SHA, пересборка,
   `migrate up`, повторить smoke.
   `migrate down` — только руками, только после ревью (риск потери данных).
   Авто-откат не делаем: поломанный авто-откат хуже честного красного деплоя.

## 7. Что остаётся ручным, пока нет сервера

- [ ] Сам сервер: хост, DNS, SSH-доступ, docker + compose plugin, `.env` на хосте.
- [ ] GHCR: первый push образа (нужен один зелёный прогон `build` после включения).
- [ ] GitHub: variable `DEPLOY_ENABLED=true`, environments `staging`/`production`
      (+ required reviewers на production), secrets из §5.
- [ ] Решение о staging: отдельный хост или тот же хост с другими портами;
      пока staging нет — `deploy-staging` остаётся заскипованным.
- [ ] Наблюдаемость: `docker compose logs`, алерты на красный CD — вне скоупа черновика.
- [ ] `migrate down`-политика и бэкапы Postgres перед prod-деплоем (`pg_dump`
      по cron на хосте) — до первого prod-деплоя.
