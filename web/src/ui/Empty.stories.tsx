import type { Meta, StoryObj } from "@storybook/react-vite";
import { fn } from "storybook/test";
import { Empty } from "@/ui/components";

const meta = {
  title: "UI/Empty",
  component: Empty,
  args: {
    text: "Здесь пока пусто",
  },
} satisfies Meta<typeof Empty>;

export default meta;
type Story = StoryObj<typeof meta>;

export const Plain: Story = {};

export const WithCta: Story = {
  args: { cta: "В каталог", onCta: fn() },
};
