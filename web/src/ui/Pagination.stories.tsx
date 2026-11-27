import type { Meta, StoryObj } from "@storybook/react-vite";
import { Pagination } from "./components";

const meta = {
  title: "UI/Pagination",
  component: Pagination,
  args: {
    page: 1,
    pageSize: 10,
    total: 50,
    onChange: () => {},
  },
} satisfies Meta<typeof Pagination>;

export default meta;
type Story = StoryObj<typeof meta>;

export const FirstPage: Story = {
  args: { page: 1, pageSize: 10, total: 50 },
};

export const MiddlePage: Story = {
  args: { page: 3, pageSize: 10, total: 50 },
};

export const SinglePage: Story = {
  args: { page: 1, pageSize: 10, total: 5 },
};
