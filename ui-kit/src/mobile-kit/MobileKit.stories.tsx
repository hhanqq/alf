import { useId, useState, type ReactNode } from 'react';
import { NavigationHomeMIcon } from '@alfalab/icons-glyph/NavigationHomeMIcon';
import { CoinCoinArrowRightLineExtMIcon } from '@alfalab/icons-glyph/CoinCoinArrowRightLineExtMIcon';
import { ClockLineMIcon } from '@alfalab/icons-glyph/ClockLineMIcon';
import { DotsHorizontalMIcon } from '@alfalab/icons-glyph/DotsHorizontalMIcon';
import type { Meta, StoryObj } from '@storybook/react-vite';
import { CalendarIcon, DocumentIcon, DocumentsIcon, EyeIcon, HeartIcon, SearchIcon } from '../icons';
import {
    CompanyHeader, MobileButton, MobileDock, MobileFrame, MobilePanel, MobileRow,
    RoundAction, SegmentPicker, TopicRail, type MobileTopic,
} from './primitives';

const meta = {
    id: 'mobile-kit-foundations',
    title: 'Мобильный UI-кит/Компоненты и размеры',
    parameters: { layout: 'fullscreen' },
} satisfies Meta;
export default meta;
type Story = StoryObj<typeof meta>;

function Sample({ title, children, dark = false }: { title: string; children: ReactNode; dark?: boolean }) {
    return <MobileFrame theme={dark ? 'dark' : 'light'}>
        <main className="mk-content mk-sample">
            <h1>{title}</h1>
            {children}
        </main>
    </MobileFrame>;
}

const measurements = [
    ['Поле экрана', '16 px'], ['Между крупными панелями', '12 px'],
    ['Внутри панели', '20 px'], ['Между кнопками и темами', '8 px'],
    ['Радиус панели', '24 px'], ['Радиус поля и вложенной поверхности', '16 px'],
    ['Радиус кнопки среднего размера', '20 px'],
    ['Текстовая кнопка', '48 px'], ['Круглая кнопка', '44 px'],
    ['Шапка компании', 'от 52 px'], ['Строка с иконкой', 'от 60 px'],
    ['Плитка темы', 'от 132 px'],
];

export const Tokens: Story = {
    name: 'Размеры и цвет',
    render: () => <Sample title="Размеры и цвет">
        <p>Проектные размеры для мобильного веба. Ориентир — пять скриншотов Альфы, приведённых к ширине 390 px.</p>
        <MobilePanel>
            <h2>Геометрия</h2>
            <dl className="mk-measures">{measurements.map(([key, value]) =>
                <div key={key}><dt>{key}</dt><dd>{value}</dd></div>)}</dl>
        </MobilePanel>
        <MobilePanel>
            <h2>Поверхности</h2>
            <ul className="mk-swatches">
                {[
                    ['Фон', 'canvas'], ['Панель', 'surface'], ['Действие', 'button-bg'],
                    ['Сирень', 'lavender'], ['Небо', 'sky'], ['Мята', 'mint'],
                ].map(([label, name]) => <li key={name}><i style={{ background: `var(--mk-${name})` }} />{label}</li>)}
            </ul>
        </MobilePanel>
    </Sample>,
};

function SurfaceSample() {
    const [mode, setMode] = useState('attached');
    return <Sample title="Панели и плашки">
        <p>Белая панель объединяет сведения об одном событии. Цветная полоса под ней показывает условие, которое влияет на вывод.</p>
        <SegmentPicker label="Расположение плашки" value={mode} onChange={setMode}
            items={[{ id: 'attached', label: 'Вместе' }, { id: 'separate', label: 'Отдельно' }]} />
        <MobilePanel accent="lavender" footerMode={mode === 'attached' ? 'attached' : 'separate'}
            footer="Только для заказов на новых условиях">
            <h2>Срок оплаты может сдвинуться</h2>
            <p>Поставщик сократил отсрочку. Стоит проверить ближайшие закупки.</p>
        </MobilePanel>
        <MobilePanel><h2>Когда отделять полосу</h2><p>Присоединённая полоса уточняет эту панель. Отдельная описывает контекст группы. Текст и высота растут вместе с содержанием.</p></MobilePanel>
    </Sample>;
}
export const Surfaces: Story = { name: 'Панели и плашки', render: () => <SurfaceSample /> };

function ButtonSample() {
    const [saved, setSaved] = useState(false);
    const [showSource, setShowSource] = useState(false);
    const detailsId = useId();
    return <Sample title="Кнопки и действия">
        <MobilePanel>
            <h2>Действия с новостью</h2>
            <div className="mk-actions">
                <MobileButton icon={<DocumentIcon aria-hidden="true" />} expanded={showSource} controls={detailsId}
                    onClick={() => setShowSource(!showSource)}>{showSource ? 'Скрыть источник' : 'Показать источник'}</MobileButton>
                <MobileButton kind="secondary" pressed={saved} onClick={() => setSaved(!saved)}>
                    {saved ? 'Сохранено' : 'Сохранить'}
                </MobileButton>
            </div>
            <p id={detailsId} hidden={!showSource}>Учебная публикация об условиях поставки.</p>
        </MobilePanel>
        <MobilePanel>
            <h2>Короткие действия</h2>
            <div className="mk-actions">
                <RoundAction label="Источник" icon={<DocumentIcon />} onClick={() => setShowSource(!showSource)} pressed={showSource} />
                <RoundAction label={saved ? 'Сохранено' : 'Сохранить'} icon={<HeartIcon />} onClick={() => setSaved(!saved)} pressed={saved} />
            </div>
        </MobilePanel>
        <MobilePanel>
            <h2>Компактное скругление</h2>
            <MobileButton shape="rounded" block pressed={saved} onClick={() => setSaved(!saved)}>
                {saved ? 'Убрать новость из сохранённых материалов' : 'Сохранить новость для следующего обсуждения'}
            </MobileButton>
            <MobileButton kind="secondary" block disabled onClick={() => setShowSource(true)}>Источник недоступен</MobileButton>
        </MobilePanel>
    </Sample>;
}
export const Buttons: Story = { name: 'Кнопки и быстрые действия', render: () => <ButtonSample /> };

function HeaderSample() {
    const companies = ['Северные материалы', 'Городская торговля'];
    const [company, setCompany] = useState(companies[0]);
    const [choosing, setChoosing] = useState(false);
    const [saved, setSaved] = useState(false);
    return <MobileFrame>
        <CompanyHeader company={company} role="Финансовый директор" initials={company === companies[0] ? 'СМ' : 'ГТ'}
            contextExpanded={choosing} onContext={() => setChoosing(!choosing)} action={{ label: 'Сохранённые новости', icon: <HeartIcon />, onClick: () => setSaved(!saved) }} />
        <main className="mk-content mk-sample">
            <h1>Контекст компании</h1>
            {choosing && <MobilePanel>
                <h2>Выберите компанию</h2>
                {companies.map(name => <MobileRow key={name} title={name} trailing={name === company ? 'Выбрана' : undefined}
                    onClick={() => { setCompany(name); setChoosing(false); }} />)}
            </MobilePanel>}
            {saved && <MobilePanel><h2>Сохранённые новости</h2><p>Для выбранной компании пока ничего не сохранено.</p></MobilePanel>}
            <p>Откройте выбор компании в шапке. Под названием видна роль пользователя.</p>
        </main>
    </MobileFrame>;
}
export const Header: Story = { name: 'Компания и роль', render: () => <HeaderSample /> };

const modes = [{ id: 'news', label: 'Публикации', icon: <DocumentsIcon /> }, { id: 'bank', label: 'Исследования', icon: <DocumentIcon /> }];
const destinations = [
    { id: 'bank', label: 'Главная', icon: <NavigationHomeMIcon /> },
    { id: 'payment', label: 'Платежи', icon: <CoinCoinArrowRightLineExtMIcon className="mk-dock-payment-icon" /> },
    { id: 'assistant', label: 'Помощник', accent: true, icon: <img src="/assets/ui5/assistant-dock-orb.webp" width="48" height="48" alt="" /> },
    { id: 'history', label: 'История', icon: <ClockLineMIcon /> },
    { id: 'more', label: 'Ещё', icon: <DotsHorizontalMIcon className="mk-dock-more-icon" /> },
];
function RowsSample() {
    const [tab, setTab] = useState('news');
    const [destination, setDestination] = useState('bank');
    const [open, setOpen] = useState(false);
    const select = (id: string) => { setTab(id); setOpen(false); };
    return <Sample title="Строки и навигация">
        <SegmentPicker label="Тип материала" value={tab} items={modes} onChange={select} />
        <MobilePanel>
            <MobileRow icon={tab === 'news' ? <DocumentsIcon /> : <DocumentIcon />}
                title={tab === 'news' ? 'Сообщение поставщика' : 'Обзор стоимости материалов'}
                description="Учебный материал" onClick={() => setOpen(!open)} />
            {open && <p>{tab === 'news' ? 'Указаны условия оплаты новых заказов.' : 'Приведена динамика цен для корзины промышленных материалов.'}</p>}
            <MobileRow icon={<CalendarIcon />} title="Дата публикации" description="24 октября" />
        </MobilePanel>
        <h2>Нижняя навигация</h2>
        <MobileDock label="Основные разделы" value={destination} items={destinations} onChange={setDestination} />
    </Sample>;
}
export const Rows: Story = { name: 'Строки и навигация', render: () => <RowsSample /> };

const topics: MobileTopic[] = [
    { id: 'purchases', title: 'Закупки', caption: 'Условия поставок', tone: 'sky', art: <img alt="" src="/assets/ui5/research-report-object.png" /> },
    { id: 'finance', title: 'Финансы', caption: 'Стоимость кредита', tone: 'lavender', art: <img alt="" src="/assets/ui5/market-rate-object.webp" /> },
    { id: 'regulation', title: 'Регулирование', caption: 'Новые требования', tone: 'mint', art: <DocumentIcon /> },
];

function TopicsSample({ dark = false }: { dark?: boolean }) {
    const [selected, setSelected] = useState(topics[0].id);
    const active = topics.find(item => item.id === selected)!;
    return <MobileFrame theme={dark ? 'dark' : 'light'}>
        <CompanyHeader company="Северные материалы" role="Финансовый директор" initials="СМ" />
        <main className="mk-content mk-sample">
            <h1>{dark ? 'Вечерняя сводка' : 'Темы подборки'}</h1>
            <TopicRail items={topics} value={selected} onSelect={setSelected} />
            <MobilePanel accent="lavender" footer="Учебная подборка">
                <h2>{active.title}</h2>
                <MobileRow icon={<EyeIcon />} title={active.caption} description="По профилю компании" />
            </MobilePanel>
        </main>
    </MobileFrame>;
}
export const Topics: Story = { name: 'Горизонтальные плитки', render: () => <TopicsSample /> };
export const Dark: Story = { name: 'Тёмные поверхности', render: () => <TopicsSample dark /> };
