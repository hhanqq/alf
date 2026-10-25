import type { StorybookConfig } from '@storybook/react-vite';

const config: StorybookConfig = {
  stories: ['../src/**/*.stories.@(ts|tsx)'],
  addons: ['@storybook/addon-docs', '@storybook/addon-a11y'],
  framework: '@storybook/react-vite',
  staticDirs: ['../public'],
  core: { disableTelemetry: true },
  async viteFinal(config) {
    const { mergeConfig } = await import('vite');
    return mergeConfig(config, {
      resolve: { alias: [
        { find: /^@alfalab\/core-components\/([^/]+)$/, replacement: '@alfalab/core-components/$1/esm' },
        { find: /^@alfalab\/core-components\/([^/]+)\/(desktop|mobile)$/, replacement: '@alfalab/core-components/$1/esm/$2' },
      ] },
      build: { chunkSizeWarningLimit: 1800 },
    });
  },
};
export default config;
