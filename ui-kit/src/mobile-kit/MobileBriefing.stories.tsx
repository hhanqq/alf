import type { Meta, StoryObj } from '@storybook/react-vite';
import { MobileBriefing } from './MobileBriefing';

const meta = {
    id: 'mobile-kit-briefing',
    title: 'Мобильный UI-кит/Новостная аналитика',
    component: MobileBriefing,
    parameters: { layout: 'fullscreen' },
    args: { scenario: 'ready', initialPage: 'home' },
    argTypes: {
        scenario: { options: ['ready', 'unknown', 'long', 'empty', 'error', 'loading'], control: 'select' },
        initialPage: { control: false },
    },
    render: args => <MobileBriefing key={args.scenario + '-' + args.initialPage} {...args} />,
} satisfies Meta<typeof MobileBriefing>;

export default meta;
type Story = StoryObj<typeof meta>;
export const Overview: Story = { name: 'Сводка компании' };
export const Detail: Story = { name: 'Полный разбор', args: { initialPage: 'detail' } };
export const Sources: Story = { name: 'Основания и публикации', args: { initialPage: 'sources' } };
export const Unknown: Story = { name: 'Влияние неизвестно', args: { scenario: 'unknown' } };
export const Long: Story = { name: 'Длинный заголовок', args: { scenario: 'long' } };
export const Empty: Story = { name: 'Пустой период', args: { scenario: 'empty' } };
export const ErrorState: Story = { name: 'Ошибка и повтор', args: { scenario: 'error' } };
export const Loading: Story = { name: 'Загрузка', args: { scenario: 'loading' } };
