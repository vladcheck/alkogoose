import type { Preview } from "@storybook/react-vite";
import type { ReactElement } from "react";
import { MemoryRouter } from "react-router";
import { mswLoader } from "msw-storybook-addon/csf3";
import { SessionProvider } from "@/auth/session";
import { mswHandlers } from "./msw-handlers";
// oxlint-disable-next-line import/no-unassigned-import -- side-effect import applies global tokens in Storybook
import "@/ui/tokens.css";
// oxlint-disable-next-line import/no-unassigned-import -- side-effect import applies global component styles in Storybook
import "@/ui/components.css";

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
