import { useState } from "react";

export function useToast(): { toasts: string[]; push: (t: string) => void } {
  const [toasts, setToasts] = useState<string[]>([]);
  return {
    toasts,
    push: (t: string): void => setToasts((prev) => [...prev, t]),
  };
}
