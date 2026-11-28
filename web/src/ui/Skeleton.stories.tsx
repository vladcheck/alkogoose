import type { Meta, StoryObj } from "@storybook/react-vite";
import { Skeleton } from "@/ui/components";

const meta = {
  title: "UI/Skeleton",
  component: Skeleton,
} satisfies Meta<typeof Skeleton>;

export default meta;
type Story = StoryObj<typeof meta>;

export const Line: Story = {
  args: { style: { width: 200, height: 16 } },
};

export const Card: Story = {
  args: { style: { width: 280, height: 120 } },
};
