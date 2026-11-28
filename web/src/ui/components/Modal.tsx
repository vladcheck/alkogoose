import { useEffect, useRef } from "react";
import type { HTMLAttributes, ReactNode } from "react";
import type { TestId } from "@/ui/components/shared";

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
    return (): void => {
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
