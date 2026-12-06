import { useEffect, useMemo, useRef, useState } from "react";
import type { ReactNode } from "react";
import { Link } from "react-router";
import { createClient } from "@/api/client";
import { friendlyError } from "@/api/errors";
import { recommend } from "@/api/endpoints";
import type { RecommendResponse } from "@/api/types";
import { getTestClient } from "@/auth/session";
import { loadTokens, saveTokens } from "@/auth/storage";
import { useShopPick } from "@/shop/ShopPickContext";
import { KIND_OPTIONS } from "@/ui/catalog";
import { Banner, Button, Card, PriceTag, ProductPhoto, Textarea } from "@/ui/components";
import { abv } from "@/ui/format";
import "./VibePage.css";

export function VibePage(): ReactNode {
  const { picked } = useShopPick();
  const [text, setText] = useState("");

  return (
    <div data-testid="vibe-page">
      <h1>Опишите свой вайб</h1>
      <VibeForm key={picked?.id} shopId={picked?.id} text={text} onTextChange={setText} />
    </div>
  );
}

function VibeForm({
  shopId,
  text,
  onTextChange,
}: {
  shopId: string | undefined;
  text: string;
  onTextChange: (text: string) => void;
}): ReactNode {
  const client = useMemo(
    () =>
      getTestClient() ??
      createClient({
        baseUrl: "/v1",
        getAccess: () => loadTokens()?.access_token ?? null,
        getRefresh: () => loadTokens()?.refresh_token ?? null,
        onRefreshed: saveTokens,
      }),
    [],
  );
  const [result, setResult] = useState<RecommendResponse | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [formError, setFormError] = useState<string | null>(null);
  const request = useRef(0);
  useEffect(
    () => (): void => {
      request.current += 1;
    },
    [],
  );

  async function submit(): Promise<void> {
    if (!text.trim()) {
      setFormError("Опишите настроение — пару слов о вечере");
      return;
    }
    const current = ++request.current;
    setFormError(null);
    setError(null);
    setResult(null);
    setLoading(true);
    try {
      const response = await recommend(client, {
        vibe_text: text.trim(),
        limit: 3,
        ...(shopId ? { shop_id: shopId } : {}),
      });
      if (current === request.current) setResult(response);
    } catch (err: unknown) {
      if (current === request.current) setError(friendlyError(err, "Не удалось подобрать"));
    } finally {
      if (current === request.current) setLoading(false);
    }
  }

  return (
    <>
      <form
        data-testid="vibe-form"
        onSubmit={(event) => {
          event.preventDefault();
          void submit();
        }}
      >
        <Textarea
          label="Ваш вайб"
          data-testid="vibe-text"
          value={text}
          placeholder="Например: кино дома, сухое вино до 1 500 ₽"
          onChange={(event) => {
            onTextChange(event.target.value);
            setFormError(null);
            if (loading) {
              request.current += 1;
              setLoading(false);
            }
          }}
        />
        <div role="status">{loading ? <p>Подбираем напитки…</p> : null}</div>
        {formError ? (
          <p data-testid="vibe-error" role="alert">
            {formError}
          </p>
        ) : null}
        <Button type="submit" loading={loading} data-testid="vibe-submit">
          Подобрать
        </Button>
      </form>
      {error ? <Banner tone="error" message={error} onRetry={submit} /> : null}
      <div aria-live="polite">
        {result ? (
          <section data-testid="vibe-results" aria-label="Рекомендации">
            {result.shop ? (
              <p className="vibe-shop">Наличие в магазине: {result.shop.name}</p>
            ) : null}
            {result.status === "no_match" || result.items.length === 0 ? (
              <p data-testid="vibe-empty-hint">
                {result.message || "Ничего не подошло. Попробуйте описать настроение подробнее."}
              </p>
            ) : (
              <div className="vibe-results-grid">
                {result.items.slice(0, 3).map(({ card, reason }) => (
                  <Card key={card.id} data-testid="vibe-card">
                    <Link to={`/product/${encodeURIComponent(card.id)}`} aria-label={card.name}>
                      <ProductPhoto kind={card.kind} name={card.name} url={card.photo_url} />
                      <h2>{card.name}</h2>
                    </Link>
                    <p className="vibe-card-meta">
                      {[
                        KIND_OPTIONS.find((option) => option.value === card.kind)?.label ??
                          card.kind,
                        card.abv_bp === undefined ? undefined : abv(card.abv_bp, card.abv_mode),
                        card.volume_ml === undefined ? undefined : `${card.volume_ml} мл`,
                      ]
                        .filter(Boolean)
                        .join(" · ")}
                    </p>
                    <PriceTag money={card.price} />
                    {result.shop && card.in_stock !== undefined ? (
                      <p className="vibe-stock">
                        {card.in_stock ? "В наличии" : "Нет в наличии"}
                        {card.in_stock && card.stock_qty !== undefined
                          ? ` · ${card.stock_qty} шт.`
                          : ""}
                      </p>
                    ) : null}
                    <p className="vibe-reason">{reason}</p>
                  </Card>
                ))}
              </div>
            )}
          </section>
        ) : null}
      </div>
    </>
  );
}
