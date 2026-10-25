import type { Preview } from '@storybook/react-vite';
import '@alfalab/core-components/themes/corp.css';
import '../src/theme.css';

const preview: Preview = {
  parameters: {
    layout: 'padded',
    controls: { expanded: true },
    backgrounds: { options: { bank: { name: 'Альфа · светлая', value: '#f1f4f5' }, white: { name: 'Белый', value: '#ffffff' } } },
    options: { storySort: { order: ['Дизайн-система проекта', 'Проектные экраны', 'Проектные компоненты', 'Основы', 'Компоненты', 'Референс UI 5.0', 'Для нашей аналитики'] } },
    docs: { toc: true },
    a11y: { test: 'todo' },
  },
  initialGlobals: { backgrounds: { value: 'bank' } },
  decorators: [(Story) => <div className="ab5-theme"><Story /></div>],
};
export default preview;
