import { useEffect, useMemo, useState } from "react";
import type { ReactNode } from "react";
import type { ApiClient } from "@/api/client";
import { createClient } from "@/api/client";
import { friendlyError } from "@/api/errors";
import { listOccasions, recommend, sendFeedback } from "@/api/endpoints";
import type { Occasion, Recommendation } from "@/api/types";
import { getTestClient, useSession } from "@/auth/session";
import { loadTokens, saveTokens } from "@/auth/storage";
import { Banner, Button, Card, IconButton, PriceTag, Skeleton, Textarea } from "@/ui/components";
// oxlint-disable-next-line import/no-unassigned-import -- side-effect import applies page-scoped vibe styles
import "./VibePage.css";

const BUDGET_OPTIONS = [
  { value: "", label: "Без лимита" },
  { value: "low", label: "Эконом" },
  { value: "mid", label: "Средний" },
  { value: "high", label: "Премиум" },
];

const KIND_OPTIONS = ["wine", "beer", "spirits", "liqueur", "champagne", "cider"];

// Display-only labels; values sent to the backend stay slugs.
// Duplicated from ui/catalog.tsx KIND_OPTIONS (wording kept identical) instead of
// importing it: the catalog shape is {value,label} for a select, while the vibe
// page renders checkboxes and needs a plain slug→label lookup.
const KIND_LABELS: Record<string, string> = {
  wine: "Вино",
  beer: "Пиво",
  spirits: "Крепкий алкоголь",
  liqueur: "Ликёр",
  champagne: "Шампанское",
  cider: "Сидр",
};
// Backend occasion titles may be English; label the slugs the API/fixtures know
// (see makeOccasions) in Russian. Unknown slugs fall back to the raw slug so the
// row is never blank.
const OCCASION_LABELS: Record<string, string> = {
  date: "Свидание",
  dinner: "Ужин",
  gift: "Подарок",
  party: "Вечеринка",
};

const BUDGET_VALUE: Record<string, number> = { low: 100000, mid: 500000, high: 1500000 };

function useApi(): ApiClient {
  return useMemo(
    () =>
      getTestClient() ??
      createClient({
        baseUrl: "/v1",
        getAccess: () => loadTokens()?.access_token ?? null,
        getRefresh: () => loadTokens()?.refresh_token ?? null,
        onRefreshed: (t) => saveTokens(t),
      }),
    [],
  );
}

function ScoreBar({ score }: { score: number }): ReactNode {
  const pct = Math.round(score * 100);
  return (
    <div
      data-testid="vibe-score"
      role="progressbar"
      aria-label={`Оценка подборки: ${pct}%`}
      aria-valuenow={pct}
      aria-valuemin={0}
      aria-valuemax={100}
    >
      <div style={{ width: `${pct}%` }} />
      <span>{pct}%</span>
    </div>
  );
}

function VibeCard({ rec }: { rec: Recommendation }): ReactNode {
  const { status } = useSession();
  const client = useApi();
  const [rated, setRated] = useState<number | null>(null);
  const [loginHint, setLoginHint] = useState(false);
  const [rateError, setRateError] = useState<string | null>(null);

  async function rate(rating: number): Promise<void> {
    if (status === "guest" || status === "loading") {
      setLoginHint(true);
      return;
    }
    setRateError(null);
    try {
      await sendFeedback(client, rec.card.id, { product_id: rec.card.id, rating });
      setRated(rating);
    } catch (err: unknown) {
      // Feedback failure must surface in-UI (R1 B5/C3), never as an
      // unhandled rejection behind a dead-feeling star row.
      setRateError(friendlyError(err, "Не удалось отправить оценку"));
    }
  }

  return (
    <Card data-testid="vibe-card">
      <h3>{rec.card.name}</h3>
      <p>
        {rec.card.kind}
        {rec.card.brand ? ` · ${rec.card.brand}` : ""}
      </p>
      <PriceTag money={rec.card.price} />
      <ScoreBar score={rec.score} />
      <p>{rec.reason}</p>
      <div>
        {[1, 2, 3, 4, 5].map((s) => (
          <IconButton
            key={s}
            label={`Оценить ${s}`}
            data-testid={`vibe-star-${rec.card.id}-${s}`}
            onClick={() => void rate(s)}
          >
            <span aria-hidden="true">{rated !== null && s <= rated ? "★" : "☆"}</span>
          </IconButton>
        ))}
      </div>
      {rated ? <p role="status">Спасибо за оценку</p> : null}
      {rateError ? (
        <p data-testid={`vibe-rate-error-${rec.card.id}`} role="alert">
          {rateError}
        </p>
      ) : null}
      {loginHint ? <p>Войдите, чтобы оценить подборку</p> : null}
    </Card>
  );
}

/** Validated max-price: finite and non-negative; null marks invalid input. */
export function parseMaxPrice(raw: string): number | undefined | null {
  if (!raw.trim()) return undefined;
  const n = Number(raw);
  if (!Number.isFinite(n) || n < 0) return null;
  return n;
}

function toggle(list: string[], v: string, set: (l: string[]) => void): void {
  set(list.includes(v) ? list.filter((x) => x !== v) : [...list, v]);
}

export function VibePage(): ReactNode {
  const client = useApi();
  const [occasions, setOccasions] = useState<Occasion[]>([]);
  const [occasionsFailed, setOccasionsFailed] = useState(false);
  const [vibeText, setVibeText] = useState("");
  const [occasionTags, setOccasionTags] = useState<string[]>([]);
  const [budget, setBudget] = useState("");
  const [kinds, setKinds] = useState<string[]>([]);
  const [maxPrice, setMaxPrice] = useState("");
  const [results, setResults] = useState<Recommendation[] | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [formError, setFormError] = useState<string | null>(null);
  const [followup, setFollowup] = useState("");

  useEffect(() => {
    let alive = true;
    listOccasions(client)
      .then((res) => {
        if (!alive) return undefined;
        setOccasions(res.occasions);
        return undefined;
      })
      .catch(() => {
        if (alive) setOccasionsFailed(true);
        return undefined;
      });
    return (): void => {
      alive = false;
    };
  }, [client]);

  async function submit(): Promise<void> {
    if (!vibeText.trim()) {
      setFormError("Опишите настроение — пару слов о вечере");
      return;
    }
    const max = parseMaxPrice(maxPrice);
    if (max === null) {
      setFormError("Укажите корректную максимальную цену");
      return;
    }
    setFormError(null);
    setError(null);
    setLoading(true);
    try {
      const res = await recommend(client, {
        vibe_text: vibeText.trim(),
        occasion_tags: occasionTags.length ? occasionTags : undefined,
        preferred_kinds: kinds.length ? kinds : undefined,
        budget: budget ? BUDGET_VALUE[budget] : undefined,
        max_price: max,
        limit: 6,
      });
      setResults(res.items);
    } catch (err: unknown) {
      setError(friendlyError(err, "Не удалось подобрать"));
    } finally {
      setLoading(false);
    }
  }

  async function refine(): Promise<void> {
    if (!followup.trim()) return;
    setVibeText((prev) => (prev ? `${prev}. ${followup.trim()}` : followup.trim()));
    setFollowup("");
    await submitRefine(`${vibeText}. ${followup.trim()}`);
  }

  async function submitRefine(text: string): Promise<void> {
    setError(null);
    setLoading(true);
    try {
      const max = parseMaxPrice(maxPrice);
      if (max === null) {
        setError("Укажите корректную максимальную цену");
        setLoading(false);
        return;
      }
      const res = await recommend(client, {
        vibe_text: text.trim(),
        occasion_tags: occasionTags.length ? occasionTags : undefined,
        preferred_kinds: kinds.length ? kinds : undefined,
        budget: budget ? BUDGET_VALUE[budget] : undefined,
        max_price: max,
        limit: 6,
      });
      setResults(res.items);
    } catch (err: unknown) {
      setError(friendlyError(err, "Не удалось подобрать"));
    } finally {
      setLoading(false);
    }
  }

  return (
    <div data-testid="vibe-page">
      <h1>Подбор по настроению</h1>
      <form
        data-testid="vibe-form"
        onSubmit={(e) => {
          e.preventDefault();
          void submit();
        }}
      >
        <Textarea
          label="Настроение"
          data-testid="vibe-text"
          value={vibeText}
          onChange={(e) => setVibeText(e.target.value)}
        />
        <p data-testid="vibe-lang-hint">
          Подбор понимает русские и английские слова — например: «вечер с друзьями» или «dry red
          wine».
        </p>
        {formError ? (
          <p data-testid="vibe-error" role="alert">
            {formError}
          </p>
        ) : null}
        <fieldset data-testid="vibe-occasion">
          <legend>Повод</legend>
          {occasionsFailed && occasions.length === 0 ? (
            <p data-testid="vibe-occasion-fallback">Не удалось загрузить поводы</p>
          ) : null}
          {occasions.map((o) => (
            <label
              key={o.slug}
              data-testid={`vibe-occasion-row-${o.slug}`}
              className="vibe-check-row"
            >
              <input
                type="checkbox"
                data-testid={`vibe-occasion-${o.slug}`}
                checked={occasionTags.includes(o.slug)}
                onChange={() => toggle(occasionTags, o.slug, setOccasionTags)}
              />
              <span>{OCCASION_LABELS[o.slug] ?? o.slug}</span>
            </label>
          ))}
        </fieldset>
        <div data-testid="vibe-budget-field">
          <label htmlFor="vibe-budget">Бюджет</label>
          <select
            id="vibe-budget"
            data-testid="vibe-budget"
            value={budget}
            onChange={(e) => setBudget(e.target.value)}
          >
            {BUDGET_OPTIONS.map((o) => (
              <option key={o.value} value={o.value}>
                {o.label}
              </option>
            ))}
          </select>
        </div>
        <fieldset data-testid="vibe-kinds">
          <legend>Вид напитка</legend>
          {KIND_OPTIONS.map((k) => (
            <label key={k} data-testid={`vibe-kind-row-${k}`} className="vibe-check-row">
              <input
                type="checkbox"
                data-testid={`vibe-kind-${k}`}
                checked={kinds.includes(k)}
                onChange={() => toggle(kinds, k, setKinds)}
              />
              <span>{KIND_LABELS[k] ?? k}</span>
            </label>
          ))}
        </fieldset>
        <div data-testid="vibe-price-field">
          <label htmlFor="vibe-max-price">МАКСИМАЛЬНАЯ ЦЕНА (₽)</label>
          <input
            id="vibe-max-price"
            data-testid="vibe-max-price"
            inputMode="numeric"
            value={maxPrice}
            onChange={(e) => setMaxPrice(e.target.value)}
            placeholder="Например: 5000"
          />
        </div>
        <Button type="submit" loading={loading} data-testid="vibe-submit">
          Подобрать
        </Button>
      </form>
      {error ? (
        <Banner
          tone="error"
          message={error}
          onRetry={async (): Promise<void> => {
            await submit();
          }}
        />
      ) : null}
      {loading ? <Skeleton data-testid="skeleton-loading" /> : null}
      {results !== null && !loading ? (
        <section data-testid="vibe-results">
          {results.length === 0 ? (
            <p data-testid="vibe-empty-hint">
              Ничего не подошло — попробуйте описать настроение подробнее или поднять лимит цены
            </p>
          ) : (
            results.map((r) => <VibeCard key={r.card.id} rec={r} />)
          )}
          <div data-testid="vibe-refine">
            <label htmlFor="vibe-followup">Уточнение</label>
            <input
              id="vibe-followup"
              data-testid="vibe-followup"
              value={followup}
              onChange={(e) => setFollowup(e.target.value)}
              placeholder="Например: послаще"
            />
            <Button
              type="button"
              variant="secondary"
              loading={loading}
              onClick={async (): Promise<void> => {
                await refine();
              }}
            >
              Уточнить
            </Button>
          </div>
        </section>
      ) : null}
    </div>
  );
}
