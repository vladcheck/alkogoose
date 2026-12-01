package store

import (
	"context"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/vladcheck/alkogoose/internal/auth"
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
	if err := pool.Ping(ctx); err != nil {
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
	if id, err := uuid.Parse(s); err == nil {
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

// CreateUser inserts an account; duplicate e-mail (any case) is ErrConflict.
func (p *Postgres) CreateUser(email, hash string, role auth.UserRole) (User, error) {
	ctx := pgCtx()
	u := User{
		ID:           uuid.NewString(),
		Email:        email,
		PasswordHash: hash,
		Role:         role,
		CreatedAt:    time.Now().UTC(),
	}
	_, err := p.pool.Exec(ctx,
		`INSERT INTO users(id,email,password_hash,role,created_at) VALUES($1,$2,$3,$4,$5)`,
		u.ID, email, hash, role, u.CreatedAt)
	if err != nil {
		if pgConflict(err) {
			return User{}, ErrConflict
		}

		return User{}, err
	}
	// Mirror Memory: every account has a profile row.
	_, _ = p.pool.Exec(
		ctx,
		`INSERT INTO profiles(user_id) VALUES($1) ON CONFLICT(user_id) DO NOTHING`,
		u.ID,
	)

	return u, nil
}

// UserByID fetches an account by id.
func (p *Postgres) UserByID(id string) (User, error) {
	var u User
	err := p.pool.QueryRow(
		pgCtx(),
		`SELECT id,email,password_hash,role,created_at FROM users WHERE id=$1::uuid`,
		uuidOrNil(id),
	).Scan(
		&u.ID, &u.Email, &u.PasswordHash, &u.Role, &u.CreatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return User{}, ErrNotFound
		}

		return User{}, err
	}

	return u, nil
}

// UserByEmail fetches an account by e-mail, case-insensitively like Memory.
func (p *Postgres) UserByEmail(email string) (User, error) {
	var u User
	err := p.pool.QueryRow(
		pgCtx(),
		`SELECT id,email,password_hash,role,created_at FROM users WHERE lower(email)=lower($1)`,
		email,
	).Scan(
		&u.ID, &u.Email, &u.PasswordHash, &u.Role, &u.CreatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return User{}, ErrNotFound
		}

		return User{}, err
	}

	return u, nil
}

// SetUserRole updates the role of an existing account.
func (p *Postgres) SetUserRole(id string, role auth.UserRole) (User, error) {
	var u User
	err := p.pool.QueryRow(
		pgCtx(),
		`UPDATE users SET role=$2 WHERE id=$1::uuid RETURNING id,email,password_hash,role,created_at`,
		uuidOrNil(id),
		role,
	).Scan(&u.ID, &u.Email, &u.PasswordHash, &u.Role, &u.CreatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return User{}, ErrNotFound
		}

		return User{}, err
	}

	return u, nil
}

// ListUsers returns accounts sorted by e-mail (byte order, like Memory).
func (p *Postgres) ListUsers(page, pageSize int) ([]User, int) {
	ctx := pgCtx()
	page, pageSize = normPage(page, pageSize)
	var total int
	if err := p.pool.QueryRow(ctx, `SELECT count(*) FROM users`).Scan(&total); err != nil {
		return []User{}, 0
	}
	rows, err := p.pool.Query(ctx,
		`SELECT id,email,password_hash,role,created_at FROM users
		 ORDER BY email COLLATE "C" LIMIT $1 OFFSET $2`, pageSize, (page-1)*pageSize)
	if err != nil {
		return []User{}, total
	}
	defer rows.Close()
	out := []User{}
	for rows.Next() {
		var u User
		if err := rows.Scan(&u.ID, &u.Email, &u.PasswordHash, &u.Role, &u.CreatedAt); err != nil {
			return []User{}, total
		}
		out = append(out, u)
	}

	return out, total
}

// ProfileOf returns the profile row, or a zero profile for unknown users.
func (p *Postgres) ProfileOf(userID string) Profile {
	var (
		fullName, avatarURL string
		birth               *string
		avatarMedia         *string
		ageVerified         bool
	)
	err := p.pool.QueryRow(
		pgCtx(),
		`SELECT full_name, to_char(birthdate,'YYYY-MM-DD'), avatar_media_id::text, age_verified, avatar_url
		 FROM profiles WHERE user_id=$1::uuid`,
		uuidOrNil(userID),
	).Scan(
		&fullName, &birth, &avatarMedia, &ageVerified, &avatarURL)
	if err != nil {
		return Profile{
			UserID: userID, FullName: "", Birthdate: "", AvatarURL: "", AvatarMedia: "",
			AgeVerified: false,
		}
	}
	pr := Profile{
		UserID: userID, FullName: fullName, Birthdate: "", AvatarMedia: "",
		AgeVerified: ageVerified, AvatarURL: avatarURL,
	}
	if birth != nil {
		pr.Birthdate = *birth
	}
	if avatarMedia != nil {
		pr.AvatarMedia = *avatarMedia
		if pr.AvatarURL == "" {
			pr.AvatarURL = "/v1/uploads/" + *avatarMedia + "/blob"
		}
	}

	return pr
}

// UpdateProfile applies fn and upserts the row. Writes for nonexistent users
// cannot satisfy the profiles FK, so they return the computed profile without
// persisting (Memory persists them; unreachable via gateway).
func (p *Postgres) UpdateProfile(userID string, fn func(*Profile)) Profile {
	cur := p.ProfileOf(userID)
	fn(&cur)
	_, _ = p.pool.Exec(
		pgCtx(),
		`INSERT INTO profiles(user_id,full_name,birthdate,avatar_media_id,avatar_url,age_verified,updated_at)
		 VALUES($1::uuid,$2,NULLIF($3,'')::date,(SELECT id FROM media WHERE id=$4::uuid),$5,$6,now())
		 ON CONFLICT(user_id) DO UPDATE SET
		   full_name=EXCLUDED.full_name, birthdate=EXCLUDED.birthdate,
		   avatar_media_id=EXCLUDED.avatar_media_id, avatar_url=EXCLUDED.avatar_url,
		   age_verified=EXCLUDED.age_verified, updated_at=now()`,
		uuidOrNil(
			userID,
		),
		cur.FullName,
		cur.Birthdate,
		uuidOrNil(cur.AvatarMedia),
		cur.AvatarURL,
		cur.AgeVerified,
	)

	return cur
}

// MarkUserAgeVerified flags the profile; no-op persistence for ghost users.
func (p *Postgres) MarkUserAgeVerified(userID string) {
	ctx := pgCtx()
	res, err := p.pool.Exec(
		ctx,
		`UPDATE profiles SET age_verified=true, updated_at=now() WHERE user_id=$1::uuid`,
		uuidOrNil(userID),
	)
	if err == nil && res.RowsAffected() > 0 {
		return
	}
	_, _ = p.pool.Exec(
		ctx,
		`INSERT INTO profiles(user_id,age_verified) VALUES($1::uuid,true) ON CONFLICT(user_id) DO UPDATE SET age_verified=true, updated_at=now()`,
		uuidOrNil(userID),
	)
}

// AddAddress inserts a delivery address with a generated id.
func (p *Postgres) AddAddress(a Address) Address {
	a.ID = uuid.NewString()
	_, err := p.pool.Exec(pgCtx(),
		`INSERT INTO addresses(id,user_id,label,line,city,postal_code,is_default,created_at)
		 VALUES($1,$2::uuid,$3,$4,$5,$6,$7,now())`,
		a.ID, uuidOrNil(a.UserID), a.Label, a.Line, a.City, a.Postal, a.IsDefault)
	if err != nil {
		// FK miss on a ghost user: still return the addressed value like Memory.
		_ = err
	}

	return a
}

// DeleteAddress removes one address of one user.
func (p *Postgres) DeleteAddress(userID, id string) bool {
	res, err := p.pool.Exec(
		pgCtx(),
		`DELETE FROM addresses WHERE id=$1::uuid AND user_id=$2::uuid`,
		uuidOrNil(id),
		uuidOrNil(userID),
	)

	return err == nil && res.RowsAffected() > 0
}

// AddressesOf lists addresses oldest-first (Memory insertion order).
func (p *Postgres) AddressesOf(userID string) []Address {
	rows, err := p.pool.Query(pgCtx(),
		`SELECT id,label,line,city,postal_code,is_default FROM addresses
		 WHERE user_id=$1::uuid ORDER BY created_at,id`, uuidOrNil(userID))
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []Address
	for rows.Next() {
		var a Address
		a.UserID = userID
		if err := rows.Scan(
			&a.ID,
			&a.Label,
			&a.Line,
			&a.City,
			&a.Postal,
			&a.IsDefault,
		); err != nil {
			return out
		}
		out = append(out, a)
	}

	return out
}

const productCols = `id,sku,name,description,kind,brand,abv_bp,volume_ml,vintage_year,price_minor,currency,in_stock,created_at,photo_urls`

func scanProductRow(rows pgx.Rows) (Product, error) {
	var pr Product
	var desc string
	err := rows.Scan(&pr.ID, &pr.SKU, &pr.Name, &desc, &pr.Kind, &pr.Brand,
		&pr.AbvBp, &pr.VolumeMl, &pr.VintageYear, &pr.PriceMinor, &pr.Currency,
		&pr.InStock, &pr.CreatedAt, &pr.PhotoURLs, &pr.Tags)
	pr.Description = desc
	if pr.PhotoURLs == nil {
		pr.PhotoURLs = []string{}
	}
	if pr.Tags == nil {
		pr.Tags = []string{}
	}

	return pr, err
}

func productTagsSubquery() string {
	return `(SELECT COALESCE(array_agg(tag ORDER BY tag),'{}') FROM product_tags WHERE product_id=products.id)`
}

// insertProductRow inserts product + tags; caller maps 23505 to ErrConflict.
func (p *Postgres) insertProductRow(ctx context.Context, pr Product) error {
	if pr.PhotoURLs == nil {
		pr.PhotoURLs = []string{}
	}
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(
		ctx,
		`INSERT INTO products(id,sku,name,description,kind,brand,abv_bp,volume_ml,vintage_year,price_minor,currency,in_stock,created_at,updated_at,photo_urls)
		 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$13,$14)`,
		pr.ID,
		pr.SKU,
		pr.Name,
		pr.Description,
		pr.Kind,
		pr.Brand,
		pr.AbvBp,
		pr.VolumeMl,
		pr.VintageYear,
		pr.PriceMinor,
		pr.Currency,
		pr.InStock,
		pr.CreatedAt,
		pr.PhotoURLs,
	); err != nil {
		return err
	}
	for _, t := range pr.Tags {
		if _, err := tx.Exec(
			ctx,
			`INSERT INTO product_tags(product_id,tag) VALUES($1,$2) ON CONFLICT DO NOTHING`,
			pr.ID,
			t,
		); err != nil {
			return err
		}
	}

	return tx.Commit(ctx)
}

// SeedProduct inserts unless the SKU exists (then returns the existing row).
func (p *Postgres) SeedProduct(pr Product) Product {
	if existing, err := p.productBySKU(pr.SKU); err == nil {
		_ = ensureShopsAndStock(pgCtx(), p.pool, []string{existing.ID})

		return existing
	}
	if pr.ID == "" {
		pr.ID = uuid.NewString()
	}
	if pr.Currency == "" {
		pr.Currency = "RUB"
	}
	pr.CreatedAt = time.Now().UTC()
	if err := p.insertProductRow(pgCtx(), pr); err != nil {
		if existing, err2 := p.productBySKU(pr.SKU); err2 == nil {
			_ = ensureShopsAndStock(pgCtx(), p.pool, []string{existing.ID})

			return existing
		}
	}
	_ = ensureShopsAndStock(pgCtx(), p.pool, []string{pr.ID})
	if got, err := p.ProductByID(pr.ID); err == nil {
		return got
	}

	return pr
}

func (p *Postgres) productBySKU(sku string) (Product, error) {
	rows, err := p.pool.Query(pgCtx(),
		`SELECT `+productCols+`,`+productTagsSubquery()+` FROM products WHERE sku=$1`, sku)
	if err != nil {
		return Product{}, err
	}
	defer rows.Close()
	if !rows.Next() {
		return Product{}, ErrNotFound
	}
	pr, err := scanProductRow(rows)
	if err != nil {
		return Product{}, err
	}

	return pr, nil
}

// CreateProduct inserts a new product; duplicate SKU is ErrConflict.
func (p *Postgres) CreateProduct(pr Product) (Product, error) {
	pr.ID = uuid.NewString()
	pr.CreatedAt = time.Now().UTC()
	if pr.Currency == "" {
		pr.Currency = "RUB"
	}
	if err := p.insertProductRow(pgCtx(), pr); err != nil {
		if pgConflict(err) {
			return Product{}, ErrConflict
		}

		return Product{}, err
	}
	_ = ensureShopsAndStock(pgCtx(), p.pool, []string{pr.ID})
	if got, err := p.ProductByID(pr.ID); err == nil {
		return got, nil
	}

	return pr, nil
}

// ProductByID fetches one product with tags.
func (p *Postgres) ProductByID(id string) (Product, error) {
	rows, err := p.pool.Query(
		pgCtx(),
		`SELECT `+productCols+`,`+productTagsSubquery()+` FROM products WHERE id=$1::uuid`,
		uuidOrNil(id),
	)
	if err != nil {
		return Product{}, err
	}
	defer rows.Close()
	if !rows.Next() {
		return Product{}, ErrNotFound
	}

	return scanProductRow(rows)
}

// productFilterWhere builds the WHERE clause mirroring matchFilter.
func productFilterWhere(f ProductFilter, args *[]any) string {
	var conds []string
	if f.Kind != "" {
		*args = append(*args, strings.ToLower(f.Kind))
		conds = append(conds, `lower(kind)=$`+itoa(len(*args)))
	}
	if f.Brand != "" {
		*args = append(*args, strings.ToLower(f.Brand))
		conds = append(conds, `lower(brand)=$`+itoa(len(*args)))
	}
	if f.HasMin {
		*args = append(*args, f.MinPrice)
		conds = append(conds, `price_minor>=$`+itoa(len(*args)))
	}
	if f.HasMax {
		*args = append(*args, f.MaxPrice)
		conds = append(conds, `price_minor<=$`+itoa(len(*args)))
	}
	if f.MinAbv != 0 {
		*args = append(*args, f.MinAbv)
		conds = append(conds, `abv_bp>=$`+itoa(len(*args)))
	}
	if f.MaxAbv != 0 {
		*args = append(*args, f.MaxAbv)
		conds = append(conds, `abv_bp<=$`+itoa(len(*args)))
	}
	if f.MinVintage != 0 {
		*args = append(*args, f.MinVintage)
		conds = append(conds, `vintage_year>=$`+itoa(len(*args)))
	}
	if f.MaxVintage != 0 {
		*args = append(*args, f.MaxVintage)
		conds = append(conds, `vintage_year<=$`+itoa(len(*args)))
	}
	if f.Query != "" {
		q := strings.ToLower(f.Query)
		q = strings.ReplaceAll(q, `\`, `\\`)
		q = strings.ReplaceAll(q, `%`, `\%`)
		q = strings.ReplaceAll(q, `_`, `\_`)
		*args = append(*args, `%`+q+`%`)
		n := itoa(len(*args))
		conds = append(
			conds,
			`lower(name||' '||coalesce(description,'')||' '||coalesce((SELECT string_agg(tag,' ') FROM product_tags WHERE product_id=products.id),'')) LIKE $`+n+` ESCAPE '\'`,
		)
	}
	if len(conds) == 0 {
		return ""
	}

	return "WHERE " + strings.Join(conds, " AND ")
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

// ListProducts filters + paginates the catalog.
func (p *Postgres) ListProducts(f ProductFilter, page, pageSize int) ([]Product, int) {
	ctx := pgCtx()
	page, pageSize = normPage(page, pageSize)
	args := make([]any, 2, 4)
	where := productFilterWhere(f, &args)
	var total int
	if err := p.pool.QueryRow(ctx, `SELECT count(*) FROM products `+where, args...).
		Scan(&total); err != nil {
		return []Product{}, 0
	}
	args = append(args, pageSize, (page-1)*pageSize)
	rows, err := p.pool.Query(ctx,
		`SELECT `+productCols+`,`+productTagsSubquery()+` FROM products `+where+
			` ORDER BY created_at,id LIMIT $`+itoa(len(args)-1)+` OFFSET $`+itoa(len(args)), args...)
	if err != nil {
		return []Product{}, total
	}
	defer rows.Close()
	out := []Product{}
	for rows.Next() {
		pr, err := scanProductRow(rows)
		if err != nil {
			return []Product{}, total
		}
		out = append(out, pr)
	}

	return out, total
}

// UpdateProduct applies fn then persists scalars, tags and photo URLs.
func (p *Postgres) UpdateProduct(id string, fn func(*Product)) (Product, error) {
	ctx := pgCtx()
	cur, err := p.ProductByID(id)
	if err != nil {
		return Product{}, err
	}
	fn(&cur)
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return Product{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if cur.PhotoURLs == nil {
		cur.PhotoURLs = []string{}
	}
	cmd, err := tx.Exec(
		ctx,
		`UPDATE products SET sku=$2,name=$3,description=$4,kind=$5,brand=$6,abv_bp=$7,
		 volume_ml=$8,vintage_year=$9,price_minor=$10,currency=$11,in_stock=$12,updated_at=now(),photo_urls=$13
		 WHERE id=$1::uuid`,
		uuidOrNil(id),
		cur.SKU,
		cur.Name,
		cur.Description,
		cur.Kind,
		cur.Brand,
		cur.AbvBp,
		cur.VolumeMl,
		cur.VintageYear,
		cur.PriceMinor,
		cur.Currency,
		cur.InStock,
		cur.PhotoURLs,
	)
	if err != nil {
		if pgConflict(err) {
			return Product{}, ErrConflict
		}

		return Product{}, err
	}
	if cmd.RowsAffected() == 0 {
		return Product{}, ErrNotFound
	}
	if _, err := tx.Exec(
		ctx,
		`DELETE FROM product_tags WHERE product_id=$1::uuid`,
		uuidOrNil(id),
	); err != nil {
		return Product{}, err
	}
	for _, t := range cur.Tags {
		if _, err := tx.Exec(
			ctx,
			`INSERT INTO product_tags(product_id,tag) VALUES($1::uuid,$2) ON CONFLICT DO NOTHING`,
			uuidOrNil(id),
			t,
		); err != nil {
			return Product{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return Product{}, err
	}

	return p.ProductByID(id)
}

func (p *Postgres) productExists(ctx context.Context, id string) bool {
	var one int

	return p.pool.QueryRow(ctx, `SELECT 1 FROM products WHERE id=$1::uuid`, uuidOrNil(id)).
		Scan(&one) ==
		nil
}

// ReplaceCart validates every line (unknown product → ErrNotFound, qty < 1 →
// ErrConflict, per-line product check first like Memory), rejects qty above
// the picked shop's live stock, then swaps the cart.
func (p *Postgres) ReplaceCart(userID string, lines []CartLine) error {
	ctx := pgCtx()
	for _, l := range lines {
		if !p.productExists(ctx, l.ProductID) {
			return ErrNotFound
		}
		if l.Qty < 1 {
			return ErrConflict
		}
	}
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(
		ctx,
		`INSERT INTO carts(user_id) VALUES($1::uuid) ON CONFLICT(user_id) DO UPDATE SET updated_at=now()`,
		uuidOrNil(userID),
	); err != nil {
		if pgFK(err) {
			return ErrNotFound
		}

		return err
	}
	var shopID string
	if err := tx.QueryRow(ctx, `SELECT COALESCE(shop_id::text,'') FROM carts WHERE user_id=$1::uuid`, uuidOrNil(userID)).
		Scan(&shopID); err != nil {
		return err
	}
	if shopID != "" {
		var pids []string
		for _, l := range lines {
			pids = append(pids, l.ProductID)
		}
		if err := ensureShopsAndStock(ctx, tx, pids); err != nil {
			return err
		}
		var short []StockShortage
		for _, l := range lines {
			var name string
			var have int
			if err := tx.QueryRow(
				ctx,
				`SELECT pr.name, COALESCE((SELECT qty FROM product_stock WHERE product_id=$1::uuid AND shop_id=$2::uuid),0)
				 FROM products pr WHERE pr.id=$1::uuid`,
				uuidOrNil(l.ProductID),
				uuidOrNil(shopID),
			).Scan(&name, &have); err != nil {
				return err
			}
			if l.Qty > have {
				short = append(
					short,
					StockShortage{ProductID: l.ProductID, Name: name, Want: l.Qty, Have: have},
				)
			}
		}
		if len(short) > 0 {
			return &InsufficientStockError{Items: short}
		}
	}
	if _, err := tx.Exec(
		ctx,
		`DELETE FROM cart_items WHERE cart_user_id=$1::uuid`,
		uuidOrNil(userID),
	); err != nil {
		return err
	}
	for _, l := range lines {
		var price int64
		if err := tx.QueryRow(ctx, `SELECT price_minor FROM products WHERE id=$1::uuid`, uuidOrNil(l.ProductID)).
			Scan(&price); err != nil {
			return err
		}
		if _, err := tx.Exec(
			ctx,
			`INSERT INTO cart_items(cart_user_id,product_id,qty,unit_price_minor) VALUES($1::uuid,$2::uuid,$3,$4)`,
			uuidOrNil(userID),
			uuidOrNil(l.ProductID),
			l.Qty,
			price,
		); err != nil {
			return err
		}
	}

	return tx.Commit(ctx)
}

// CartShopOf returns the cart's picked shop id ("" when none picked).
func (p *Postgres) CartShopOf(userID string) string {
	var shopID string
	if err := p.pool.QueryRow(pgCtx(),
		`SELECT COALESCE(shop_id::text,'') FROM carts WHERE user_id=$1::uuid`,
		uuidOrNil(userID)).Scan(&shopID); err != nil {
		return ""
	}

	return shopID
}

// SetCartShop picks the shop for the cart; switching to a different shop
// wipes all lines (no carry-over). Unknown shop → ErrNotFound.
func (p *Postgres) SetCartShop(userID, shopID string) error {
	ctx := pgCtx()
	if shopID != "" {
		var one int
		if err := p.pool.QueryRow(ctx, `SELECT 1 FROM shops WHERE id=$1::uuid`, uuidOrNil(shopID)).
			Scan(&one); err != nil {
			return ErrNotFound
		}
	}
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(
		ctx,
		`INSERT INTO carts(user_id) VALUES($1::uuid) ON CONFLICT(user_id) DO UPDATE SET updated_at=now()`,
		uuidOrNil(userID),
	); err != nil {
		if pgFK(err) {
			return ErrNotFound
		}

		return err
	}
	var cur string
	if err := tx.QueryRow(ctx, `SELECT COALESCE(shop_id::text,'') FROM carts WHERE user_id=$1::uuid`, uuidOrNil(userID)).
		Scan(&cur); err != nil {
		return err
	}
	if cur != shopID {
		if _, err := tx.Exec(
			ctx,
			`DELETE FROM cart_items WHERE cart_user_id=$1::uuid`,
			uuidOrNil(userID),
		); err != nil {
			return err
		}
		if _, err := tx.Exec(
			ctx,
			`UPDATE carts SET shop_id=$2::uuid WHERE user_id=$1::uuid`,
			uuidOrNil(userID),
			uuidOrNil(shopID),
		); err != nil {
			return err
		}
	}

	return tx.Commit(ctx)
}

// SyncCart clamps over-qty lines to live shop stock and drops out-of-stock
// lines, persisting the result and reporting the before→after diff. The
// signature reports in-sync on DB errors, so failures are logged
// server-side to stay diagnosable.
func (p *Postgres) SyncCart(userID string) (before, after []CartLine, changes []CartSyncChange) {
	ctx := pgCtx()
	before = p.CartOf(userID)
	shopID := p.CartShopOf(userID)
	if shopID == "" {
		return before, slices.Clone(before), nil
	}
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		log.Printf("store: SyncCart begin for user %s: %v", userID, err)

		return before, slices.Clone(before), nil
	}
	defer func() { _ = tx.Rollback(ctx) }()
	for _, l := range before {
		var have int
		if err := tx.QueryRow(
			ctx,
			`SELECT COALESCE((SELECT qty FROM product_stock WHERE product_id=$1::uuid AND shop_id=$2::uuid),0)`,
			uuidOrNil(l.ProductID),
			uuidOrNil(shopID),
		).Scan(&have); err != nil {
			log.Printf("store: SyncCart stock read for user %s: %v", userID, err)

			return before, slices.Clone(before), nil
		}
		switch {
		case have <= 0:
			changes = append(changes, CartSyncChange{ProductID: l.ProductID, Before: l.Qty, After: 0})
		case l.Qty > have:
			changes = append(
				changes,
				CartSyncChange{ProductID: l.ProductID, Before: l.Qty, After: have},
			)
			after = append(after, CartLine{ProductID: l.ProductID, Qty: have})
		default:
			after = append(after, l)
		}
	}
	if len(changes) > 0 {
		for _, c := range changes {
			if c.After == 0 {
				if _, err := tx.Exec(
					ctx,
					`DELETE FROM cart_items WHERE cart_user_id=$1::uuid AND product_id=$2::uuid`,
					uuidOrNil(userID),
					uuidOrNil(c.ProductID),
				); err != nil {
					log.Printf("store: SyncCart drop line for user %s: %v", userID, err)

					return before, slices.Clone(before), nil
				}
			} else if _, err := tx.Exec(ctx, `UPDATE cart_items SET qty=$3 WHERE cart_user_id=$1::uuid AND product_id=$2::uuid`,
				uuidOrNil(userID), uuidOrNil(c.ProductID), c.After); err != nil {
				log.Printf("store: SyncCart clamp line for user %s: %v", userID, err)

				return before, slices.Clone(before), nil
			}
		}
		if err := tx.Commit(ctx); err != nil {
			log.Printf("store: SyncCart commit for user %s: %v", userID, err)

			return before, slices.Clone(before), nil
		}
	}

	return before, after, changes
}

// CartOf returns lines ordered by product_id (insertion order is not stored).
func (p *Postgres) CartOf(userID string) []CartLine {
	rows, err := p.pool.Query(
		pgCtx(),
		`SELECT product_id::text,qty FROM cart_items WHERE cart_user_id=$1::uuid ORDER BY product_id`,
		uuidOrNil(userID),
	)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []CartLine
	for rows.Next() {
		var l CartLine
		if err := rows.Scan(&l.ProductID, &l.Qty); err != nil {
			return out
		}
		out = append(out, l)
	}

	return out
}

// ClearCart empties the lines but keeps the picked shop (like Memory).
func (p *Postgres) ClearCart(userID string) {
	_, _ = p.pool.Exec(
		pgCtx(),
		`DELETE FROM cart_items WHERE cart_user_id=$1::uuid`,
		uuidOrNil(userID),
	)
}

// SuggestSlot returns the next slot after busy, wrapping around.
func (p *Postgres) SuggestSlot(busy string) string {
	for i, s := range Slots {
		if s == busy {
			return Slots[(i+1)%len(Slots)]
		}
	}

	return Slots[0]
}

// NotePaymentSucceeded clears the buyer's cart lines but keeps the picked
// shop (like Memory and ClearCart): the next order starts at the same shop.
func (p *Postgres) NotePaymentSucceeded(orderID string) {
	ctx := pgCtx()
	var userID string
	if err := p.pool.QueryRow(ctx, `SELECT user_id::text FROM orders WHERE id=$1::uuid`, uuidOrNil(orderID)).
		Scan(&userID); err != nil {
		return
	}
	_, _ = p.pool.Exec(ctx, `DELETE FROM cart_items WHERE cart_user_id=$1::uuid`, uuidOrNil(userID))
}

// DeleteUser hard-deletes account rows; orders/payments/feedback survive.
func (p *Postgres) DeleteUser(userID string) error {
	res, err := p.pool.Exec(pgCtx(), `DELETE FROM users WHERE id=$1::uuid`, uuidOrNil(userID))
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return ErrNotFound
	}

	return nil
}

func (p *Postgres) CreateOrderFromCart(userID, slot string) (Order, error) {
	ctx := pgCtx()
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return Order{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	o, err := p.createOrderTx(ctx, tx, userID, slot, nil)
	if err != nil {
		return Order{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Order{}, err
	}

	return o, nil
}

// RecreateOrder builds a fresh order from the current cart minus the dead
// lines of an unpayable order; the conflicted order stays unpayable.
func (p *Postgres) RecreateOrder(userID, orderID, slot string) (Order, error) {
	ctx := pgCtx()
	o, err := p.scanOrder(ctx, orderID)
	if err != nil {
		return Order{}, err
	}
	if o.UserID != userID {
		return Order{}, ErrNotFound
	}
	if o.Status != "unpayable" {
		return Order{}, ErrConflict
	}
	// The fresh order rebuilds at the original order's shop: a cart picked
	// to another shop would mix shops, so reject and name the conflict
	// instead of silently re-pointing the cart.
	if cs := p.CartShopOf(userID); cs != "" && cs != o.ShopID {
		return Order{}, fmt.Errorf(
			"%w: cart picked to shop %s, order is at shop %s",
			ErrShopConflict,
			cs,
			o.ShopID,
		)
	}
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return Order{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	dead := map[string]bool{}
	rows, err := tx.Query(ctx,
		`SELECT oi.product_id::text, oi.qty, COALESCE(ps.qty,0)
		 FROM order_items oi LEFT JOIN product_stock ps
		   ON ps.product_id=oi.product_id AND ps.shop_id=$2::uuid
		 WHERE oi.order_id=$1::uuid`, uuidOrNil(orderID), uuidOrNil(o.ShopID))
	if err != nil {
		return Order{}, err
	}
	for rows.Next() {
		var pid string
		var qty, have int
		if err := rows.Scan(&pid, &qty, &have); err != nil {
			rows.Close()

			return Order{}, err
		}
		if have < qty {
			dead[pid] = true
		}
	}
	rows.Close()
	if slot == "" {
		slot = o.Slot
	}
	nu, err := p.createOrderTx(ctx, tx, userID, slot, dead)
	if err != nil {
		return Order{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Order{}, err
	}

	return nu, nil
}

type cartOrderLine struct {
	productID string
	qty       int
	name      string
	price     int64
}

// createOrderTx snapshots the cart at its picked shop into an order whose
// address line is the shop's address snapshot. Dead product ids (lost-race
// leftovers) and out-of-stock lines are silently dropped, then an emptied
// cart → ErrEmptyCart and remaining shortfalls → *InsufficientStockError.
// Nothing is written on refusal.
func (p *Postgres) createOrderTx(
	ctx context.Context,
	tx pgx.Tx,
	userID, slot string,
	dead map[string]bool,
) (Order, error) {
	rows, err := tx.Query(ctx,
		// No product-delete endpoint exists: ghost cart lines (if any) are
		// silently dropped by this JOIN, while Memory returns ErrNotFound
		// (see createOrderLocked) — kept in sync by convention.
		`SELECT ci.product_id::text, ci.qty, pr.name, pr.price_minor
		 FROM cart_items ci JOIN products pr ON pr.id=ci.product_id
		 WHERE ci.cart_user_id=$1::uuid ORDER BY ci.product_id`, uuidOrNil(userID))
	if err != nil {
		return Order{}, err
	}
	var raw []cartOrderLine
	for rows.Next() {
		var l cartOrderLine
		if err := rows.Scan(&l.productID, &l.qty, &l.name, &l.price); err != nil {
			rows.Close()

			return Order{}, err
		}
		raw = append(raw, l)
	}
	rows.Close()
	var shopID string
	if err := tx.QueryRow(ctx, `SELECT COALESCE(shop_id::text,'') FROM carts WHERE user_id=$1::uuid`, uuidOrNil(userID)).
		Scan(&shopID); err != nil {
		return Order{}, err
	}
	if shopID == "" {
		return Order{}, ErrNoShop
	}
	var pids []string
	for _, l := range raw {
		pids = append(pids, l.productID)
	}
	if err := ensureShopsAndStock(ctx, tx, pids); err != nil {
		return Order{}, err
	}
	var shopAddr string
	if err := tx.QueryRow(ctx, `SELECT address_line FROM shops WHERE id=$1::uuid`, uuidOrNil(shopID)).
		Scan(&shopAddr); err != nil {
		return Order{}, ErrNoShop
	}
	stock := map[string]int{}
	srows, err := tx.Query(
		ctx,
		`SELECT product_id::text, qty FROM product_stock WHERE shop_id=$1::uuid`,
		uuidOrNil(shopID),
	)
	if err != nil {
		return Order{}, err
	}
	for srows.Next() {
		var pid string
		var qty int
		if err := srows.Scan(&pid, &qty); err != nil {
			srows.Close()

			return Order{}, err
		}
		stock[pid] = qty
	}
	srows.Close()
	var lines []cartOrderLine
	for _, l := range raw {
		if dead[l.productID] {
			continue
		}
		if stock[l.productID] <= 0 {
			continue
		}
		lines = append(lines, l)
	}
	if len(lines) == 0 {
		return Order{}, ErrEmptyCart
	}
	if slot != "" {
		var busy bool
		// Pickup windows are per-shop capacity (each shop fulfills its own
		// orders), so only the same shop blocks the slot.
		if err := tx.QueryRow(
			ctx,
			`SELECT exists(SELECT 1 FROM orders WHERE slot=$1 AND shop_id=$2::uuid AND status NOT IN ('cancelled','delivered','unpayable'))`,
			slot,
			uuidOrNil(shopID),
		).Scan(&busy); err != nil {
			return Order{}, err
		}
		if busy {
			return Order{}, ErrSlotBusy
		}
	}
	var short []StockShortage
	for _, l := range lines {
		if have := stock[l.productID]; l.qty > have {
			short = append(
				short,
				StockShortage{ProductID: l.productID, Name: l.name, Want: l.qty, Have: have},
			)
		}
	}
	if len(short) > 0 {
		return Order{}, &InsufficientStockError{Items: short}
	}
	o := Order{
		ID: uuid.NewString(), UserID: userID, Status: "created", ShopID: shopID,
		Items: nil, TotalMinor: 0,
		AddressLine: shopAddr, Slot: slot, Currency: "RUB", CreatedAt: time.Now().UTC(),
	}
	for _, l := range lines {
		o.Items = append(
			o.Items,
			OrderItem{ProductID: l.productID, Name: l.name, Qty: l.qty, PriceMinor: l.price},
		)
		o.TotalMinor += int64(l.qty) * l.price
	}
	if _, err := tx.Exec(
		ctx,
		`INSERT INTO orders(id,user_id,status,shop_id,address_line,slot,total_minor,currency,created_at)
		 VALUES($1::uuid,$2,'created',$3::uuid,$4,$5,$6,'RUB',$7)`,
		o.ID,
		uuidOrNil(userID),
		uuidOrNil(o.ShopID),
		shopAddr,
		slot,
		o.TotalMinor,
		o.CreatedAt,
	); err != nil {
		if pgFK(err) {
			return Order{}, ErrNotFound
		}

		return Order{}, err
	}
	for _, it := range o.Items {
		if _, err := tx.Exec(ctx,
			`INSERT INTO order_items(order_id,product_id,name,qty,unit_price_minor)
			 VALUES($1::uuid,$2::uuid,$3,$4,$5)`,
			o.ID, uuidOrNil(it.ProductID), it.Name, it.Qty, it.PriceMinor); err != nil {
			return Order{}, err
		}
	}

	return o, nil
}

func (p *Postgres) scanOrder(ctx context.Context, orderID string) (Order, error) {
	var o Order
	err := p.pool.QueryRow(ctx,
		`SELECT id::text,user_id::text,status,COALESCE(shop_id::text,''),address_line,slot,total_minor,currency,created_at
		 FROM orders WHERE id=$1::uuid`, uuidOrNil(orderID)).
		Scan(
			&o.ID, &o.UserID, &o.Status, &o.ShopID, &o.AddressLine, &o.Slot, &o.TotalMinor, &o.Currency, &o.CreatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Order{}, ErrNotFound
		}

		return Order{}, err
	}
	rows, err := p.pool.Query(
		ctx,
		`SELECT product_id::text,name,qty,unit_price_minor FROM order_items WHERE order_id=$1::uuid ORDER BY product_id`,
		uuidOrNil(orderID),
	)
	if err != nil {
		return Order{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var it OrderItem
		if err := rows.Scan(&it.ProductID, &it.Name, &it.Qty, &it.PriceMinor); err != nil {
			return Order{}, err
		}
		o.Items = append(o.Items, it)
	}

	return o, nil
}

// OrdersOf lists a user's orders oldest-first.
func (p *Postgres) OrdersOf(userID string) []Order {
	ctx := pgCtx()
	rows, err := p.pool.Query(
		ctx,
		`SELECT id::text FROM orders WHERE user_id=$1::uuid ORDER BY created_at,id`,
		uuidOrNil(userID),
	)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil
		}
		ids = append(ids, id)
	}
	rows.Close()
	var out []Order
	for _, id := range ids {
		if o, err := p.scanOrder(ctx, id); err == nil {
			out = append(out, o)
		}
	}

	return out
}

// OrderByID fetches one order with items.
func (p *Postgres) OrderByID(id string) (Order, error) {
	return p.scanOrder(pgCtx(), id)
}

// SetOrderStatus overwrites the status unconditionally (like Memory).
func (p *Postgres) SetOrderStatus(id, status string) (Order, error) {
	res, err := p.pool.Exec(
		pgCtx(),
		`UPDATE orders SET status=$2 WHERE id=$1::uuid`,
		uuidOrNil(id),
		status,
	)
	if err != nil {
		return Order{}, err
	}
	if res.RowsAffected() == 0 {
		return Order{}, ErrNotFound
	}

	return p.OrderByID(id)
}

// CancelOrder cancels unless already paid/delivering/delivered; strangers get ErrNotFound.
func (p *Postgres) CancelOrder(userID, id string) (Order, error) {
	ctx := pgCtx()
	var owner, status string
	err := p.pool.QueryRow(ctx, `SELECT user_id::text,status FROM orders WHERE id=$1::uuid`, uuidOrNil(id)).
		Scan(&owner, &status)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Order{}, ErrNotFound
		}

		return Order{}, err
	}
	if owner != userID {
		return Order{}, ErrNotFound
	}
	switch status {
	case "paid", "delivering", "delivered":
		return Order{}, ErrConflict
	}
	if _, err := p.pool.Exec(
		ctx,
		`UPDATE orders SET status='cancelled' WHERE id=$1::uuid`,
		uuidOrNil(id),
	); err != nil {
		return Order{}, err
	}

	return p.OrderByID(id)
}

// CreatePayment is idempotent per order: repeats return the existing payment.
func (p *Postgres) CreatePayment(
	orderID string,
	amount int64,
	currency, provider string,
) (Payment, error) {
	ctx := pgCtx()
	var status string
	if err := p.pool.QueryRow(ctx, `SELECT status FROM orders WHERE id=$1::uuid`, uuidOrNil(orderID)).
		Scan(&status); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Payment{}, ErrNotFound
		}

		return Payment{}, err
	}
	// A conflicted order stays unpayable: no charge for a failed attempt.
	if status == "unpayable" {
		return Payment{}, ErrUnpayable
	}
	if existing, err := p.PaymentByOrder(orderID); err == nil {
		return existing, nil
	}
	pay := Payment{
		ID: uuid.NewString(), OrderID: orderID, Provider: provider,
		Status: "pending", AmountMinor: amount, Currency: currency,
		ProviderPayment: "", IdempotencyKey: uuid.NewString(), CreatedAt: time.Now().UTC(),
	}
	_, err := p.pool.Exec(
		ctx,
		`INSERT INTO payments(id,order_id,amount_minor,currency,status,provider,provider_payment_id,idempotency_key,created_at)
		 VALUES($1::uuid,$2::uuid,$3,$4,'pending',$5,'',$6,$7)
		 ON CONFLICT(order_id) DO NOTHING`,
		pay.ID,
		uuidOrNil(orderID),
		amount,
		currency,
		provider,
		pay.IdempotencyKey,
		pay.CreatedAt,
	)
	if err != nil {
		return Payment{}, err
	}
	if existing, err := p.PaymentByOrder(orderID); err == nil {
		if existing.ID != pay.ID {
			return existing, nil
		}
		pay = existing
	}
	_, _ = p.pool.Exec(
		ctx,
		`UPDATE orders SET status='payment_pending' WHERE id=$1::uuid AND status='created'`,
		uuidOrNil(orderID),
	)

	return pay, nil
}

func scanPayment(row pgx.Row) (Payment, error) {
	var pay Payment
	err := row.Scan(&pay.ID, &pay.OrderID, &pay.Provider, &pay.Status, &pay.AmountMinor,
		&pay.Currency, &pay.ProviderPayment, &pay.IdempotencyKey, &pay.CreatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Payment{}, ErrNotFound
		}

		return Payment{}, err
	}

	return pay, nil
}

// PaymentByID fetches one payment.
func (p *Postgres) PaymentByID(id string) (Payment, error) {
	return scanPayment(p.pool.QueryRow(
		pgCtx(),
		`SELECT id::text,order_id::text,provider,status,amount_minor,currency,provider_payment_id,idempotency_key,created_at
		 FROM payments WHERE id=$1::uuid`,
		uuidOrNil(id),
	))
}

// PaymentByOrder fetches the payment for an order.
func (p *Postgres) PaymentByOrder(orderID string) (Payment, error) {
	return scanPayment(p.pool.QueryRow(
		pgCtx(),
		`SELECT id::text,order_id::text,provider,status,amount_minor,currency,provider_payment_id,idempotency_key,created_at
		 FROM payments WHERE order_id=$1::uuid`,
		uuidOrNil(orderID),
	))
}

// stockNeed is one order line with its live cell quantity to decrement.
type stockNeed struct {
	productID string
	qty       int
	name      string
}

// shortLinesTx locks the shop's stock cells in fixed product order and
// names the order lines the shop cannot fulfill right now.
func shortLinesTx(
	ctx context.Context,
	tx pgx.Tx,
	orderID, shopID string,
) ([]stockNeed, []StockShortage, error) {
	var (
		needs []stockNeed
		short []StockShortage
		err   error
	)

	rows, err := tx.Query(
		ctx,
		`SELECT product_id::text, qty, name FROM order_items WHERE order_id=$1::uuid ORDER BY product_id`,
		uuidOrNil(orderID),
	)
	if err != nil {
		return nil, nil, err
	}
	for rows.Next() {
		var n stockNeed
		if err := rows.Scan(&n.productID, &n.qty, &n.name); err != nil {
			rows.Close()

			return nil, nil, err
		}
		needs = append(needs, n)
	}
	rows.Close()
	for _, n := range needs {
		var have int
		if err := tx.QueryRow(
			ctx,
			`SELECT qty FROM product_stock WHERE product_id=$1::uuid AND shop_id=$2::uuid FOR UPDATE`,
			uuidOrNil(n.productID),
			uuidOrNil(shopID),
		).Scan(&have); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				short = append(
					short,
					StockShortage{ProductID: n.productID, Name: n.name, Want: n.qty, Have: 0},
				)

				continue
			}

			return nil, nil, err
		}
		if have < n.qty {
			short = append(
				short,
				StockShortage{ProductID: n.productID, Name: n.name, Want: n.qty, Have: have},
			)
		}
	}

	return needs, short, nil
}

// MarkPaymentSucceeded atomically verifies the order's shop stock, decrements
// every line, then flips payment + order to succeeded/paid. On any shortage
// the transaction rolls back (no partial writes) and ErrInsufficientStock is
// returned; the payment stays pending. Concurrent payers serialize on the
// locked stock rows, so oversell is impossible (the CHECK is a backstop).
func (p *Postgres) MarkPaymentSucceeded(paymentID, providerPayment string) error {
	ctx := pgCtx()
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var status, orderID string
	if err := tx.QueryRow(ctx,
		`SELECT status,order_id::text FROM payments WHERE id=$1::uuid FOR UPDATE`,
		uuidOrNil(paymentID)).Scan(&status, &orderID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}

		return err
	}
	if status == "succeeded" {
		return tx.Commit(ctx) // idempotent: stock went down on first success
	}
	var orderStatus, shopID string
	if err := tx.QueryRow(
		ctx,
		`SELECT status, COALESCE(shop_id::text,'') FROM orders WHERE id=$1::uuid FOR UPDATE`,
		uuidOrNil(
			orderID,
		),
	).Scan(&orderStatus, &shopID); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	// A conflicted order stays unpayable: retries are refused even if stock
	// recovered, only RecreateOrder spins a fresh order off the cart.
	if orderStatus == "unpayable" {
		_, short, err := shortLinesTx(ctx, tx, orderID, shopID)
		if err != nil {
			return err
		}
		if err := tx.Commit(ctx); err != nil {
			return err
		}

		return &InsufficientStockError{Items: short}
	}
	if shopID != "" {
		needs, short, err := shortLinesTx(ctx, tx, orderID, shopID)
		if err != nil {
			return err
		}
		// A shortfall marks the order unpayable and names the dead lines;
		// the payment stays pending so no money moves.
		if len(short) > 0 {
			if _, err := tx.Exec(
				ctx,
				`UPDATE orders SET status='unpayable' WHERE id=$1::uuid`,
				uuidOrNil(orderID),
			); err != nil {
				return err
			}
			if err := tx.Commit(ctx); err != nil {
				return err
			}

			return &InsufficientStockError{Items: short}
		}
		for _, n := range needs {
			if _, err := tx.Exec(
				ctx,
				`UPDATE product_stock SET qty = qty - $3 WHERE product_id=$1::uuid AND shop_id=$2::uuid`,
				uuidOrNil(n.productID),
				uuidOrNil(shopID),
				n.qty,
			); err != nil {
				return err
			}
		}
	}
	if _, err := tx.Exec(ctx,
		`UPDATE payments SET status='succeeded',provider_payment_id=$2 WHERE id=$1::uuid`,
		uuidOrNil(paymentID), providerPayment); err != nil {
		return err
	}
	if _, err := tx.Exec(
		ctx,
		`UPDATE orders SET status='paid' WHERE id=$1::uuid`,
		uuidOrNil(orderID),
	); err != nil {
		return err
	}

	return tx.Commit(ctx)
}

// MarkPaymentRefunded applies Memory's refund rules verbatim.
func (p *Postgres) MarkPaymentRefunded(paymentID string, amountMinor int64) error {
	ctx := pgCtx()
	var status string
	var amount int64
	err := p.pool.QueryRow(ctx, `SELECT status,amount_minor FROM payments WHERE id=$1::uuid`, uuidOrNil(paymentID)).
		Scan(&status, &amount)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}

		return err
	}
	if status == "refunded" || status == "partially_refunded" {
		return ErrConflict
	}
	next := "partially_refunded"
	if amountMinor <= 0 || amountMinor >= amount {
		next = "refunded"
	}
	_, err = p.pool.Exec(
		ctx,
		`UPDATE payments SET status=$2 WHERE id=$1::uuid`,
		uuidOrNil(paymentID),
		next,
	)

	return err
}

// CreateUpload inserts a media row (always a fresh id, status pending default).
func (p *Postgres) CreateUpload(u Upload) Upload {
	u.ID = uuid.NewString()
	u.CreatedAt = time.Now().UTC()
	if u.Status == "" {
		u.Status = "pending"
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
	if got, err := p.UploadByID(u.ID); err == nil {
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
	if _, err := p.pool.Exec(
		ctx,
		`UPDATE media SET status='confirmed' WHERE id=$1::uuid`,
		uuidOrNil(id),
	); err != nil {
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

// SeedAdmin returns the existing account for the e-mail or creates an admin.
func (p *Postgres) SeedAdmin(email, hash string) User {
	if u, err := p.UserByEmail(email); err == nil {
		return u
	}
	u, err := p.CreateUser(email, hash, auth.AdminRole)
	if err != nil {
		if existing, err2 := p.UserByEmail(email); err2 == nil {
			return existing
		}
		return User{
			ID: "", Email: email, PasswordHash: "", Role: auth.AdminRole, CreatedAt: time.Time{},
		}
	}

	return u
}

// SeedCatalog seeds the 200-product catalog, skipping existing SKUs.
func (p *Postgres) SeedCatalog() int {
	added := 0
	for _, pr := range buildCatalog() {
		if _, err := p.CreateProduct(pr); err == nil {
			added++
		}
	}

	return added
}

// SeedUsers seeds the fixed 20-account roster, skipping existing e-mails.
func (p *Postgres) SeedUsers(adminHash, buyerHash string) int {
	added := 0
	for _, s := range seedUsers {
		hash := buyerHash
		if s.role == auth.AdminRole {
			hash = adminHash
		}
		u, err := p.CreateUser(s.email, hash, s.role)
		if err != nil {
			continue
		}
		fullName := s.fullName
		ageVerified := s.role == auth.BuyerRole
		p.UpdateProfile(u.ID, func(pr *Profile) {
			pr.FullName = fullName
			pr.AgeVerified = ageVerified
		})
		if s.role == auth.BuyerRole {
			p.AddAddress(Address{
				ID: "", UserID: u.ID, Label: "home", Line: s.address, City: "Moscow",
				Postal: "", IsDefault: true,
			})
		}
		added++
	}

	return added
}

// ListOccasions returns DB rows, or the static trio when the table is empty.
func (p *Postgres) ListOccasions() []Occasion {
	rows, err := p.pool.Query(pgCtx(), `SELECT slug,title FROM occasions ORDER BY slug`)
	if err != nil {
		return []Occasion{
			{Slug: "date", Title: "Romantic date"},
			{Slug: "party", Title: "Party with friends"},
			{Slug: "gift", Title: "Gift"},
		}
	}
	defer rows.Close()
	var out []Occasion
	for rows.Next() {
		var o Occasion
		if err := rows.Scan(&o.Slug, &o.Title); err != nil {
			return out
		}
		out = append(out, o)
	}
	if len(out) == 0 {
		return []Occasion{
			{Slug: "date", Title: "Romantic date"},
			{Slug: "party", Title: "Party with friends"},
			{Slug: "gift", Title: "Gift"},
		}
	}

	return out
}

// RecordFeedback persists one rating; unknown products are skipped (the
// recommendation_feedback FK requires a real product; gateway pre-validates).
func (p *Postgres) RecordFeedback(f Feedback) {
	ctx := pgCtx()
	var one int
	if err := p.pool.QueryRow(ctx, `SELECT 1 FROM products WHERE id=$1::uuid`, uuidOrNil(f.ProductID)).
		Scan(&one); err != nil {
		return
	}
	var userID any
	if err := p.pool.QueryRow(ctx, `SELECT id FROM users WHERE id=$1::uuid`, uuidOrNil(f.UserID)).
		Scan(&one); err == nil {
		userID = f.UserID
	}
	_, _ = p.pool.Exec(ctx,
		`INSERT INTO recommendation_feedback(id,request_id,product_id,user_id,rating,created_at)
		 VALUES($1::uuid,$2,$3::uuid,$4::uuid,$5,now())`,
		uuid.NewString(), f.RequestID, uuidOrNil(f.ProductID), userID, f.Rating)
}

// Feedbacks returns all recorded feedback oldest-first.
func (p *Postgres) Feedbacks() []Feedback {
	rows, err := p.pool.Query(
		pgCtx(),
		`SELECT request_id,product_id::text,user_id::text,rating FROM recommendation_feedback ORDER BY created_at,id`,
	)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []Feedback
	for rows.Next() {
		var f Feedback
		var userID *string
		if err := rows.Scan(&f.RequestID, &f.ProductID, &userID, &f.Rating); err != nil {
			return out
		}
		if userID != nil {
			f.UserID = *userID
		}
		out = append(out, f)
	}

	return out
}

// pgExec covers the Query/Exec surface shared by *pgxpool.Pool and pgx.Tx.
type pgExec interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// queryShops lists seed shops in fixed fulfillment order.
func queryShops(ctx context.Context, db pgExec) ([]Shop, error) {
	rows, err := db.Query(
		ctx,
		`SELECT id::text,name,address_line,city FROM shops ORDER BY position,id`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Shop
	for rows.Next() {
		var s Shop
		if err := rows.Scan(&s.ID, &s.Name, &s.AddressLine, &s.City); err != nil {
			return nil, err
		}
		out = append(out, s)
	}

	return out, rows.Err()
}

// ensureShopsAndStock inserts missing seed shops and backfills missing stock
// cells for the given products with the seed rule.
// Fully idempotent (ON CONFLICT DO NOTHING).
func ensureShopsAndStock(ctx context.Context, db pgExec, productIDs []string) error {
	for i, s := range seedShopDefs() {
		if _, err := db.Exec(ctx,
			`INSERT INTO shops(id,name,address_line,city,position)
			 VALUES($1::uuid,$2,$3,$4,$5) ON CONFLICT (id) DO NOTHING`,
			uuidOrNil(s.ID), s.Name, s.AddressLine, s.City, i+1); err != nil {
			return err
		}
	}
	shops, err := queryShops(ctx, db)
	if err != nil {
		return err
	}
	for _, pid := range productIDs {
		for _, s := range shops {
			if _, err := db.Exec(ctx,
				`INSERT INTO product_stock(product_id,shop_id,qty)
				 VALUES($1::uuid,$2::uuid,$3) ON CONFLICT (product_id,shop_id) DO NOTHING`,
				uuidOrNil(pid), uuidOrNil(s.ID), stockQtyFor(pid, s.ID)); err != nil {
				return err
			}
		}
	}

	return nil
}

// ListShops returns the seed shops in fixed fulfillment order.
func (p *Postgres) ListShops() []Shop {
	shops, err := queryShops(pgCtx(), p.pool)
	if err != nil {
		return nil
	}

	return shops
}

// StockOf returns on-hand units for a product in a shop (0 when unknown).
func (p *Postgres) StockOf(productID, shopID string) int {
	var qty int
	if err := p.pool.QueryRow(pgCtx(),
		`SELECT qty FROM product_stock WHERE product_id=$1::uuid AND shop_id=$2::uuid`,
		uuidOrNil(productID), uuidOrNil(shopID)).Scan(&qty); err != nil {
		return 0
	}

	return qty
}

// SeedShops inserts the fixed shop roster plus stock cells for every known
// product. Idempotent: returns the number of newly added shops.
func (p *Postgres) SeedShops() int {
	ctx := pgCtx()
	added := 0
	for i, s := range seedShopDefs() {
		tag, err := p.pool.Exec(ctx,
			`INSERT INTO shops(id,name,address_line,city,position)
			 VALUES($1::uuid,$2,$3,$4,$5) ON CONFLICT (id) DO NOTHING`,
			uuidOrNil(s.ID), s.Name, s.AddressLine, s.City, i+1)
		if err != nil {
			return added
		}
		added += int(tag.RowsAffected())
	}
	rows, err := p.pool.Query(ctx, `SELECT id::text FROM products`)
	if err != nil {
		return added
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err == nil {
			ids = append(ids, id)
		}
	}
	rows.Close()
	shops := p.ListShops()
	for _, pid := range ids {
		for _, s := range shops {
			_, _ = p.pool.Exec(ctx,
				`INSERT INTO product_stock(product_id,shop_id,qty)
				 VALUES($1::uuid,$2::uuid,$3) ON CONFLICT (product_id,shop_id) DO NOTHING`,
				uuidOrNil(pid), uuidOrNil(s.ID), stockQtyFor(pid, s.ID))
		}
	}

	return added
}
