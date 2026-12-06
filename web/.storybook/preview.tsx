import type { Preview } from "@storybook/react-vite";
import type { ReactElement } from "react";
import { MemoryRouter } from "react-router";
import { mswLoader } from "msw-storybook-addon/csf3";
import { SessionProvider } from "@/auth/session";
import { mswHandlers } from "./msw-handlers";
import "@/ui/tokens.css";
import "@/ui/base.css";
import "@/ui/components/Button.css";
import "@/ui/components/Field.css";
import "@/ui/components/Table.css";
import "@/ui/components/Badge.css";
import "@/ui/components/PriceTag.css";
import "@/ui/components/Skeleton.css";
import "@/ui/components/Banner.css";
import "@/ui/components/Toast.css";
import "@/ui/components/Modal.css";
import "@/ui/components/Empty.css";
import "@/ui/components/Pagination.css";
import "@/ui/components/Card.css";
import "@/ui/components/ProductPhoto.css";
import "@/ui/layout.css";

const preview: Preview = {
  decorators: [
    (Story): ReactElement => (
      <MemoryRouter>
        <SessionProvider>
          <Story />
        </SessionProvider>
      </MemoryRouter>
    ),
  ],
  loaders: [mswLoader()],
  parameters: {
    controls: {
      matchers: {
        color: /(background|color)$/i,
        date: /Date$/i,
      },
    },

    a11y: {
      // 'todo' - show a11y violations in the test UI only
      // 'error' - fail CI on a11y violations
      // 'off' - skip a11y checks entirely
      test: "todo",
    },
  },
  async beforeEach({ msw }) {
    msw.use(...mswHandlers);
  },
};

export default preview;
