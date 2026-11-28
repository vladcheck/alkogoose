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

export const PRICE_LIMIT = { min: 0, max: 50000, step: 500, def: 10000 };
export const ABV_LIMIT = { min: 0, max: 40, step: 1, def: 40 };
export const VINTAGE_LIMIT = { min: 1900, max: 2026, step: 1, def: 2026 };

interface RangeFilterProps {
  id: string;
  groupTestId: string;
  label: string;
  floor: string;
  min: number;
  max: number;
  step: number;
  /** Slider position when the draft bound is "" (no filter). */
  emptyValue: number;
  /** Draft value ("" = unset) shown live in the output span. */
  value: string;
  format: (n: number) => string;
  onInput: (value: string) => void;
}

// Empty-state mapping: draft "" ⇔ slider at the default position, committing
// nothing for that bound (no-filter-by-default). Any slider movement writes the
// numeric value into the draft; only «Сбросить» clears the draft back to "".
// The minimum is static floor text — the slider always represents the MAXIMUM.
function RangeFilter({
  id,
  groupTestId,
  label,
  floor,
  min,
  max,
  step,
  emptyValue,
  value,
  format,
  onInput,
}: RangeFilterProps): ReactNode {
  const parsed = Number(value);
  const position =
    value === "" || Number.isNaN(parsed) ? emptyValue : Math.min(max, Math.max(min, parsed));
  const shown = value === "" || Number.isNaN(parsed) ? emptyValue : parsed;
  return (
    <div className="range-filter-group" data-testid={groupTestId}>
      <label htmlFor={id}>{label}</label>
      <div className="range-filter-row">
        <span className="range-filter-floor">{floor}</span>
        <input
          type="range"
          id={id}
          data-testid={id}
          aria-label={label}
          min={min}
          max={max}
          step={step}
          value={position}
          onChange={(e) => onInput(e.target.value)}
        />
        <output data-testid={`${id}-value`}>{format(shown)}</output>
      </div>
    </div>
  );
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
      <RangeFilter
        id="filter-price"
        groupTestId="filter-range-price"
        label="Цена (₽)"
        floor="от 0"
        min={PRICE_LIMIT.min}
        max={PRICE_LIMIT.max}
        step={PRICE_LIMIT.step}
        emptyValue={PRICE_LIMIT.def}
        value={draft.max_price}
        format={(n) => `${n.toLocaleString("ru-RU").replace(/[\u00A0\u202F]/g, " ")} ₽`}
        onInput={(value) => set("max_price", value)}
      />
      <RangeFilter
        id="filter-abv"
        groupTestId="filter-range-abv"
        label="Крепость"
        floor="от 0"
        min={ABV_LIMIT.min}
        max={ABV_LIMIT.max}
        step={ABV_LIMIT.step}
        emptyValue={ABV_LIMIT.def}
        value={draft.max_abv}
        format={(n) => `${n} %`}
        onInput={(value) => set("max_abv", value)}
      />
      <RangeFilter
        id="filter-year"
        groupTestId="filter-range-vintage"
        label="Год"
        floor="от 1900"
        min={VINTAGE_LIMIT.min}
        max={VINTAGE_LIMIT.max}
        step={VINTAGE_LIMIT.step}
        emptyValue={VINTAGE_LIMIT.def}
        value={draft.max_vintage}
        format={(n) => `${n}`}
        onInput={(value) => set("max_vintage", value)}
      />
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
