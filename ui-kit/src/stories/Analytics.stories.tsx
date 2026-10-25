import type { Meta, StoryObj } from '@storybook/react-vite';
import { AnalyticsDashboard, MultiBankTable, OperationsFeed } from '../components/analytics';

const meta = {
  id: 'ab5-data', title: 'Референс UI 5.0/Данные и состояния',
  parameters: {
    layout: 'padded',
    docs: { description: { component: 'Реконструкция визуального ряда переданного видео: мультибанк 00:38.75, аналитика 00:40.50, операции 00:42.00. Это локальные демонстрационные данные; банковских запросов и операций нет. Переходы к деталям и интерактивные фильтры допроектированы: в ролике они не раскрыты. Иконки и controls — Core Components / glyph-26. Стилизованные логотипы контрагентов являются приближением.' } },
  },
  decorators: [(Story) => <div className="ab5-theme" style={{ maxWidth: 900, background: '#f1f4f5', padding: 20 }}><Story /></div>],
  tags: ['autodocs'],
} satisfies Meta;
export default meta;
type Story = StoryObj<typeof meta>;

export const Analytics: Story = {
  name: 'Аналитика · кадр 00:40.50',
  render: () => <AnalyticsDashboard />,
  parameters: { docs: { description: { story: 'Поступления/списания, отраслевые тренды и точки роста. Геометрия плиток повторяет ролик и не вычисляется из сумм. Столбцы — иллюстрация без подтверждённых шкалы и периода. Нажатие заголовков и плиток открывает пояснение — расширение прототипа.' } } },
};
export const Multibank: Story = {
  name: 'Мультибанк · кадр 00:38.75',
  render: () => <MultiBankTable />,
  parameters: { docs: { description: { story: 'Сохранены сводные итоги из кадра и видимые группы Альфа-Банка и Сбера. Третий банк ниже границы кадра не выдуман. Значения промоматериала не проверены как финансовый отчёт; суммирование и конвертация валют не выполняются. На узком экране доступна горизонтальная прокрутка.' } } },
};
export const OperationsReference: Story = {
  name: 'Операции · исходный кадр 00:42.00',
  render: () => <OperationsFeed reference />,
  parameters: { docs: { description: { story: 'Исходный снимок: период «Апрель», августовские даты и счётчик 297 сохранены намеренно, как в видео. Видны три строки. После применения любого фильтра отображаются фактический счётчик загруженной выборки и августовский период. Это честно отделяет промокадр от интерактивной модели.' } } },
};
export const OperationsInteractive: Story = {
  name: 'Операции · интерактивная модель',
  render: () => <OperationsFeed />,
  parameters: { docs: { description: { story: 'Расширение: пять согласованных операций августа 2025. Три видимые строки из видео дополнены двумя явно демонстрационными входящими платежами. Работают поиск, направление, банк, статус, счёт, контрагент, минимальная сумма и месяц. Чекбокс заголовка выбирает только видимые строки; скрытые выбранные строки учитываются отдельно. Ни подпись, ни отправка платежа не выполняются.' } } },
};
export const OperationsEmpty: Story = {
  name: 'Операции · нет результатов',
  render: () => <OperationsFeed initialQuery="несуществующий контрагент" />,
  parameters: { docs: { description: { story: 'Допроектированное состояние: ноль результатов, отключён выбор всех строк, есть действие сброса фильтров. В видео пустое состояние не показано.' } } },
};
export const OperationsSearch: Story = {
  name: 'Операции · поиск по контрагенту',
  render: () => <OperationsFeed initialQuery="Росатом" />,
};
export const AnalyticsNarrow: Story = {
  name: 'Аналитика · узкий экран',
  render: () => <div style={{ maxWidth: 430 }}><AnalyticsDashboard /></div>,
  parameters: { viewport: { defaultViewport: 'mobile1' }, docs: { description: { story: 'Адаптивная компоновка — расширение прототипа; мобильный интерфейс в видео не показан.' } } },
};
