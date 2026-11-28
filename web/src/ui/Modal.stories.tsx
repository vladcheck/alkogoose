import type { Meta, StoryObj } from "@storybook/react-vite";
import { fn } from "storybook/test";
import { Modal } from "@/ui/components";

const meta = {
  title: "UI/Modal",
  component: Modal,
  args: {
    title: "Подтверждение",
    onClose: fn(),
  },
} satisfies Meta<typeof Modal>;

export default meta;
type Story = StoryObj<typeof meta>;

export const Default: Story = {
  args: {
    children: "Удалить товар из корзины?",
  },
};
