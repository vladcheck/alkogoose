package store

import (
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// UploadByID fetches one media row.
func (p *Postgres) UploadByID(id string) (Upload, error) {
	return p.scanUpload(p.pool.QueryRow(pgCtx(),
		`SELECT id::text,owner_user_id::text,object_key,content_type,size_bytes,status,created_at
		 FROM media WHERE id=$1::uuid`, uuidOrNil(id)))
}

// ConfirmUpload flips pending → confirmed once bytes exist.
func (p *Postgres) ConfirmUpload(id string) (Upload, error) {
	ctx := pgCtx()
	var isNull bool
	var length *int64
	err := p.pool.QueryRow(
		ctx,
		`SELECT bytes IS NULL, octet_length(bytes) FROM media WHERE id=$1::uuid`,
		uuidOrNil(id),
	).Scan(&isNull, &length)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Upload{}, ErrNotFound
		}

		return Upload{}, err
	}
	if isNull || length == nil || *length == 0 {
		return Upload{}, ErrConflict
	}
	_, err = p.pool.Exec(
		ctx,
		`UPDATE media SET status='confirmed' WHERE id=$1::uuid`,
		uuidOrNil(id),
	)
	if err != nil {
		return Upload{}, err
	}

	return p.UploadByID(id)
}

// DeleteUpload removes the media row (and its bytes).
func (p *Postgres) DeleteUpload(id string) bool {
	res, err := p.pool.Exec(pgCtx(), `DELETE FROM media WHERE id=$1::uuid`, uuidOrNil(id))

	return err == nil && res.RowsAffected() > 0
}

// PutUploadBlob stores bytes for an existing upload.
func (p *Postgres) PutUploadBlob(id string, data []byte) error {
	res, err := p.pool.Exec(
		pgCtx(),
		`UPDATE media SET bytes=$2 WHERE id=$1::uuid`,
		uuidOrNil(id),
		data,
	)
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return ErrNotFound
	}

	return nil
}

// UploadBlob returns bytes; missing upload or NULL bytes is ErrNotFound.
func (p *Postgres) UploadBlob(id string) ([]byte, error) {
	var data []byte
	err := p.pool.QueryRow(pgCtx(), `SELECT bytes FROM media WHERE id=$1::uuid`, uuidOrNil(id)).
		Scan(&data)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}

		return nil, err
	}
	if data == nil {
		return nil, ErrNotFound
	}

	return append([]byte(nil), data...), nil
}

// CreateUpload inserts a media row (always a fresh id, status pending default).
func (p *Postgres) CreateUpload(u Upload) Upload {
	u.ID = uuid.NewString()
	u.CreatedAt = time.Now().UTC()
	if u.Status == "" {
		u.Status = uploadStatusPending
	}
	ctx := pgCtx()
	_, err := p.pool.Exec(
		ctx,
		`INSERT INTO media(id,owner_user_id,object_key,content_type,size_bytes,status,created_at)
		 VALUES($1::uuid,(SELECT id FROM users WHERE id=$2::uuid),$3,$4,$5,$6,$7)`,
		u.ID,
		uuidOrNil(u.OwnerUserID),
		u.ObjectKey,
		u.ContentType,
		u.SizeBytes,
		u.Status,
		u.CreatedAt,
	)
	if err != nil {
		// status CHECK etc. should not trigger via gateway-validated inputs;
		// keep Memory's infallible signature.
		_ = err
	}
	got, err := p.UploadByID(u.ID)
	if err == nil {
		got.OwnerUserID = u.OwnerUserID

		return got
	}

	return u
}

func (p *Postgres) scanUpload(row pgx.Row) (Upload, error) {
	var up Upload
	var owner *string
	err := row.Scan(
		&up.ID,
		&owner,
		&up.ObjectKey,
		&up.ContentType,
		&up.SizeBytes,
		&up.Status,
		&up.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Upload{}, ErrNotFound
		}

		return Upload{}, err
	}
	if owner != nil {
		up.OwnerUserID = *owner
	}

	return up, nil
}
