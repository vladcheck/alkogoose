import path from "node:path";
import { mergeConfig } from "vite";
import type { StorybookConfig } from "@storybook/react-vite";

const dirname = import.meta.dirname;

const config: StorybookConfig = {
  stories: ["../src/**/*.stories.@(ts|tsx)"],
  staticDirs: ["../public"],
  addons: [
    "@storybook/addon-docs",
    "@storybook/addon-a11y",
    "msw-storybook-addon",
    "@storybook/addon-vitest",
  ],
  framework: "@storybook/react-vite",
  viteFinal(cfg) {
    return mergeConfig(cfg, { resolve: { alias: { "@": path.join(dirname, "../src") } } });
  },
};
export default config;
