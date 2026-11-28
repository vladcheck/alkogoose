import type { Meta, StoryObj } from "@storybook/react-vite";
import { Badge } from "@/ui/components";

const meta = {
  title: "UI/Badge",
  component: Badge,
  args: {
    children: "В наличии",
  },
} satisfies Meta<typeof Badge>;

export default meta;
type Story = StoryObj<typeof meta>;

export const Info: Story = {
  args: { tone: "info" },
};

export const Error: Story = {
  args: { tone: "error" },
};

export const Success: Story = {
  args: { tone: "success" },
};

export const Warning: Story = {
  args: { tone: "warning" },
};
