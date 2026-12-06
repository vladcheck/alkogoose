import { useState } from "react";
import type { ReactNode } from "react";
import type { TestId } from "@/ui/components/shared";

const KIND_MONOGRAM: Record<string, string> = {
  wine: "В",
  beer: "П",
  spirits: "К",
  whiskey: "W",
  vodka: "V",
  cognac: "C",
  rum: "R",
  gin: "G",
  tequila: "T",
  liqueur: "Л",
  bitter: "B",
  vermouth: "М",
  champagne: "Ш",
  cider: "С",
  sake: "S",
  mead: "M",
};

export function ProductPhoto({
  kind,
  name,
  url,
}: { kind: string; name: string; url?: string } & TestId): ReactNode {
  const [failed, setFailed] = useState(false);
  if (url && !failed) {
    return <img src={url} alt={name} data-testid="product-photo" onError={() => setFailed(true)} />;
  }
  const monogram = KIND_MONOGRAM[kind.toLowerCase()] ?? "А";
  return (
    <div data-testid="product-photo-fallback" role="img" aria-label={name}>
      <span data-testid="product-photo-monogram" aria-hidden="true">
        {monogram}
      </span>
    </div>
  );
}
