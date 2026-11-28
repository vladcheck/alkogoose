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
  args: { url: "https://picsum.photos/seed/wine/300/300" },
};

export const Fallback: Story = {};
