import { useEffect, useState } from "react";
import type { ReactNode } from "react";
import { ApiError, createClient } from "../../api/client";
import {
  adminCreateProduct,
  adminListProducts,
  adminPatchProduct,
} from "../../api/endpoints";
import type { Page, Product } from "../../api/types";
import { __getClient } from "../../auth/session";
import { loadTokens } from "../../auth/storage";
import { useToast } from "../../ui/components";
import { Banner } from "../../ui/components";
import { Button } from "../../ui/components";
import { Empty } from "../../ui/components";
import { Modal } from "../../ui/components";
import { Pagination } from "../../ui/components";
import { Skeleton } from "../../ui/components";
import { Table } from "../../ui/components";
import { TextInput } from "../../ui/components";
import { Select } from "../../ui/components";
import { formatMoney } from "../../ui/format";

function client() {
  return (
    __getClient() ??
    createClient({
      baseUrl: import.meta.env["VITE_API_BASE"] ?? "/v1",
      getAccess: () => loadTokens()?.access_token ?? null,
      getRefresh: () => loadTokens()?.refresh_token ?? null,
    })
  );
}

function apiMessage(err: unknown): string {
  if (err instanceof ApiError) return err.message;
  if (err instanceof Error) return err.message;
  return "Неизвестная ошибка";
}

interface FormState {
  sku: string;
  name: string;
  description: string;
  kind: string;
  brand: string;
  abv_bp: string;
  volume_ml: string;
  vintage_year: string;
  price_minor: string;
  currency: string;
  tags: string;
  photo_media_ids: string;
  in_stock: boolean;
}

const emptyForm: FormState = {
  sku: "",
  name: "",
  description: "",
  kind: "whiskey",
  brand: "",
  abv_bp: "",
  volume_ml: "",
  vintage_year: "",
  price_minor: "",
  currency: "RUB",
  tags: "",
  photo_media_ids: "",
  in_stock: true,
};

function toForm(p: Product): FormState {
  return {
    sku: p.sku,
    name: p.name,
    description: p.description ?? "",
    kind: p.kind,
    brand: p.brand ?? "",
    abv_bp: p.abv_bp != null ? String(p.abv_bp) : "",
    volume_ml: p.volume_ml != null ? String(p.volume_ml) : "",
    vintage_year: p.vintage_year != null ? String(p.vintage_year) : "",
    price_minor: String(p.price.amount_minor),
    currency: p.price.currency,
    tags: (p.tags ?? []).join(", "),
    photo_media_ids: "",
    in_stock: p.in_stock,
  };
}

const KINDS = ["whiskey", "vodka", "wine", "beer", "spirits", "liqueur"];

export function AdminProductsPage(): ReactNode {
  const [products, setProducts] = useState<Product[]>([]);
  const [pageInfo, setPageInfo] = useState<Page | null>(null);
  const [page, setPage] = useState(1);
  const [state, setState] = useState<"loading" | "ready" | "error">("loading");
  const [error, setError] = useState("");
  const [formOpen, setFormOpen] = useState(false);
  const [editing, setEditing] = useState<Product | null>(null);
  const [form, setForm] = useState<FormState>(emptyForm);
  const [formError, setFormError] = useState("");
  const [saving, setSaving] = useState(false);
  const { push } = useToast();

  async function load(p: number) {
    setState("loading");
    try {
      const res = await adminListProducts(client(), { page: p });
      setProducts(res.products);
      setPageInfo(res.page);
      setState("ready");
    } catch (e) {
      setError(apiMessage(e));
      setState("error");
    }
  }

  useEffect(() => {
    void load(page);
  }, [page]);

  function openNew() {
    setEditing(null);
    setForm(emptyForm);
    setFormError("");
    setFormOpen(true);
  }

  function openEdit(p: Product) {
    setEditing(p);
    setForm(toForm(p));
    setFormError("");
    setFormOpen(true);
  }

  async function toggleStock(p: Product) {
    try {
      const updated = await adminPatchProduct(client(), p.id, {
        in_stock: !p.in_stock,
      });
      setProducts((prev) => prev.map((x) => (x.id === updated.id ? updated : x)));
    } catch (e) {
      push(apiMessage(e));
    }
  }

  function num(v: string): number | undefined {
    if (v.trim() === "") return undefined;
    const n = Number(v);
    return Number.isFinite(n) ? n : undefined;
  }

  async function submit() {
    if (!form.sku.trim() || !form.name.trim()) {
      setFormError("Заполните sku и название");
      return;
    }
    const priceMinor = num(form.price_minor);
    if (priceMinor == null) {
      setFormError("Укажите цену цифрами");
      return;
    }
    setSaving(true);
    try {
      const tags = form.tags
        .split(",")
        .map((t) => t.trim())
        .filter(Boolean);
      const photo_media_ids = form.photo_media_ids
        .split(",")
        .map((t) => t.trim())
        .filter(Boolean);
      if (editing) {
        const updated = await adminPatchProduct(client(), editing.id, {
          name: form.name,
          description: form.description || undefined,
          brand: form.brand || undefined,
          abv_bp: num(form.abv_bp),
          volume_ml: num(form.volume_ml),
          vintage_year: num(form.vintage_year),
          price: { amount_minor: priceMinor, currency: form.currency || "RUB" },
          tags,
          photo_media_ids,
          in_stock: form.in_stock,
        });
        setProducts((prev) => prev.map((x) => (x.id === updated.id ? updated : x)));
      } else {
        const created = await adminCreateProduct(client(), {
          sku: form.sku,
          name: form.name,
          description: form.description || undefined,
          kind: form.kind,
          brand: form.brand || undefined,
          abv_bp: num(form.abv_bp),
          volume_ml: num(form.volume_ml),
          vintage_year: num(form.vintage_year),
          price: { amount_minor: priceMinor, currency: form.currency || "RUB" },
          tags,
          photo_media_ids,
        });
        setProducts((prev) => [created, ...prev]);
      }
      setFormOpen(false);
    } catch (e) {
      setFormError(apiMessage(e));
    } finally {
      setSaving(false);
    }
  }

  function set<K extends keyof FormState>(key: K, value: FormState[K]) {
    setForm((prev) => ({ ...prev, [key]: value }));
  }

  return (
    <div>
      <h1>Товары</h1>
      <Button data-testid="product-new" onClick={openNew}>
        Новый товар
      </Button>
      {state === "loading" ? <Skeleton data-testid="admin-products-loading" /> : null}
      {state === "error" ? (
        <Banner
          tone="error"
          message={error}
          onRetry={() => void load(page)}
          data-testid="admin-products-error"
        />
      ) : null}
      {state === "ready" && products.length === 0 ? (
        <Empty text="Нет товаров" cta="Новый товар" onCta={openNew} />
      ) : null}
      {state === "ready" && products.length > 0 ? (
        <>
          <Table<Product>
            data-testid="admin-products-table"
            rows={products}
            columns={[
              {
                key: "sku",
                header: "SKU",
                render: (p) => (
                  <span style={{ fontFamily: "monospace" }}>{p.sku}</span>
                ),
              },
              { key: "name", header: "Название", render: (p) => p.name },
              { key: "kind", header: "Тип", render: (p) => p.kind },
              { key: "brand", header: "Бренд", render: (p) => p.brand ?? "—" },
              {
                key: "price",
                header: "Цена",
                numeric: true,
                render: (p) => formatMoney(p.price),
              },
              {
                key: "stock",
                header: "В наличии",
                render: (p) => (
                  <button
                    type="button"
                    data-testid="product-stock"
                    aria-pressed={p.in_stock}
                    onClick={() => void toggleStock(p)}
                  >
                    {p.in_stock ? "да" : "нет"}
                  </button>
                ),
              },
              {
                key: "edit",
                header: "",
                render: (p) => (
                  <Button
                    variant="ghost"
                    data-testid="product-edit"
                    onClick={() => openEdit(p)}
                  >
                    Изменить
                  </Button>
                ),
              },
            ]}
          />
          {pageInfo ? (
            <Pagination
              page={pageInfo.page}
              pageSize={pageInfo.page_size}
              total={pageInfo.total}
              onChange={setPage as never}
            />
          ) : null}
        </>
      ) : null}
      {formOpen ? (
        <Modal
          title={editing ? "Редактировать товар" : "Новый товар"}
          onClose={() => setFormOpen(false)}
          data-testid="product-form"
        >
          <TextInput
            label="SKU"
            data-testid="product-sku"
            value={form.sku}
            disabled={editing != null}
            onChange={(e) => set("sku", (e.target as HTMLInputElement).value)}
          />
          <TextInput
            label="Название"
            data-testid="product-name"
            value={form.name}
            onChange={(e) => set("name", (e.target as HTMLInputElement).value)}
          />
          <TextInput
            label="Описание"
            data-testid="product-description"
            value={form.description}
            onChange={(e) => set("description", (e.target as HTMLInputElement).value)}
          />
          <Select
            label="Тип"
            data-testid="product-kind"
            value={form.kind}
            onChange={(e) => set("kind", (e.target as HTMLSelectElement).value)}
            options={KINDS.map((k) => ({ value: k, label: k }))}
          />
          <TextInput
            label="Бренд"
            data-testid="product-brand"
            value={form.brand}
            onChange={(e) => set("brand", (e.target as HTMLInputElement).value)}
          />
          <TextInput
            label="Крепость (bp)"
            data-testid="product-abv"
            value={form.abv_bp}
            inputMode="numeric"
            onChange={(e) => set("abv_bp", (e.target as HTMLInputElement).value)}
          />
          <TextInput
            label="Объём (мл)"
            data-testid="product-volume"
            value={form.volume_ml}
            inputMode="numeric"
            onChange={(e) => set("volume_ml", (e.target as HTMLInputElement).value)}
          />
          <TextInput
            label="Год урожая"
            data-testid="product-vintage"
            value={form.vintage_year}
            inputMode="numeric"
            onChange={(e) => set("vintage_year", (e.target as HTMLInputElement).value)}
          />
          <TextInput
            label="Цена (копейки)"
            data-testid="product-price"
            value={form.price_minor}
            inputMode="numeric"
            onChange={(e) => set("price_minor", (e.target as HTMLInputElement).value)}
          />
          <TextInput
            label="Валюта"
            data-testid="product-currency"
            value={form.currency}
            onChange={(e) => set("currency", (e.target as HTMLInputElement).value)}
          />
          <TextInput
            label="Теги (через запятую)"
            data-testid="product-tags"
            value={form.tags}
            onChange={(e) => set("tags", (e.target as HTMLInputElement).value)}
          />
          <TextInput
            label="Фото (media id через запятую)"
            data-testid="product-photos"
            value={form.photo_media_ids}
            onChange={(e) =>
              set("photo_media_ids", (e.target as HTMLInputElement).value)
            }
          />
          <label>
            <input
              type="checkbox"
              data-testid="product-instock"
              checked={form.in_stock}
              onChange={(e) => set("in_stock", (e.target as HTMLInputElement).checked)}
            />{" "}
            В наличии
          </label>
          {formError ? (
            <p role="alert" data-testid="product-form-error">
              {formError}
            </p>
          ) : null}
          <Button
            data-testid="product-submit"
            loading={saving}
            onClick={() => void submit()}
          >
            Сохранить
          </Button>
        </Modal>
      ) : null}
    </div>
  );
}
