import type { Meta, StoryObj } from "@storybook/react-vite";
import { Textarea } from "@/ui/components";

const meta = {
  title: "UI/Textarea",
  component: Textarea,
  args: {
    label: "Описание",
    placeholder: "Введите описание",
    value: "",
    onChange: (): void => undefined,
  },
} satisfies Meta<typeof Textarea>;

export default meta;
type Story = StoryObj<typeof meta>;

export const Default: Story = {};

export const Error: Story = {
  args: { error: "Обязательное поле", touched: true },
};
