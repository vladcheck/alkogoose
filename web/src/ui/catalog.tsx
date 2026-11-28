import { useState } from "react";
import type { ReactNode } from "react";
import { Link } from "react-router";
import { SquarePlus } from "lucide-react";
import type { ProductCard } from "@/api/types";
import { Badge, Button, Card, Empty, IconButton, PriceTag, ProductPhoto } from "@/ui/components";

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
  const [draft, setDraft] = useState<CatalogFilterValues>(values);
  const [lastCommitted, setLastCommitted] = useState<CatalogFilterValues>(values);
  // Resync the draft when the committed values change (Apply/Reset elsewhere,
  // back/forward navigation). Render-time adjustment, not an effect.
  if (values !== lastCommitted) {
    setLastCommitted(values);
    setDraft(values);
  }
  function set(key: keyof CatalogFilterValues, value: string): void {
    setDraft((prev) => ({ ...prev, [key]: value }));
  }
  function apply(): void {
    onChange({ ...draft });
  }
  function reset(): void {
    setDraft({
      kind: "",
      brand: "",
      min_price: "",
      max_price: "",
      min_abv: "",
      max_abv: "",
      min_vintage: "",
      max_vintage: "",
      q: "",
    });
    onReset();
  }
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
      <div className="filter-field">
        <label htmlFor="filter-kind">Вид</label>
        <select
          id="filter-kind"
          data-testid="filter-kind"
          value={draft.kind}
          onChange={(e) => set("kind", e.target.value)}
        >
          {KIND_OPTIONS.map((o) => (
            <option key={o.value} value={o.value}>
              {o.label}
            </option>
          ))}
        </select>
      </div>
      <div className="filter-field">
        <label htmlFor="filter-brand">Бренд</label>
        <input
          id="filter-brand"
          data-testid="filter-brand"
          value={draft.brand}
          onChange={(e) => set("brand", e.target.value)}
        />
      </div>
      <div className="filter-group" data-testid="filter-group-price">
        <div className="filter-field">
          <label htmlFor="filter-min-price">Цена от (₽)</label>
          <input
            id="filter-min-price"
            data-testid="filter-min-price"
            aria-label="Цена от (₽)"
            inputMode="numeric"
            placeholder="0"
            value={draft.min_price}
            onChange={(e) => set("min_price", e.target.value)}
          />
        </div>
        <span aria-hidden="true">—</span>
        <div className="filter-field">
          <label htmlFor="filter-max-price">Цена до (₽)</label>
          <input
            id="filter-max-price"
            data-testid="filter-max-price"
            aria-label="Цена до (₽)"
            inputMode="numeric"
            placeholder="10 000"
            value={draft.max_price}
            onChange={(e) => set("max_price", e.target.value)}
          />
        </div>
      </div>
      <div className="filter-group" data-testid="filter-group-abv">
        <div className="filter-field">
          <label htmlFor="filter-min-abv">Крепость от</label>
          <input
            id="filter-min-abv"
            data-testid="filter-min-abv"
            aria-label="Крепость от"
            inputMode="numeric"
            placeholder="0"
            value={draft.min_abv}
            onChange={(e) => set("min_abv", e.target.value)}
          />
        </div>
        <span aria-hidden="true">—</span>
        <div className="filter-field">
          <label htmlFor="filter-max-abv">Крепость до</label>
          <input
            id="filter-max-abv"
            data-testid="filter-max-abv"
            aria-label="Крепость до"
            inputMode="numeric"
            placeholder="40"
            value={draft.max_abv}
            onChange={(e) => set("max_abv", e.target.value)}
          />
        </div>
      </div>
      <div className="filter-group" data-testid="filter-group-vintage">
        <div className="filter-field">
          <label htmlFor="filter-min-vintage">Год от</label>
          <input
            id="filter-min-vintage"
            data-testid="filter-min-vintage"
            aria-label="Год от"
            inputMode="numeric"
            placeholder="1990"
            value={draft.min_vintage}
            onChange={(e) => set("min_vintage", e.target.value)}
          />
        </div>
        <span aria-hidden="true">—</span>
        <div className="filter-field">
          <label htmlFor="filter-max-vintage">Год до</label>
          <input
            id="filter-max-vintage"
            data-testid="filter-max-vintage"
            aria-label="Год до"
            inputMode="numeric"
            placeholder="2024"
            value={draft.max_vintage}
            onChange={(e) => set("max_vintage", e.target.value)}
          />
        </div>
      </div>
      <div className="filter-field">
        <label htmlFor="filter-q">Поиск</label>
        <input
          id="filter-q"
          data-testid="filter-q"
          value={draft.q}
          onChange={(e) => set("q", e.target.value)}
        />
      </div>
      <div className="filter-actions">
        <Button variant="primary" data-testid="filter-apply" onClick={apply}>
          Применить
        </Button>
        <Button variant="secondary" data-testid="filter-reset" onClick={reset}>
          Сбросить
        </Button>
      </div>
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
              <IconButton
                label={`Добавить ${p.name} в корзину`}
                data-testid={`add-to-cart-${p.id}`}
                disabled={pendingIds[p.id]}
                onClick={() => onAdd(p.id)}
              >
                <SquarePlus size={20} aria-hidden="true" />
              </IconButton>
            </div>
          </div>
        </Card>
      ))}
    </div>
  );
}
