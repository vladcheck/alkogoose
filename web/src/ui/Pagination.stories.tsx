import { useState } from "react";
import type { ComponentProps, ReactNode } from "react";
import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, fn, userEvent, within } from "storybook/test";
import { Pagination } from "./components";

function StatefulPagination(args: ComponentProps<typeof Pagination>): ReactNode {
  const [page, setPage] = useState(args.page);
  return (
    <Pagination
      {...args}
      page={page}
      onChange={(next) => {
        if (typeof next === "number") {
          setPage(next);
          args.onChange(next);
        }
      }}
    />
  );
}

const meta = {
  title: "UI/Pagination",
  component: Pagination,
  args: {
    page: 1,
    pageSize: 10,
    total: 50,
    onChange: fn(),
  },
  render: (args) => <StatefulPagination {...args} />,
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
    await expect(canvas.getByTestId("pagination-info")).toHaveTextContent(`${args.page} / 5`);
    await userEvent.click(canvas.getByRole("button", { name: "Вперёд" }));
    await expect(canvas.getByTestId("pagination-info")).toHaveTextContent(`${args.page + 1} / 5`);
    await expect(args.onChange).toHaveBeenCalledWith(args.page + 1);
  },
};

export const SinglePage: Story = {
  args: { page: 1, pageSize: 10, total: 5 },
};
