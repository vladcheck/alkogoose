import type { Meta, StoryObj } from "@storybook/react-vite";
import { Button } from "./components";

const meta = {
  title: "UI/Button",
  component: Button,
  args: {
    children: "Добавить в корзину",
  },
} satisfies Meta<typeof Button>;

export default meta;
type Story = StoryObj<typeof meta>;

export const Primary: Story = {
  args: { variant: "primary" },
};

export const Secondary: Story = {
  args: { variant: "secondary" },
};

export const Danger: Story = {
  args: { variant: "danger" },
};

export const Ghost: Story = {
  args: { variant: "ghost" },
};

export const Large: Story = {
  args: { size: "lg" },
};

export const Loading: Story = {
  args: { loading: true },
};
