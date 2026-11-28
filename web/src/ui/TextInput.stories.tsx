import type { Meta, StoryObj } from "@storybook/react-vite";
import { TextInput } from "@/ui/components";

const meta = {
  title: "UI/TextInput",
  component: TextInput,
  args: {
    label: "Название",
    placeholder: "Введите название",
    value: "",
    onChange: (): void => undefined,
  },
} satisfies Meta<typeof TextInput>;

export default meta;
type Story = StoryObj<typeof meta>;

export const Default: Story = {};

export const WithValue: Story = {
  args: { value: "Гусь-обнимусь" },
};

export const Error: Story = {
  args: { error: "Обязательное поле", touched: true },
};

export const Disabled: Story = {
  args: { disabled: true },
};
