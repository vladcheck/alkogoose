import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, fn } from "storybook/test";
import { makeProductCard } from "@/test/factories";
import { ProductCardGrid } from "@/ui/catalog";

const meta = {
  title: "UI/ProductCardGrid",
  component: ProductCardGrid,
  args: {
    items: [
      { ...makeProductCard("p-1"), name: "Виски Выдержанный" },
      { ...makeProductCard("p-2"), name: "Вино Красное" },
      { ...makeProductCard("p-3"), name: "Ром Тёмный" },
    ],
    quantities: { "p-1": 2 },
    onAdd: fn(),
    onDecrement: fn(),
    onRemove: fn(),
    onResetFilters: fn(),
  },
} satisfies Meta<typeof ProductCardGrid>;

export default meta;
type Story = StoryObj<typeof meta>;

export const Populated: Story = {
  play: async ({ canvas }) => {
    const cards = await canvas.findAllByTestId("product-card");
    await expect(cards).toHaveLength(3);
  },
};

export const Empty: Story = {
  args: { items: [], quantities: {} },
  play: async ({ canvas }) => {
    await expect(await canvas.findByTestId("catalog-empty")).toBeVisible();
  },
};
