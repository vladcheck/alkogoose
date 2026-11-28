import type { Meta, StoryObj } from "@storybook/react-vite";
import { Card } from "@/ui/components";

const meta = {
  title: "UI/Card",
  component: Card,
} satisfies Meta<typeof Card>;

export default meta;
type Story = StoryObj<typeof meta>;

export const Default: Story = {
  args: {
    children: "Содержимое карточки",
  },
};

export const WithTitle: Story = {
  args: {
    children: (
      <>
        <h3>Заголовок карточки</h3>
        <p>Короткое описание товара внутри карточки.</p>
      </>
    ),
  },
};

export const LongContent: Story = {
  args: {
    children: (
      <>
        <h3>Длинная карточка</h3>
        <p>
          Многострочный текст для проверки переносов и отступов внутри карточки. Вторая строка
          описания.
        </p>
      </>
    ),
  },
};
