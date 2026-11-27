import type { Meta, StoryObj } from "@storybook/react-vite";
import { Modal } from "./components";

const meta = {
  title: "UI/Modal",
  component: Modal,
  args: {
    title: "Подтверждение",
    onClose: () => {},
  },
} satisfies Meta<typeof Modal>;

export default meta;
type Story = StoryObj<typeof meta>;

export const Default: Story = {
  args: {
    children: "Удалить товар из корзины?",
  },
};
