import type { ReactNode } from "react";
import { Link } from "react-router";
import { SquarePlus } from "lucide-react";
import type { ProductCard } from "../api/types";
import { Badge, Button, Card, Empty, PriceTag, ProductPhoto } from "./components";

export const KIND_OPTIONS = [
  { value: "", label: "Все" },
  { value: "wine", label: "Вино" },
  { value: "beer", label: "Пиво" },
  { value: "spirits", label: "Крепкий алкоголь" },
  { value: "liqueur", label: "Ликёр" },
  { value: "champagne", label: "Шампанское" },
  { value: "cider", label: "Сидр" },
];

export interface CatalogFilterValues {
  kind: string;
  brand: string;
  min_price: string;
  max_price: string;
  min_abv: string;
  max_abv: string;
  min_vintage: string;
  max_vintage: string;
  q: string;
}

export interface CatalogFiltersProps {
  values: CatalogFilterValues;
  onChange: (patch: Record<string, string>) => void;
  onReset: () => void;
}

export function CatalogFilters({ values, onChange, onReset }: CatalogFiltersProps): ReactNode {
  return (
    <aside
      data-testid="catalog-filters"
      style={{
        width: 240,
        flexShrink: 0,
        minWidth: 0,
        position: "sticky",
        top: 16,
        alignSelf: "start",
      }}
    >
      <div>
        <label htmlFor="filter-kind">Вид</label>
        <select
          id="filter-kind"
          data-testid="filter-kind"
          value={values.kind}
          onChange={(e) => onChange({ kind: e.target.value })}
        >
          {KIND_OPTIONS.map((o) => (
            <option key={o.value} value={o.value}>
              {o.label}
            </option>
          ))}
        </select>
      </div>
      <div>
        <label htmlFor="filter-brand">Бренд</label>
        <input
          id="filter-brand"
          data-testid="filter-brand"
          value={values.brand}
          onChange={(e) => onChange({ brand: e.target.value })}
        />
      </div>
      <div>
        <label htmlFor="filter-min-price">Цена от (коп.)</label>
        <input
          id="filter-min-price"
          data-testid="filter-min-price"
          inputMode="numeric"
          value={values.min_price}
          onChange={(e) => onChange({ min_price: e.target.value })}
        />
      </div>
      <div>
        <label htmlFor="filter-max-price">Цена до (коп.)</label>
        <input
          id="filter-max-price"
          data-testid="filter-max-price"
          inputMode="numeric"
          value={values.max_price}
          onChange={(e) => onChange({ max_price: e.target.value })}
        />
      </div>
      <div>
        <label htmlFor="filter-min-abv">Крепость от</label>
        <input
          id="filter-min-abv"
          data-testid="filter-min-abv"
          inputMode="numeric"
          value={values.min_abv}
          onChange={(e) => onChange({ min_abv: e.target.value })}
        />
      </div>
      <div>
        <label htmlFor="filter-max-abv">Крепость до</label>
        <input
          id="filter-max-abv"
          data-testid="filter-max-abv"
          inputMode="numeric"
          value={values.max_abv}
          onChange={(e) => onChange({ max_abv: e.target.value })}
        />
      </div>
      <div>
        <label htmlFor="filter-min-vintage">Год от</label>
        <input
          id="filter-min-vintage"
          data-testid="filter-min-vintage"
          inputMode="numeric"
          value={values.min_vintage}
          onChange={(e) => onChange({ min_vintage: e.target.value })}
        />
      </div>
      <div>
        <label htmlFor="filter-max-vintage">Год до</label>
        <input
          id="filter-max-vintage"
          data-testid="filter-max-vintage"
          inputMode="numeric"
          value={values.max_vintage}
          onChange={(e) => onChange({ max_vintage: e.target.value })}
        />
      </div>
      <div>
        <label htmlFor="filter-q">Поиск</label>
        <input
          id="filter-q"
          data-testid="filter-q"
          value={values.q}
          onChange={(e) => onChange({ q: e.target.value })}
        />
      </div>
      <Button variant="secondary" data-testid="filter-reset" onClick={onReset}>
        Сбросить
      </Button>
    </aside>
  );
}

export interface ProductCardGridProps {
  items: ProductCard[];
  quantities?: Record<string, number>;
  pendingIds?: Record<string, boolean>;
  onAdd: (id: string) => void;
  onResetFilters: () => void;
}

export function ProductCardGrid({
  items,
  quantities = {},
  pendingIds = {},
  onAdd,
  onResetFilters,
}: ProductCardGridProps): ReactNode {
  if (items.length === 0) {
    return (
      <Empty
        data-testid="catalog-empty"
        text="Ничего не нашлось"
        cta="Сбросить фильтры"
        onCta={onResetFilters}
      />
    );
  }
  return (
    <div data-testid="catalog-grid">
      {items.map((p) => (
        <Card key={p.id} data-testid="product-card">
          <Link
            to={`/product/${p.id}`}
            data-testid="product-card-link"
            aria-label={`${p.name}, ${p.kind}`}
          >
            <ProductPhoto kind={p.kind} name={p.name} url={p.photo_url} />
            <h3>{p.name}</h3>
          </Link>
          <div data-testid="product-card-actions">
            <div>
              <PriceTag money={p.price} />
              <Badge tone="success">В наличии</Badge>
            </div>
            <div data-testid={`cart-controls-${p.id}`}>
              {(quantities[p.id] ?? 0) > 0 && (
                <span data-testid={`cart-count-${p.id}`}>{quantities[p.id]}</span>
              )}
              <button
                type="button"
                data-testid={`add-to-cart-${p.id}`}
                aria-label={`Добавить ${p.name} в корзину`}
                disabled={pendingIds[p.id] === true}
                onClick={() => onAdd(p.id)}
              >
                <SquarePlus size={20} aria-hidden="true" />
              </button>
            </div>
          </div>
        </Card>
      ))}
    </div>
  );
}
