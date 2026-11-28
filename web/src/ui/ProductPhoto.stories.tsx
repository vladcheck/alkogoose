import type { Meta, StoryObj } from "@storybook/react-vite";
import { ProductPhoto } from "@/ui/components";

const meta = {
  title: "UI/ProductPhoto",
  component: ProductPhoto,
  args: {
    kind: "wine",
    name: "Вино красное",
  },
} satisfies Meta<typeof ProductPhoto>;

export default meta;
type Story = StoryObj<typeof meta>;

export const WithImage: Story = {
  args: { url: "/img/wine.jpg" },
};

export const Fallback: Story = {};
