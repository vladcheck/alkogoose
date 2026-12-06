import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect } from "storybook/test";
import { LoginPage } from "@/routes/public/LoginPage";

const meta = {
  component: LoginPage,
  tags: ["ai-generated", "needs-work"],
} satisfies Meta<typeof LoginPage>;

export default meta;
type Story = StoryObj<typeof meta>;

export const EmptyValidation: Story = {
  play: async ({ canvas, userEvent }) => {
    await userEvent.click(canvas.getByTestId("login-submit"));
    await expect(await canvas.findByTestId("login-error")).toHaveTextContent(
      "Заполните email и пароль",
    );
  },
};

export const InvalidCredentials: Story = {
  play: async ({ canvas, userEvent }) => {
    await userEvent.type(canvas.getByTestId("login-email"), "bad@example.com");
    await userEvent.type(canvas.getByTestId("login-password"), "wrong");
    await userEvent.click(canvas.getByTestId("login-submit"));
    await expect(await canvas.findByTestId("login-error")).toHaveTextContent(
      "Неверный email или пароль",
    );
  },
};
