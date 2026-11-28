import type { Meta, StoryObj } from "@storybook/react-vite";
import { Plus } from "lucide-react";
import { fn } from "storybook/test";
import { IconButton } from "@/ui/components";

const meta = {
  title: "UI/IconButton",
  component: IconButton,
  args: {
    label: "Добавить в корзину",
    children: <Plus size={20} aria-hidden="true" />,
    onClick: fn(),
  },
} satisfies Meta<typeof IconButton>;

export default meta;
type Story = StoryObj<typeof meta>;

export const Ghost: Story = {
  args: { variant: "ghost" },
};

export const Primary: Story = {
  args: { variant: "primary" },
};

export const Secondary: Story = {
  args: { variant: "secondary" },
};

export const Danger: Story = {
  args: { variant: "danger" },
};

export const Large: Story = {
  args: { size: "lg" },
};

export const Loading: Story = {
  args: { loading: true },
};
