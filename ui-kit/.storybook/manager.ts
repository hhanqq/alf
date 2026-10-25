import { addons } from 'storybook/manager-api';
import { create } from 'storybook/theming';

addons.setConfig({
  theme: create({ base: 'light', brandTitle: 'Альфа · Бизнес-аналитика', brandUrl: '?path=/story/ab5-system--start', colorPrimary: '#ef3124', colorSecondary: '#565860', fontBase: 'Arial, sans-serif' }),
  panelPosition: 'bottom',
});
