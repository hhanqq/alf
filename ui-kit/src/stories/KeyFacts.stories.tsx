import type { Meta, StoryObj } from '@storybook/react-vite';
import { KeyFacts } from '../components/KeyFacts';

const meta = { title: 'Проектные компоненты/Ключевые факты', component: KeyFacts, parameters: { layout: 'padded', docs: { description: { component: 'Редакторская выжимка для быстрого чтения: факт, значение для задачи и существенная оговорка. Не режет текст автоматически. Один смысловой акцент; основания и настройки располагаются отдельно. Применяется в раскрытом календаре.' } } } } satisfies Meta<typeof KeyFacts>;
export default meta;
type Story = StoryObj<typeof meta>;
export const Calendar: Story = { name: 'Календарь · факт и значение', args: { facts: [
    { label: 'Что выйдет', value: 'Данные о кредитах населению', note: 'По состоянию на 1 октября' },
    { label: 'Для вашего бизнеса', value: 'Ориентир для оценки спроса', note: 'Общая статистика не описывает продажи компании.', emphasis: true },
] } };
export const Uncertain: Story = { name: 'Связь не подтверждена', args: { facts: [
    { label: 'Что выйдет', value: 'Средние ставки по кредитам бизнесу', note: 'За сентябрь · не условия вашего договора' },
    { label: 'Связь с компанией', value: 'Недостаточно данных', note: 'Событие из общего расписания. Применимость нужно проверить.' },
] } };
export const Narrow: Story = { name: 'Узкая колонка · ограничение видно', args: { facts: [
    { label: 'Что выйдет', value: 'Решение по ключевой ставке', note: '18 декабря, 13:30 мск. Решение ещё неизвестно.' },
] }, decorators: [Story => <div style={{ maxWidth: 290 }}><Story /></div>] };
