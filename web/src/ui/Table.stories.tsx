import type { Meta, StoryObj } from "@storybook/react-vite";
import { Table } from "@/ui/components";
import type { Column } from "@/ui/components";

interface ProductRow {
  id: string;
  name: string;
  price: string;
}

const columns: Column<ProductRow>[] = [
  { key: "name", header: "Название", render: (row) => row.name },
  { key: "price", header: "Цена", render: (row) => row.price, numeric: true },
];

const rows: ProductRow[] = [
  { id: "1", name: "Вино красное", price: "1 299 ₽" },
  { id: "2", name: "Пиво светлое", price: "99 ₽" },
  { id: "3", name: "Сидр яблочный", price: "249 ₽" },
];

const meta = {
  title: "UI/Table",
  component: Table<ProductRow>,
  args: {
    columns,
    rows,
    caption: "Каталог",
  },
} satisfies Meta<typeof Table<ProductRow>>;

export default meta;
type Story = StoryObj<typeof meta>;

export const Populated: Story = {
  args: { columns, rows, caption: "Каталог" },
};

export const Empty: Story = {
  args: { columns, rows: [], caption: "Каталог" },
};
