import type { Meta, StoryObj } from "@storybook/react-vite";
import type { ReactElement } from "react";
import { http, HttpResponse } from "msw";
import { expect } from "storybook/test";
import { makePage, makeProductCard } from "@/test/factories";
import { CatalogPage } from "@/routes/public/CatalogPage";
import { ShopPickProvider } from "@/shop/ShopPickContext";

const meta = {
  component: CatalogPage,
  decorators: [
    (Story): ReactElement => (
      <ShopPickProvider>
        <Story />
      </ShopPickProvider>
    ),
  ],
  tags: ["ai-generated", "needs-work"],
} satisfies Meta<typeof CatalogPage>;

export default meta;
type Story = StoryObj<typeof meta>;

export const Default: Story = {
  play: async ({ canvas }) => {
    await expect(await canvas.findByRole("heading", { name: "Виски Выдержанный" })).toBeVisible();
  },
};

export const Empty: Story = {
  beforeEach({ msw }) {
    msw.use(
      http.get("/v1/catalog", () => HttpResponse.json({ items: [], page: makePage(1, 20, 0) })),
    );
  },
};

export const ThreeItems: Story = {
  beforeEach({ msw }) {
    msw.use(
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
    );
  },
  play: async ({ canvas }) => {
    const cards = await canvas.findAllByTestId("product-card");
    await expect(cards).toHaveLength(3);
  },
};
