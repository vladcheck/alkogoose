import type { Meta, StoryObj } from "@storybook/react-vite";
import { NotFoundPage } from "@/routes/public/NotFoundPage";

const meta = {
  component: NotFoundPage,
  tags: ["ai-generated", "needs-work"],
} satisfies Meta<typeof NotFoundPage>;

export default meta;
type Story = StoryObj<typeof meta>;

export const Default: Story = {};
