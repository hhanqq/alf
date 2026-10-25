import type { Meta, StoryObj } from '@storybook/react-vite';
import { BankApp, BrowserFrame, EntryDemo, ReferenceComparison } from '../components/shell';
import { EntryScreen, RoleSelection, BiometricCard, LoadingRole } from '../components/onboarding';

const meta = {
  id: 'ab5-screens', title: 'Референс UI 5.0/Экраны',
  component: BankApp,
  parameters: { layout: 'fullscreen', docs: { description: { component: 'Реконструкция предоставленного ролика IMG_3669 (1).MP4, 1280×720. React + Core Components, настоящий Alfa Interface Sans, официальные иконки. Геометрия и тексты воспроизведены по кадрам; фотографии и промоплитки — вырезки из видео. Это не исходники production Альфа-Бизнеса. Вкладка «Сверка» позволяет наложить оригинал.' } } },
  tags: ['autodocs'],
} satisfies Meta<typeof BankApp>;
export default meta;
type Story = StoryObj<typeof meta>;
export const Accountant: Story = { name: 'Бухгалтер · 00:30', args: { initialRole: 'accountant', initialCompany: 'smart' } };
export const Treasurer: Story = { name: 'Казначей · 00:36', args: { initialRole: 'treasurer', initialCompany: 'special' } };
export const Roles: Story = { name: 'Выбор роли · 00:16', render: () => <EntryDemo initialStep="roles" />, parameters: { docs: { description: { story: 'Нажмите карточку: подготовка интерфейса → кабинет. Длительность перехода в демонстрации сокращена. Роль меняет ракурс интерфейса, не права пользователя.' } } } };
export const Login: Story = { name: 'Вход · 00:06', render: () => <EntryDemo /> };
export const Loading: Story = { name: 'Подготовка интерфейса · 00:17.25', render: () => <BrowserFrame><EntryScreen><LoadingRole /></EntryScreen></BrowserFrame> };
export const RoleMenu: Story = { name: 'Меню ролей · 00:32', args: { initialRole: 'accountant', initialCompany: 'smart', initialScreen: 'loyalty', menuInitiallyOpen: true, reference: true } };
export const Loyalty: Story = { name: 'Выгода · 00:31.25', args: { initialScreen: 'loyalty', reference: true } };
export const Multibank: Story = { name: 'Мультибанк · 00:38.75', args: { initialRole: 'treasurer', initialCompany: 'special', initialScreen: 'multibank' } };
export const Analytics: Story = { name: 'Аналитика · 00:40.50', args: { initialRole: 'treasurer', initialCompany: 'special', initialScreen: 'analytics' } };
export const Operations: Story = { name: 'Лента операций · 00:42', args: { initialRole: 'treasurer', initialCompany: 'special', initialScreen: 'operations', reference: true }, parameters: { docs: { description: { story: 'В исходном промокадре апрельский период не совпадает с августовскими датами. Здесь исходные подписи сохранены. После использования фильтров работает согласованная демонстрационная модель.' } } } };
export const CompareAccountant: Story = { name: 'Сверка · бухгалтер', render: () => <ReferenceComparison frame="accountant"><BankApp /></ReferenceComparison> };
export const CompareTreasurer: Story = { name: 'Сверка · казначей', render: () => <ReferenceComparison frame="treasurer"><BankApp initialRole="treasurer" initialCompany="special" /></ReferenceComparison> };
export const CompareRoles: Story = { name: 'Сверка · выбор роли', render: () => <ReferenceComparison frame="roles"><BrowserFrame><EntryScreen><RoleSelection onSelect={() => {}} /></EntryScreen></BrowserFrame></ReferenceComparison> };
export const CompareAnalytics: Story = { name: 'Сверка · аналитика', render: () => <ReferenceComparison frame="analytics"><BankApp initialRole="treasurer" initialCompany="special" initialScreen="analytics" /></ReferenceComparison> };
export const CompareOperations: Story = { name: 'Сверка · операции', render: () => <ReferenceComparison frame="operations"><BankApp initialRole="treasurer" initialCompany="special" initialScreen="operations" reference /></ReferenceComparison> };
