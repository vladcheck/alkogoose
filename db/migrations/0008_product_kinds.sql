-- +goose Up
-- Ten new catalog kinds: the spirits shelf splits into whiskey, vodka,
-- cognac, rum, gin and tequila; vermouth (with port/sherry), sake,
-- mead and bitter join as their own kinds.
ALTER TABLE products DROP CONSTRAINT IF EXISTS products_kind_check;
ALTER TABLE products ADD CONSTRAINT products_kind_check CHECK (kind IN (
  'wine','beer','spirits','liqueur','champagne','cider',
  'whiskey','vodka','cognac','rum','gin','tequila',
  'vermouth','sake','mead','bitter'
));

-- +goose Down
ALTER TABLE products DROP CONSTRAINT IF EXISTS products_kind_check;
ALTER TABLE products ADD CONSTRAINT products_kind_check CHECK (kind IN ('wine','beer','spirits','liqueur','champagne','cider'));
