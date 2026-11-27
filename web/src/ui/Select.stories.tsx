import type { Meta, StoryObj } from "@storybook/react-vite";
import { Select } from "./components";

const options = [
  { value: "red", label: "Красное" },
  { value: "white", label: "Белое" },
  { value: "rose", label: "Розовое" },
];

const meta = {
  title: "UI/Select",
  component: Select,
  args: {
    label: "Тип вина",
    options,
    value: "white",
    onChange: () => {},
  },
} satisfies Meta<typeof Select>;

export default meta;
type Story = StoryObj<typeof meta>;

export const Default: Story = {};

export const Error: Story = {
  args: { error: "Выберите значение", touched: true },
};

export const Disabled: Story = {
  args: { disabled: true },
};
