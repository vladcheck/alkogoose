package store

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// SeedCatalog seeds the 500-product catalog, skipping existing SKUs.
func (p *Postgres) SeedCatalog() int {
	added := 0
	for _, pr := range buildCatalog() {
		_, err := p.CreateProduct(pr)
		if err == nil {
			added++
		}
	}

	return added
}

const productCols = `id,sku,name,description,kind,brand,abv_bp,abv_mode,non_alcoholic,volume_ml,vintage_year,price_minor,currency,in_stock,created_at,photo_urls`

func scanProductRow(rows pgx.Rows) (Product, error) {
	var pr Product
	var desc string
	err := rows.Scan(
		&pr.ID,
		&pr.SKU,
		&pr.Name,
		&desc,
		&pr.Kind,
		&pr.Brand,
		&pr.AbvBp,
		&pr.AbvMode,
		&pr.NonAlcoholic,
		&pr.VolumeMl,
		&pr.VintageYear,
		&pr.PriceMinor,
		&pr.Currency,
		&pr.InStock,
		&pr.CreatedAt,
		&pr.PhotoURLs,
		&pr.Tags,
	)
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
	_, err = tx.Exec(
		ctx,
		`INSERT INTO products(id,sku,name,description,kind,brand,abv_bp,abv_mode,non_alcoholic,volume_ml,vintage_year,price_minor,currency,in_stock,created_at,updated_at,photo_urls)
		 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$15,$16)`,
		pr.ID,
		pr.SKU,
		pr.Name,
		pr.Description,
		pr.Kind,
		pr.Brand,
		pr.AbvBp,
		pr.StrengthMode(),
		pr.NonAlcoholic,
		pr.VolumeMl,
		pr.VintageYear,
		pr.PriceMinor,
		pr.Currency,
		pr.InStock,
		pr.CreatedAt,
		pr.PhotoURLs,
	)
	if err != nil {
		return err
	}
	for _, t := range pr.Tags {
		_, err := tx.Exec(
			ctx,
			`INSERT INTO product_tags(product_id,tag) VALUES($1,$2) ON CONFLICT DO NOTHING`,
			pr.ID,
			t,
		)
		if err != nil {
			return err
		}
	}

	return tx.Commit(ctx)
}

// SeedProduct inserts unless the SKU exists (then returns the existing row).
func (p *Postgres) SeedProduct(pr Product) Product {
	existing, err := p.productBySKU(pr.SKU)
	if err == nil {
		_ = ensureShopsAndStock(pgCtx(), p.pool, []string{existing.ID})

		return existing
	}
	if pr.ID == "" {
		pr.ID = uuid.NewString()
	}
	if pr.Currency == "" {
		pr.Currency = defaultCurrency
	}
	pr.CreatedAt = time.Now().UTC()
	err = p.insertProductRow(pgCtx(), pr)
	if err != nil {
		existing, err2 := p.productBySKU(pr.SKU)
		if err2 == nil {
			_ = ensureShopsAndStock(pgCtx(), p.pool, []string{existing.ID})

			return existing
		}
	}
	_ = ensureShopsAndStock(pgCtx(), p.pool, []string{pr.ID})
	got, err := p.ProductByID(pr.ID)
	if err == nil {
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
	if !pr.ValidStrength() {
		return Product{}, ErrInvalidStrength
	}
	pr.ID = uuid.NewString()
	pr.CreatedAt = time.Now().UTC()
	if pr.Currency == "" {
		pr.Currency = defaultCurrency
	}
	err := p.insertProductRow(pgCtx(), pr)
	if err != nil {
		if pgConflict(err) {
			return Product{}, ErrConflict
		}

		return Product{}, err
	}
	_ = ensureShopsAndStock(pgCtx(), p.pool, []string{pr.ID})
	got, err := p.ProductByID(pr.ID)
	if err == nil {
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

// ListProducts filters + paginates the catalog.
func (p *Postgres) ListProducts(f ProductFilter, page, pageSize int) ([]Product, int) {
	ctx := pgCtx()
	page, pageSize = normPage(page, pageSize)
	args := make([]any, 0, 4)
	where := productFilterWhere(f, &args)
	var total int
	err := p.pool.QueryRow(ctx, `SELECT count(*) FROM products `+where, args...).
		Scan(&total)
	if err != nil {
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
	if !cur.ValidStrength() {
		return Product{}, ErrInvalidStrength
	}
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
		 volume_ml=$8,vintage_year=$9,price_minor=$10,currency=$11,in_stock=$12,updated_at=now(),photo_urls=$13,abv_mode=$14,non_alcoholic=$15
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
		cur.StrengthMode(),
		cur.NonAlcoholic,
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
	err = replaceProductTagsTx(ctx, tx, id, cur.Tags)
	if err != nil {
		return Product{}, err
	}
	err = tx.Commit(ctx)
	if err != nil {
		return Product{}, err
	}

	return p.ProductByID(id)
}

// replaceProductTagsTx swaps the product's tag rows for the given set.
func replaceProductTagsTx(ctx context.Context, tx pgx.Tx, id string, tags []string) error {
	_, err := tx.Exec(
		ctx,
		`DELETE FROM product_tags WHERE product_id=$1::uuid`,
		uuidOrNil(id),
	)
	if err != nil {
		return err
	}
	for _, t := range tags {
		_, err := tx.Exec(
			ctx,
			`INSERT INTO product_tags(product_id,tag) VALUES($1::uuid,$2) ON CONFLICT DO NOTHING`,
			uuidOrNil(id),
			t,
		)
		if err != nil {
			return err
		}
	}

	return nil
}

func (p *Postgres) productExists(ctx context.Context, id string) bool {
	var one int

	return p.pool.QueryRow(ctx, `SELECT 1 FROM products WHERE id=$1::uuid`, uuidOrNil(id)).
		Scan(&one) ==
		nil
}
