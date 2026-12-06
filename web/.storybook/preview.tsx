import type { Preview } from "@storybook/react-vite";
import type { ReactElement } from "react";
import { MemoryRouter } from "react-router";
import { mswLoader } from "msw-storybook-addon/csf3";
import { SessionProvider } from "@/auth/session";
import { mswHandlers } from "./msw-handlers";
// oxlint-disable-next-line import/no-unassigned-import -- side-effect import applies global tokens in Storybook
import "@/ui/tokens.css";
// oxlint-disable-next-line import/no-unassigned-import -- side-effect import applies global element defaults in Storybook
import "@/ui/base.css";
// oxlint-disable-next-line import/no-unassigned-import -- side-effect import applies kit styles in Storybook
import "@/ui/components/Button.css";
// oxlint-disable-next-line import/no-unassigned-import -- side-effect import applies kit styles in Storybook
import "@/ui/components/Field.css";
// oxlint-disable-next-line import/no-unassigned-import -- side-effect import applies kit styles in Storybook
import "@/ui/components/Table.css";
// oxlint-disable-next-line import/no-unassigned-import -- side-effect import applies kit styles in Storybook
import "@/ui/components/Badge.css";
// oxlint-disable-next-line import/no-unassigned-import -- side-effect import applies kit styles in Storybook
import "@/ui/components/PriceTag.css";
// oxlint-disable-next-line import/no-unassigned-import -- side-effect import applies kit styles in Storybook
import "@/ui/components/Skeleton.css";
// oxlint-disable-next-line import/no-unassigned-import -- side-effect import applies kit styles in Storybook
import "@/ui/components/Banner.css";
// oxlint-disable-next-line import/no-unassigned-import -- side-effect import applies kit styles in Storybook
import "@/ui/components/Toast.css";
// oxlint-disable-next-line import/no-unassigned-import -- side-effect import applies kit styles in Storybook
import "@/ui/components/Modal.css";
// oxlint-disable-next-line import/no-unassigned-import -- side-effect import applies kit styles in Storybook
import "@/ui/components/Empty.css";
// oxlint-disable-next-line import/no-unassigned-import -- side-effect import applies kit styles in Storybook
import "@/ui/components/Pagination.css";
// oxlint-disable-next-line import/no-unassigned-import -- overrides Badge/PriceTag bases, keep after them
import "@/ui/components/Card.css";
// oxlint-disable-next-line import/no-unassigned-import -- side-effect import applies kit styles in Storybook
import "@/ui/components/ProductPhoto.css";
// oxlint-disable-next-line import/no-unassigned-import -- side-effect import applies layout shells in Storybook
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
