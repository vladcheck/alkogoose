import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, fn, userEvent, within } from "storybook/test";
import { Pagination } from "./components";

const meta = {
  title: "UI/Pagination",
  component: Pagination,
  args: {
    page: 1,
    pageSize: 10,
    total: 50,
    onChange: fn(),
  },
} satisfies Meta<typeof Pagination>;

export default meta;
type Story = StoryObj<typeof meta>;

export const FirstPage: Story = {
  args: { page: 1, pageSize: 10, total: 50 },
};

export const MiddlePage: Story = {
  args: { page: 3, pageSize: 10, total: 50 },
  play: async ({ args, canvasElement }) => {
    const canvas = within(canvasElement);
    const next = canvas.getByRole("button", { name: "Вперёд" });
    await userEvent.click(next);
    await expect(args.onChange).toHaveBeenCalledWith(args.page + 1);
  },
};

export const SinglePage: Story = {
  args: { page: 1, pageSize: 10, total: 5 },
};
