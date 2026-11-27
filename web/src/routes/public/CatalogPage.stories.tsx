import type { Meta, StoryObj } from "@storybook/react-vite";
import { http, HttpResponse } from "msw";
import { expect } from "storybook/test";
import { makePage, makeProductCard } from "../../test/factories";
import { CatalogPage } from "./CatalogPage";

const meta = {
  component: CatalogPage,
  tags: ["ai-generated", "needs-work"],
} satisfies Meta<typeof CatalogPage>;

export default meta;
type Story = StoryObj<typeof meta>;

export const Default: Story = {
  play: async ({ canvas }) => {
    await expect(await canvas.findByRole("heading", { name: "Виски Выдержанный" })).toBeVisible();
  },
};

export const CssCheck: Story = {
  play: async ({ canvas }) => {
    const heading = await canvas.findByRole("heading", { name: "Виски Выдержанный" });
    const card = heading.closest('[data-testid="product-card"]');
    if (!card) throw new Error("product-card not found");
    // product-card uses --r-card (10px) — fails if components.css did not load.
    await expect(getComputedStyle(card).borderRadius).toBe("10px");
  },
};

export const Empty: Story = {
  parameters: {
    msw: {
      handlers: [
        http.get("/v1/catalog", () => HttpResponse.json({ items: [], page: makePage(1, 20, 0) })),
      ],
    },
  },
};

export const ThreeItems: Story = {
  parameters: {
    msw: {
      handlers: [
        http.get("/v1/catalog", () =>
          HttpResponse.json({
            items: [
              { ...makeProductCard("p-1"), name: "Виски Выдержанный" },
              { ...makeProductCard("p-2"), name: "Вино Красное" },
              { ...makeProductCard("p-3"), name: "Ром Тёмный" },
            ],
            page: makePage(1, 20, 3),
          }),
        ),
      ],
    },
  },
  play: async ({ canvas }) => {
    const cards = await canvas.findAllByTestId("product-card");
    await expect(cards).toHaveLength(3);
  },
};
