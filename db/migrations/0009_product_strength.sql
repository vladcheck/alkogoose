-- +goose Up
ALTER TABLE products ADD COLUMN abv_mode text NOT NULL DEFAULT 'unknown';
ALTER TABLE products ADD COLUMN non_alcoholic boolean NOT NULL DEFAULT false;
UPDATE products SET abv_mode = 'exact' WHERE abv_bp > 0;
ALTER TABLE products ADD CONSTRAINT products_strength_evidence_check CHECK (
    abv_bp BETWEEN 0 AND 10000 AND abv_mode IN ('unknown', 'exact', 'max')
    AND (abv_mode <> 'unknown' OR abv_bp = 0)
    AND (NOT non_alcoholic OR (abv_mode <> 'unknown' AND abv_bp <= 50))
);

-- +goose Down
ALTER TABLE products DROP CONSTRAINT products_strength_evidence_check;
ALTER TABLE products DROP COLUMN non_alcoholic;
ALTER TABLE products DROP COLUMN abv_mode;
