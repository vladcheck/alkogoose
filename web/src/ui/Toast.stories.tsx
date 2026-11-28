import type { ReactNode } from "react";
import { Button } from "@/ui/components";

import type { Meta, StoryObj } from "@storybook/react-vite";
import { useToast } from "@/ui/components";

function ToastHarness(): ReactNode {
  const { toasts, push } = useToast();
  return (
    <div>
      <Button onClick={() => push("Добавлено в корзину")}>Показать тост</Button>
      <ul data-testid="toast-list">
        {toasts.map((t) => (
          <li key={t} data-testid="toast-item">
            {t}
          </li>
        ))}
      </ul>
    </div>
  );
}

const meta = {
  title: "UI/Toast",
  component: ToastHarness,
} satisfies Meta<typeof ToastHarness>;

export default meta;
type Story = StoryObj<typeof meta>;

export const Default: Story = {};
