import { useEffect, useId, useRef, useState } from "react";
import type {
  ButtonHTMLAttributes,
  HTMLAttributes,
  InputHTMLAttributes,
  ReactNode,
  SelectHTMLAttributes,
  TableHTMLAttributes,
  TextareaHTMLAttributes,
} from "react";
import { formatMoney } from "./format";
import type { Money } from "../api/types";

type TestId = { "data-testid"?: string };

export type ButtonVariant = "primary" | "secondary" | "danger" | "ghost";
export type ButtonSize = "md" | "lg";

export interface ButtonProps extends ButtonHTMLAttributes<HTMLButtonElement> {
  variant?: ButtonVariant;
  size?: ButtonSize;
  loading?: boolean;
}

export function Button({
  variant = "primary",
  size = "md",
  loading = false,
  disabled,
  children,
  ...rest
}: ButtonProps & TestId): ReactNode {
  const { ["data-testid"]: testId, ...buttonRest } = rest;
  return (
    <button
      data-testid={testId ?? `button-${variant}`}
      aria-busy={loading || undefined}
      disabled={disabled ?? loading}
      data-variant={variant}
      data-size={size}
      {...buttonRest}
    >
      {loading ? <span data-testid="button-spinner" aria-hidden="true" /> : null}
      {children}
    </button>
  );
}

interface FieldProps {
  label: string;
  error?: string;
  touched?: boolean;
}

export interface TextInputProps extends InputHTMLAttributes<HTMLInputElement>, FieldProps {}

export function TextInput({
  label,
  error,
  touched,
  id,
  ...rest
}: TextInputProps & TestId): ReactNode {
  const autoId = useId();
  const inputId = id ?? autoId;
  const showError = touched && error ? error : undefined;
  const { ["data-testid"]: _tid, ...inputRest } = rest as InputHTMLAttributes<HTMLInputElement> &
    TestId & { "data-testid"?: string };
  void _tid;
  return (
    <div>
      <label htmlFor={inputId}>{label}</label>
      <input
        id={inputId}
        data-testid={rest["data-testid"]}
        aria-invalid={showError ? true : undefined}
        aria-describedby={showError ? `${inputId}-error` : undefined}
        {...inputRest}
      />
      {showError ? (
        <p id={`${inputId}-error`} role="alert">
          {showError}
        </p>
      ) : null}
    </div>
  );
}

export interface TextareaProps extends TextareaHTMLAttributes<HTMLTextAreaElement>, FieldProps {}

export function Textarea({
  label,
  error,
  touched,
  id,
  ...rest
}: TextareaProps & TestId): ReactNode {
  const autoId = useId();
  const inputId = id ?? autoId;
  const showError = touched && error ? error : undefined;
  const { ["data-testid"]: testId, ...areaRest } =
    rest as TextareaHTMLAttributes<HTMLTextAreaElement> & TestId;
  return (
    <div>
      <label htmlFor={inputId}>{label}</label>
      <textarea
        id={inputId}
        data-testid={testId}
        aria-invalid={showError ? true : undefined}
        aria-describedby={showError ? `${inputId}-error` : undefined}
        {...areaRest}
      />
      {showError ? (
        <p id={`${inputId}-error`} role="alert">
          {showError}
        </p>
      ) : null}
    </div>
  );
}

export interface SelectProps extends SelectHTMLAttributes<HTMLSelectElement>, FieldProps {
  options: { value: string; label: string }[];
}

export function Select({
  label,
  error,
  touched,
  options,
  id,
  ...rest
}: SelectProps & TestId): ReactNode {
  const autoId = useId();
  const inputId = id ?? autoId;
  const showError = touched && error ? error : undefined;
  const { ["data-testid"]: testId, ...selectRest } =
    rest as SelectHTMLAttributes<HTMLSelectElement> & TestId;
  return (
    <div>
      <label htmlFor={inputId}>{label}</label>
      <select
        id={inputId}
        data-testid={testId}
        aria-invalid={showError ? true : undefined}
        aria-describedby={showError ? `${inputId}-error` : undefined}
        {...selectRest}
      >
        {options.map((o) => (
          <option key={o.value} value={o.value}>
            {o.label}
          </option>
        ))}
      </select>
      {showError ? (
        <p id={`${inputId}-error`} role="alert">
          {showError}
        </p>
      ) : null}
    </div>
  );
}

export function Card({ children, ...rest }: HTMLAttributes<HTMLDivElement> & TestId): ReactNode {
  const { ["data-testid"]: testId, ...divRest } = rest;
  return (
    <div data-testid={testId ?? "card"} {...divRest}>
      {children}
    </div>
  );
}

export function PriceTag({
  money,
  ...rest
}: { money: Money } & HTMLAttributes<HTMLSpanElement> & TestId): ReactNode {
  const { ["data-testid"]: testId, ...spanRest } = rest;
  return (
    <span
      data-testid={testId ?? "price-tag"}
      style={{
        fontFamily: "var(--font-display)",
        clipPath: "polygon(0 0, 100% 0, calc(100% - 8px) 100%, 0 100%)",
      }}
      {...spanRest}
    >
      {formatMoney(money)}
    </span>
  );
}

export interface Column<T> {
  key: string;
  header: string;
  render: (row: T) => ReactNode;
  numeric?: boolean;
}

export function Table<T extends { id: string }>({
  columns,
  rows,
  caption,
  ...rest
}: {
  columns: Column<T>[];
  rows: T[];
  caption?: string;
} & TableHTMLAttributes<HTMLTableElement> &
  TestId): ReactNode {
  const { ["data-testid"]: testId, ...tableRest } = rest;
  return (
    <table data-testid={testId ?? "table"} {...tableRest}>
      {caption ? <caption>{caption}</caption> : null}
      <thead style={{ position: "sticky", top: 0 }}>
        <tr>
          {columns.map((c) => (
            <th
              key={c.key}
              data-numeric={c.numeric || undefined}
              style={
                c.numeric ? { textAlign: "right", fontVariantNumeric: "tabular-nums" } : undefined
              }
            >
              {c.header}
            </th>
          ))}
        </tr>
      </thead>
      <tbody>
        {rows.map((row) => (
          <tr key={row.id}>
            {columns.map((c) => (
              <td
                key={c.key}
                data-numeric={c.numeric || undefined}
                style={
                  c.numeric ? { textAlign: "right", fontVariantNumeric: "tabular-nums" } : undefined
                }
              >
                {c.render(row)}
              </td>
            ))}
          </tr>
        ))}
      </tbody>
    </table>
  );
}

export function Badge({
  tone = "info",
  children,
  ...rest
}: {
  tone?: "info" | "success" | "warning" | "error";
  children: ReactNode;
} & HTMLAttributes<HTMLSpanElement> &
  TestId): ReactNode {
  const { ["data-testid"]: testId, ...spanRest } = rest;
  return (
    <span data-testid={testId ?? "badge"} data-tone={tone} {...spanRest}>
      {children}
    </span>
  );
}

export function Skeleton({ ...rest }: HTMLAttributes<HTMLDivElement> & TestId): ReactNode {
  const { ["data-testid"]: testId, ...divRest } = rest;
  return (
    <div
      data-testid={testId ?? "skeleton"}
      aria-busy="true"
      aria-label="Загрузка"
      style={{ animation: "opacity 200ms var(--ease-out)" }}
      {...divRest}
    />
  );
}

export function Banner({
  tone,
  message,
  onRetry,
  ...rest
}: {
  tone: "error" | "info";
  message: string;
  onRetry?: () => void;
} & HTMLAttributes<HTMLDivElement> &
  TestId): ReactNode {
  const { ["data-testid"]: testId, ...divRest } = rest;
  return (
    <div data-testid={testId ?? `banner-${tone}`} role="alert" {...divRest}>
      <p>{message}</p>
      {onRetry ? (
        <button type="button" data-testid="banner-retry" onClick={onRetry}>
          Повторить
        </button>
      ) : null}
    </div>
  );
}

export function Modal({
  title,
  onClose,
  children,
  ...rest
}: {
  title: string;
  onClose: () => void;
  children: ReactNode;
} & HTMLAttributes<HTMLDivElement> &
  TestId): ReactNode {
  const ref = useRef<HTMLDivElement>(null);
  const previouslyFocused = useRef<Element | null>(null);

  useEffect(() => {
    previouslyFocused.current = document.activeElement;
    ref.current?.focus();
    const onKey = (e: KeyboardEvent): void => {
      if (e.key === "Escape") onClose();
      if (e.key === "Tab" && ref.current) {
        const focusables = ref.current.querySelectorAll<HTMLElement>(
          'button, [href], input, select, textarea, [tabindex]:not([tabindex="-1"])',
        );
        if (focusables.length === 0) return;
        const first = focusables[0];
        const last = focusables[focusables.length - 1];
        if (e.shiftKey && document.activeElement === first) {
          e.preventDefault();
          last.focus();
        } else if (!e.shiftKey && document.activeElement === last) {
          e.preventDefault();
          first.focus();
        }
      }
    };
    document.addEventListener("keydown", onKey);
    return () => {
      document.removeEventListener("keydown", onKey);
      if (previouslyFocused.current instanceof HTMLElement) {
        previouslyFocused.current.focus();
      }
    };
  }, [onClose]);

  const { ["data-testid"]: testId, ...divRest } = rest;
  return (
    <div data-testid={testId ?? "modal-overlay"} role="presentation" onClick={onClose}>
      <div
        ref={ref}
        role="dialog"
        aria-modal="true"
        aria-label={title}
        tabIndex={-1}
        onClick={(e) => e.stopPropagation()}
        {...divRest}
      >
        <h2>{title}</h2>
        {children}
      </div>
    </div>
  );
}

export function Empty({
  text,
  cta,
  onCta,
  ...rest
}: {
  text: string;
  cta?: string;
  onCta?: () => void;
} & HTMLAttributes<HTMLDivElement> &
  TestId): ReactNode {
  const { ["data-testid"]: testId, ...divRest } = rest;
  return (
    <div data-testid={testId ?? "empty"} {...divRest}>
      <p>{text}</p>
      {cta ? (
        <button type="button" data-testid="empty-cta" onClick={onCta}>
          {cta}
        </button>
      ) : null}
    </div>
  );
}

export function Pagination({
  page,
  pageSize,
  total,
  onChange,
  ...rest
}: {
  page: number;
  pageSize: number;
  total: number;
  onChange: (page: number) => void;
} & HTMLAttributes<HTMLDivElement> &
  TestId): ReactNode {
  const { ["data-testid"]: testId, ...navRest } = rest;
  const pages = Math.max(1, Math.ceil(total / pageSize));
  return (
    <nav data-testid={testId ?? "pagination"} aria-label="Пагинация" {...navRest}>
      <span data-testid="pagination-info">
        {page} / {pages}
      </span>
      <button
        type="button"
        data-testid="pagination-prev"
        disabled={page <= 1}
        onClick={() => onChange(page - 1)}
      >
        Назад
      </button>
      <button
        type="button"
        data-testid="pagination-next"
        disabled={page >= pages}
        onClick={() => onChange(page + 1)}
      >
        Вперёд
      </button>
    </nav>
  );
}

export function useToast(): { toasts: string[]; push: (t: string) => void } {
  const [toasts, setToasts] = useState<string[]>([]);
  return {
    toasts,
    push: (t: string): void => setToasts((prev) => [...prev, t]),
  };
}

const KIND_MONOGRAM: Record<string, string> = {
  wine: "В",
  beer: "П",
  spirits: "К",
  liqueur: "Л",
  champagne: "Ш",
  cider: "С",
};

export function ProductPhoto({
  kind,
  name,
  url,
}: { kind: string; name: string; url?: string } & TestId): ReactNode {
  if (url) {
    return <img src={url} alt={name} data-testid="product-photo" />;
  }
  const monogram = KIND_MONOGRAM[kind.toLowerCase()] ?? "А";
  return (
    <div data-testid="product-photo-fallback" role="img" aria-label={name}>
      {monogram}
    </div>
  );
}
