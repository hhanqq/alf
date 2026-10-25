import { useState } from 'react';
import type { Meta, StoryObj } from '@storybook/react-vite';
import { InputDesktop } from '@alfalab/core-components/input/desktop';
import { Checkbox } from '@alfalab/core-components/checkbox';
import { Switch } from '@alfalab/core-components/switch';
import { SelectDesktop } from '@alfalab/core-components/select/desktop';
import { BankButton, RoleCard, RoleSwitcher, CompanySwitcher, SectionTabs, VisibilityControls, Badge } from '../components/primitives';
import { BalanceCard, WorkQueue, EditorialStory, PersonalSummary, QuickActions, LoyaltyDeck } from '../components/cards';
import { Sidebar, AssistantDock } from '../components/shell';
import { BiometricCard } from '../components/onboarding';
import { SearchIcon, PlusIcon } from '../icons';
import type { RoleId, CompanyId } from '../data';

const meta = {
  id: 'ab5-components', title: 'Компоненты/Каталог',
  parameters: { layout: 'padded', docs: { description: { component: 'Компоненты, извлечённые из видео. Поведение, не раскрытое записью, помечено как расширение. Все банковские значения — иллюстрация из промоматериала, операции локальные. Core controls сохраняют библиотечные состояния клавиатуры, focus, disabled и error.' } } },
  tags: ['autodocs'],
} satisfies Meta;
export default meta;
type Story = StoryObj<typeof meta>;
export const Buttons: Story = { name: 'Кнопки · Core', render: () => <div className="ab5-example-grid"><BankButton view="primary">Войти по биометрии</BankButton><BankButton view="secondary" leftAddons={<PlusIcon />}>Создать платёж</BankButton><BankButton className="ab5-context-action" view="outlined">Посмотреть</BankButton><BankButton view="primary" loading>Загружаем</BankButton><BankButton disabled>Недоступно</BankButton></div> };
export const Inputs: Story = { name: 'Поля и поиск · Core', render: () => <div className="ab5-example-grid"><InputDesktop placeholder="Контрагент, ИНН, назначение платежа" leftAddons={<SearchIcon />} style={{ width: 420 }} /><InputDesktop label="Название" value="" error="Заполните название" /><InputDesktop label="Недоступное поле" disabled /></div>, parameters: { docs: { description: { story: 'Форма поиска видна на 00:42. Ошибка и disabled — дополнительные стандартные состояния Core, не кадры видео.' } } } };
export const Selects: Story = { name: 'Выбор и переключатели · Core', render: function Controls() { const [checked,setChecked] = useState(false); const [key,setKey] = useState('alfa'); return <div className="ab5-example-grid"><Checkbox label="Выбрать операцию" checked={checked} onChange={(_,p)=>setChecked(p.checked)} /><Switch label="Показывать виджет" checked={checked} onChange={(_,p)=>setChecked(p.checked)} /><SelectDesktop label="Банк" selected={key} options={[{key:'alfa',content:'Альфа-Банк'},{key:'vtb',content:'ВТБ'}]} onChange={({selected})=>selected&&setKey(selected.key)} /></div>; } };
export const RoleTiles: Story = { name: 'Карточки ролей', render: function Cards() { const [selected,setSelected] = useState<RoleId>(); return <div className="ab5-example-grid">{(['entrepreneur','accountant','treasurer','boss'] as const).map(role => <div key={role} style={{ width: 200 }}><RoleCard role={role} selected={selected===role} onSelect={setSelected} /></div>)}</div>; } };
export const RolePicker: Story = { name: 'Переключатель роли · открытый', render: function Picker() { const [role,setRole] = useState<RoleId>('accountant'); return <div style={{ minHeight: 350, padding: 24 }}><RoleSwitcher value={role} onChange={setRole} initiallyOpen /></div>; }, parameters: { docs: { description: { story: '00:31.75–00:32.75. ArrowUp/ArrowDown, Home/End, Enter и Escape; закрытие по клику снаружи. Выбор роли не меняет компанию или полномочия.' } } } };
export const CompanyPicker: Story = { name: 'Компания · независимый контекст', render: function Picker() { const [company,setCompany] = useState<CompanyId>('smart'); return <div style={{ minHeight: 200, display: 'flex', justifyContent: 'center', paddingTop: 24 }}><CompanySwitcher value={company} onChange={setCompany} /></div>; }, parameters: { docs: { description: { story: 'Закрытый элемент виден в шапке видео. Выпадающий список — дополнение UI-кита; отображает только доступные демонстрационные компании.' } } } };
export const SideNavigation: Story = { name: 'Боковая навигация', render: function Nav() { const [active,setActive] = useState('Лента операций'); return <div style={{ width: 192, height: 545 }}><Sidebar active={active} onNavigate={setActive} /></div>; } };
export const Summary: Story = { name: 'Персональная сводка', render: () => <PersonalSummary />, parameters: { docs: { description: { story: '00:22–00:30. Приветствие учитывает контекст, а крупная строка сообщает итог и предлагает одно следующее действие. Триггеры даты и готовности отчётности по видео не установлены.' } } } };
export const Actions: Story = { name: 'Быстрые действия', render: () => <QuickActions /> };
export const BalanceAccountant: Story = { name: 'Счета · бухгалтер', render: () => <div style={{ width: 442 }}><BalanceCard /></div> };
export const BalanceTreasurer: Story = { name: 'Счета · казначей', render: () => <div style={{ width: 442 }}><BalanceCard company="special" /></div> };
export const BalanceHidden: Story = { name: 'Счета · суммы скрыты', render: () => <div style={{ width: 442 }}><BalanceCard company="special" hidden /></div>, parameters: { docs: { description: { story: 'Дополнительное состояние: действия кнопок видимости в ролике не продемонстрированы.' } } } };
export const Queue: Story = { name: 'Дела в работе', render: () => <div className="ab5-example-grid"><div style={{ width: 212 }}><WorkQueue /></div><div style={{ width: 212 }}><WorkQueue company="special" /></div><div style={{ width: 212 }}><WorkQueue empty /></div></div> };
export const Counters: Story = { name: 'Счётчики', render: () => <div className="ab5-example-grid"><Badge count={0}/><Badge count={3}/><Badge count={5} tone="attention"/></div> };
export const Stories: Story = { name: 'Редакционные промоплитки', render: () => <div className="ab5-example-grid"><div style={{ width: 212 }}><EditorialStory /></div><div style={{ width: 212 }}><EditorialStory variant="credit" /></div></div>, parameters: { docs: { description: { story: 'Точные растровые вырезки 00:30 и 00:36, включая текст внутри исходного ролика. Обёртка — переиспользуемая React-кнопка; оригинальное содержимое по нажатию не показано.' } } } };
export const Tabs: Story = { name: 'Вкладки и видимость', render: function InteractiveTabs() { const [selected,setSelected]=useState('Мультибанк'); const [hidden,setHidden]=useState(false); return <div style={{maxWidth:900}}><SectionTabs items={['Мультибанк','Аналитика','Обороты','Сводка']} selected={selected} onChange={setSelected}><VisibilityControls hidden={hidden} onChange={setHidden} /></SectionTabs><p>Выбрано: {selected}. Суммы {hidden?'скрыты':'видимы'}.</p></div>; } };
export const Loyalty: Story = { name: 'Лояльность · задания и баллы', render: () => <div style={{ maxWidth: 900 }}><LoyaltyDeck /></div> };
export const Assistant: Story = { name: 'Постоянный поиск и помощник', render: () => <div style={{maxWidth:1152,paddingTop:300}}><AssistantDock /></div>, parameters: { docs: { description: { story: 'Внизу видео видны режимы «Поиск»/«Офис», поле задачи, сканирование и микрофон. Раскрытие панели, отправка запроса и ответ — допроектированные локальные состояния. Запросы не отправляются в банк, AI или внешние сервисы.' } } } };
export const Auth: Story = { name: 'Биометрический вход · демо', render: () => <BiometricCard /> };
export const Welcome: Story = { name: 'Успешный вход', render: () => <BiometricCard initialState="success" /> };
