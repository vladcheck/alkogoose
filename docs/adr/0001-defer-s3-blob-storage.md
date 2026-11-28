# ADR-0001: Defer S3/MinIO Blob Storage

- **Status:** Accepted
- **Date:** 2026-11-28
- **Companion:** [ADR-0002](0002-harden-upload-write-path.md) (the write path that must ship first)

## Context

Upload bytes are stored in memory: `PUT /v1/uploads/{id}/blob`
(`internal/gateway/handlers_uploads.go:76-126`, routes in
`internal/gateway/server.go:106-110`) writes into
`Memory.blobs map[string][]byte` (`internal/store/memory.go:28,539-547`),
capped at 5 MiB per upload (`handlers_uploads.go:26,104`).
`GET /v1/uploads/{id}/blob` (`server.go:110`, `HandleFunc` — public) serves
them; `api/swagger.yaml:388-433` documents the PUT (authed) and GET
(`security: []`).

The gateway ignores `DATABASE_URL`: `cmd/gateway/main.go:35` always builds
`store.NewMemory()`. (Compose still injects `DATABASE_URL` and
`db/migrations/` + `Makefile migrate-*` exist, but nothing reads them at
runtime — see `Dockerfile:7`: "reserved for future Postgres wiring".) All
upload metadata is therefore ephemeral on restart.

Durable bytes against ephemeral rows is incoherent: S3 objects would outlive
their rows, with no owner to garbage-collect orphans. There is also no S3 or
MinIO client, bucket, or CI service anywhere in the repo today.

## Decision

Do NOT move blobs to S3/MinIO now. Keep in-memory blobs.

Revisit only after, in order: (a) the hardened write path ships
([ADR-0002](0002-harden-upload-write-path.md)), and (b) upload metadata goes
durable via Postgres wiring.

When revisited, the agreed shape is: proxy bytes through the gateway (not
presigned URLs — owner checks in `handleUploadBlobPut` must stay
enforceable), `minio-go` client, server-derived `uploads/{uuid}` object keys
(never user filenames), bucket bootstrap plus lifecycle/GC for orphaned
objects, and MinIO in CI — no fallback-only testing.

## Consequences

- Memory cost stays bounded by the 5 MiB cap; restart wipes uploads + bytes
  together, so no orphan GC problem can arise.
- Confirmed-without-bytes rows remain possible until ADR-0002 lands (accepted
  gap; frontend never PUTs today).
- S3 work stays blocked on Postgres wiring; any presigned-URL shortcut would
  need its own ADR since it bypasses gateway auth.
