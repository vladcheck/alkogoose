import type { Meta, StoryObj } from "@storybook/react-vite";
import { PriceTag } from "@/ui/components";

const meta = {
  title: "UI/PriceTag",
  component: PriceTag,
  args: {
    money: { amount_minor: 129900, currency: "RUB" },
  },
} satisfies Meta<typeof PriceTag>;

export default meta;
type Story = StoryObj<typeof meta>;

export const Regular: Story = {
  args: { money: { amount_minor: 129900, currency: "RUB" } },
};

export const Zero: Story = {
  args: { money: { amount_minor: 0, currency: "RUB" } },
};
