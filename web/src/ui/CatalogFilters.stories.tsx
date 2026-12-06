import { useState } from "react";
import type { ComponentProps, ReactElement, ReactNode } from "react";
import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, fn, userEvent, within } from "storybook/test";
import type { CatalogFilterValues } from "@/ui/catalog";
import { CatalogFilters } from "@/ui/catalog";

const EMPTY_VALUES: CatalogFilterValues = {
  kind: "",
  brand: "",
  min_price: "",
  max_price: "",
  min_abv: "",
  max_abv: "",
  min_vintage: "",
  max_vintage: "",
  q: "",
};

function StatefulFilters(args: ComponentProps<typeof CatalogFilters>): ReactNode {
  const [values, setValues] = useState(args.values);
  return (
    <CatalogFilters
      values={values}
      onChange={(patch) => {
        setValues((prev) => ({ ...prev, ...patch }));
        args.onChange(patch);
      }}
      onReset={() => {
        setValues(EMPTY_VALUES);
        args.onReset();
      }}
    />
  );
}

const meta = {
  title: "UI/CatalogFilters",
  component: CatalogFilters,
  args: {
    values: EMPTY_VALUES,
    onChange: fn(),
    onReset: fn(),
  },
  render: (args): ReactElement => <StatefulFilters {...args} />,
} satisfies Meta<typeof CatalogFilters>;

export default meta;
type Story = StoryObj<typeof meta>;

export const Defaults: Story = {};

export const Filled: Story = {
  args: {
    values: {
      ...EMPTY_VALUES,
      kind: "wine",
      brand: "Гусь",
      min_price: "1000",
      max_price: "20000",
      min_abv: "5",
      max_abv: "12",
      min_vintage: "1990",
      max_vintage: "2019",
      q: "красное",
    },
  },
};

export const ChangeKind: Story = {
  play: async ({ args, canvasElement }) => {
    const canvas = within(canvasElement);
    // The filters hold a draft; onChange fires on Apply, not on every keystroke.
    await userEvent.selectOptions(canvas.getByTestId("filter-kind"), "wine");
    await expect(canvas.getByTestId("filter-kind")).toHaveValue("wine");
    await userEvent.click(canvas.getByTestId("filter-apply"));
    await expect(args.onChange).toHaveBeenCalledWith(expect.objectContaining({ kind: "wine" }));
  },
};
