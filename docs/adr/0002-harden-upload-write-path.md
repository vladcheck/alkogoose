# ADR-0002: Harden the Upload Write Path

- **Status:** Accepted (design agreed, implementation pending at time of writing)
- **Date:** 2026-11-28
- **Companion:** [ADR-0001](0001-defer-s3-blob-storage.md) (why S3 is out of scope)

## Context

Glossary terms used as defined in `GLOSSARY.md`: **Media** (pending-to-
confirmed upload), **Product card**, **Profile** ("avatar" below is the
Profile's avatar field; no separate glossary term exists).

Today the write path is broken end to end. `web/src/routes/private/
ProfilePage.tsx:82-100` runs create → confirm → `PATCH /v1/me` and never
`PUT`s bytes; `Memory.ConfirmUpload` (`internal/store/memory.go:517-526`)
flips status without checking `blobs`, so confirmed ⇒ viewable does not hold.
`GET /blob` 404s for such rows (`handlers_uploads.go:135-139`). Separately,
`web/src/ui/components/ProductPhoto.tsx:18-20` renders `<img>` whenever `url`
is set and only falls back to the monogram when `url` is absent — a dead or
byte-less URL shows a broken image in every **Product card**.

Seed data contains zero upload rows (`cmd/gateway/main.go:46-78` seeds
products with static `/img/*.jpg` plus users/addresses), so nothing seeded
can be byte-less.

## Decision

- **D1 — web/ PUTs bytes.** `uploadAvatar` (and any future Media producer)
  `PUT`s bytes immediately after create, in the existing create → PUT →
  confirm → `PATCH /v1/me` flow.
- **D2 — confirm requires bytes.** `ConfirmUpload` (store + `POST
  /v1/uploads/{id}/confirm`, `handlers_uploads.go:60-74`) rejects uploads
  with no stored bytes; the frontend stays on the upload step on failure.
  Then confirmed ⇒ viewable.
- **D3 — GET /blob stays public.** `server.go:110` remains a bare
  `HandleFunc`: plain `<img>` cannot carry auth, and UUID unguessability
  suffices while metadata is ephemeral. Revisit alongside durable metadata.
- **D4 — no migration.** Runtime byte-less rows age out with the in-memory
  store; nothing seeded is affected (see Context).
- **D5 — fallback on load error.** `ProductPhoto` and the **Profile** avatar
  fall back to the monogram on image load error (`onError`), not just on
  missing `url`.
- **D6 — out of scope stays out.** Postgres wiring and S3/MinIO are
  explicitly excluded here — see [ADR-0001](0001-defer-s3-blob-storage.md).

## Consequences

- Byte-less confirms become impossible for new uploads; pre-existing runtime
  rows (if any) still 404 on GET until restart clears them.
- Public GET keeps hotlinking possible; accepted until durable metadata forces
  signed URLs (own ADR when that day comes).
- `ProductPhoto.test.tsx` needs an `onError` case; `ProfilePage` needs a
  stay-on-step failure branch.
