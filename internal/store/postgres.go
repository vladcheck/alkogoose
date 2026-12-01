package store

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Postgres is a pgx-backed Store implementation. It mirrors Memory semantics
// (same domain errors, same idempotency, same defaults) so the gateway can
// run wholly on Postgres with no hybrid reads.
//
// Schema notes (see db/migrations/0002_uploads_blob.sql):
//   - media.bytes holds upload blobs (NULL = no bytes yet).
//   - profiles.age_verified / avatar_url persist Profile fields missing in 0001.
//   - products.photo_urls persists catalog photo URL strings.
//   - orders.user_id has no FK so DeleteUser can keep order history alive.
//   - users e-mail is matched case-insensitively (lower() unique index).
//
// Known deviations from Memory (all test/ghost-only, never hit via gateway
// because currentUser 401s for deleted users before touching the store):
//   - cart/address/profile writes for nonexistent users fail on the surviving
//     FKs (mapped to ErrNotFound); Memory would accept them.
//   - feedback referencing a nonexistent product is skipped; Memory keeps it.
//   - cart/order line order and product tag order are normalized
//     (ORDER BY product_id / tag); Memory preserves insertion order.
//   - order creation over a ghost cart line (product deleted mid-flight;
//     no product-delete endpoint exists) drops the line via the products
//     JOIN, while Memory returns ErrNotFound; kept in sync by convention.
type Postgres struct {
	pool *pgxpool.Pool
}

var _ Store = (*Postgres)(nil)

// NewPostgres connects to Postgres via connStr (DATABASE_URL) and pings it.
func NewPostgres(ctx context.Context, connStr string) (*Postgres, error) {
	pool, err := pgxpool.New(ctx, connStr)
	if err != nil {
		return nil, err
	}
	err = pool.Ping(ctx)
	if err != nil {
		pool.Close()

		return nil, err
	}

	return &Postgres{pool: pool}, nil
}

// Close releases the pool.
func (p *Postgres) Close() {
	p.pool.Close()
}

func pgCtx() context.Context { return context.Background() }

func pgConflict(err error) bool {
	var pgErr *pgconn.PgError

	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func pgFK(err error) bool {
	var pgErr *pgconn.PgError

	return errors.As(err, &pgErr) && pgErr.Code == "23503"
}

// uuidOrNil passes valid UUID strings through for $n::uuid casts, NULL otherwise.
func uuidOrNil(s string) any {
	id, err := uuid.Parse(s)
	if err == nil {
		return id.String()
	}

	return nil
}

func normPage(page, pageSize int) (int, int) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}

	return page, pageSize
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [8]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}

	return string(b[i:])
}

// pgExec covers the Query/Exec surface shared by *pgxpool.Pool and pgx.Tx.
type pgExec interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}
