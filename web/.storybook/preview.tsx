import type { Preview } from "@storybook/react-vite";
import { MemoryRouter } from "react-router";
import { mswLoader } from "msw-storybook-addon/csf3";
import { SessionProvider } from "../src/auth/session";
import { mswHandlers } from "./msw-handlers";
import "../src/ui/tokens.css";
import "../src/ui/components.css";

const preview: Preview = {
  decorators: [
    (Story) => (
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
