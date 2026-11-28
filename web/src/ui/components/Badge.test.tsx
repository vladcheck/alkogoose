import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { Badge } from "@/ui/components/Badge";
import { Card } from "@/ui/components/Card";
import { Empty } from "@/ui/components/Empty";
import { Skeleton } from "@/ui/components/Skeleton";

describe("Badge", () => {
  it("Badge, Card, Skeleton, Empty render", () => {
    render(
      <>
        <Badge tone="error" data-testid="b">
          ошибка
        </Badge>
        <Card data-testid="c">x</Card>
        <Skeleton data-testid="s" />
        <Empty text="пусто" cta="В каталог" data-testid="e" />
      </>,
    );
    expect(screen.getByTestId("b")).toHaveAttribute("data-tone", "error");
    expect(screen.getByTestId("empty-cta")).toHaveTextContent("В каталог");
  });
});
