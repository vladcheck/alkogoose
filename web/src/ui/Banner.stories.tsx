import type { Meta, StoryObj } from "@storybook/react-vite";
import { Banner } from "@/ui/components";

const meta = {
  title: "UI/Banner",
  component: Banner,
  args: {
    message: "Не удалось загрузить каталог",
  },
} satisfies Meta<typeof Banner>;

export default meta;
type Story = StoryObj<typeof meta>;

export const Error: Story = {
  args: { tone: "error" },
};

export const ErrorWithRetry: Story = {
  args: { tone: "error", onRetry: (): void => undefined },
};

export const Info: Story = {
  args: { tone: "info", message: "Доставка от 3 дней" },
};
