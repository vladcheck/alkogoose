import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect } from "storybook/test";
import { AdminLayout, SiteLayout } from "@/ui/layout";

const meta = {
  component: SiteLayout,
  tags: ["ai-generated", "needs-work"],
} satisfies Meta<typeof SiteLayout>;

export default meta;
type Story = StoryObj<typeof meta>;

export const SiteGuest: Story = {
  play: async ({ canvas }) => {
    await expect(canvas.getByTestId("logo")).toHaveAttribute("href", "/");
    await expect(await canvas.findByRole("link", { name: "Войти" })).toBeVisible();
  },
};

export const Admin: Story = {
  render: () => <AdminLayout />,
};
