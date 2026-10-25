import { useMemo, useState, type ReactNode } from 'react';
import { InputDesktop } from '@alfalab/core-components/input/desktop';
import { Checkbox } from '@alfalab/core-components/checkbox';
import { ButtonDesktop } from '@alfalab/core-components/button/desktop';
import { TagDesktop } from '@alfalab/core-components/tag/desktop';
import { MagnifierLine20Icon } from '@alfalab/icons-glyph-26/MagnifierLine20Icon';
import { ChevronLeftLine20Icon } from '@alfalab/icons-glyph-26/ChevronLeftLine20Icon';
import { ChevronRightLine20Icon } from '@alfalab/icons-glyph-26/ChevronRightLine20Icon';
import { ChevronDownLine24Icon } from '@alfalab/icons-glyph-26/ChevronDownLine24Icon';
import { CalendarLine20Icon } from '@alfalab/icons-glyph-26/CalendarLine20Icon';
import { SlidersHorizontalLine20Icon } from '@alfalab/icons-glyph-26/SlidersHorizontalLine20Icon';
import './analytics.css';

type DetailProps = { onOpen?: (title: string) => void };
function useDetail(onOpen?: DetailProps['onOpen']) {
  const [detail, setDetail] = useState('');
  return { open: (title: string) => onOpen ? onOpen(title) : setDetail(title), detail, close: () => setDetail('') };
}
function Detail({ title, close }: { title: string; close: () => void }) {
  return title ? <aside className="ab5-local-detail" role="status"><div><strong>{title}</strong><p>Демонстрационная детализация. В ролике этот переход не раскрыт; данные и банковские действия не запрашиваются.</p></div><ButtonDesktop size={32} view="transparent" onClick={close}>Закрыть</ButtonDesktop></aside> : null;
}
function Card({ title, open, children, className = '' }: { title: string; open: (title: string) => void; children: ReactNode; className?: string }) {
  return <section className={`ab5-analytics-card ${className}`}><button type="button" className="ab5-card-heading" onClick={() => open(title)}><span>{title}</span><ChevronRightLine20Icon aria-hidden="true" /></button>{children}</section>;
}
const receipts = [
  ['900 034 567,12 ₽', 'ООО «Инновационные решения»'],
  ['1 234 567,12 ₽', 'ПАО «Экспертные консультации»'],
  ['400 567,12 ₽', 'ПАО «Экспертные консультации»'],
  ['120 912,69 ₽', 'ПАО «Глобал коммерс груп»'],
];
const expenses = [
  ['2 400 014 217,11 ₽', 'ООО «Технологические решения»'],
  ['700 034 567,12 ₽', 'Переводы юрлицам'],
  ['240 567,12 ₽', 'ООО «Социал Медиа»'],
  ['143 567,12 ₽', 'АО «Диджитал инновэйшнс»'],
  ['400 567,12 ₽', 'ПАО «Экспертные консультации»'],
  ['200 912,69 ₽', 'Прочее'],
];
/** Геометрия плиток повторяет промокадр 00:40.50, а не вычисленную долю суммы. */
export function AnalyticsDashboard({ onOpen }: DetailProps) {
  const { open, detail, close } = useDetail(onOpen);
  return <div className="ab5-analytics" data-testid="analytics-dashboard">
    <div className="ab5-analytics-top">
      <Card title="Поступления по контрагентам" open={open}><div className="ab5-treemap ab5-treemap-receipts">{receipts.map(([amount, name], i) => <button key={i} type="button" className={`ab5-tile ab5-tile-${i}`} onClick={() => open(`Поступления: ${name}`)}><strong>{amount}</strong><span>{name}</span></button>)}</div></Card>
      <Card title="Списания по контрагентам" open={open}><div className="ab5-treemap ab5-treemap-expenses">{expenses.map(([amount, name], i) => <button key={i} type="button" className={`ab5-tile ab5-tile-${i}`} onClick={() => open(`Списания: ${name}`)}><strong>{amount}</strong><span>{name}</span></button>)}</div></Card>
    </div>
    <div className="ab5-analytics-bottom">
      <Card title="Тренды в ресторанах" open={open} className="ab5-trends"><dl>{[['263%', 'Партнёрство с местными брендами'], ['203%', 'Коллаборации с инфлюенсерами'], ['61%', 'Бесконтактные платежи']].map(([value, label]) => <div key={value}><dt>{value} <span aria-hidden="true">▴</span></dt><dd>{label}</dd></div>)}</dl></Card>
      <Card title="Точки роста" open={open} className="ab5-growth"><div className="ab5-growth-body"><div className="ab5-growth-copy"><p>Средний чек в розничных магазинах по России</p><strong>200 000 ₽</strong><p>Сравните бизнес с конкурентами и примите решение на основе данных</p></div><div className="ab5-growth-chart" role="img" aria-label="Столбчатая иллюстрация из видео, числовая шкала и периоды не указаны"><span className="ab5-chart-guide" />{[41, 75, 30, 20, 80, 20].map((height, i) => <span key={i} className="ab5-growth-bar" style={{ height: `${height}%` }} />)}</div></div></Card>
    </div><Detail title={detail} close={close} />
  </div>;
}
const bankGroups = [
  { name: 'Альфа-Банк', mark: 'А', kind: 'alfa', count: '6 счетов', amounts: ['5 750 300 800,55 RUB', '12 105 300,90 CNY', '8 500 000,20 KZT'], rows: [
    ['Рублёвый счёт', '2718', '90 200 307,95 RUB', '40 150 400,00 RUB', '2 250 300 400,00 RUB'],
    ['Рублёвый счёт', '1930', '80 750 000,00 RUB', '30 200 600,00 RUB', '1 500 000 400,00 RUB'],
    ['Рублёвый счёт', '9259', '20 200 307,95 RUB', '11 150 999,00 RUB', '1 200 000 500,50 RUB'],
    ['Рублёвый счёт', '1747', '80 750 000,00 RUB', '30 200 600,00 RUB', '800 000 000,00 RUB'],
    ['Валютный счёт', '1321', '950 000,20 CNY', '450 000,10 CNY', '12 105 300,90 CNY'],
    ['Валютный счёт', '5131', '10 500 000,00 KZT', '2 000 000,00 KZT', '8 500 000,20 KZT'],
  ] },
  { name: 'Сбер', mark: '◉', kind: 'sber', count: '4 счёта', amounts: ['3 000 374 800,10 RUB', '2 056 500,00 KZT'], rows: [
    ['Рублёвый счёт', '0250', '375 920 300,00 RUB', '2 875 545 500,00 RUB', '1 000 374 856,34 RUB'],
    ['Рублёвый счёт', '1342', '282 500 000,00 RUB', '9 825 000 000,00 RUB', '999 999 184,33 RUB'],
    ['Рублёвый счёт', '1334', '740 000 000,00 RUB', '2 400 000 000,00 RUB', '500 000 759,43 RUB'],
    ['Валютный счёт', '7370', '4 200 100,50 KZT', '1 233 500,00 KZT', '2 056 500,00 KZT'],
  ] },
];
export function MultiBankTable({ onOpen }: DetailProps) {
  const { open, detail, close } = useDetail(onOpen);
  return <section className="ab5-multibank" data-testid="multibank-table"><p className="ab5-muted ab5-bank-eyebrow">В 3 банках</p><h2 className="ab5-bank-total">10 439 825 908,55 RUB <span>·</span> 12 575 301,10 CNY <span>·</span> 10 556 500,20 KZT</h2>
    <div className="ab5-table-scroll"><table className="ab5-bank-table"><thead><tr><th>Банк</th><th>Счёт</th><th>Поступления</th><th>Списания</th><th>Доступно</th></tr></thead><tbody>{bankGroups.map(bank => bank.rows.map((row, i) => <tr key={`${bank.kind}-${i}`} className={i === 0 ? 'ab5-bank-start' : ''}>{i === 0 && <td rowSpan={bank.rows.length} className="ab5-bank-summary"><button type="button" className="ab5-bank-name" onClick={() => open(bank.name)}><span className={`ab5-bank-mark ab5-bank-${bank.kind}`} aria-hidden="true">{bank.mark}</span>{bank.name}<span className="ab5-muted">· {bank.count}</span></button>{bank.amounts.map((amount, index) => <div key={amount} className={index === 0 ? 'ab5-bank-primary' : 'ab5-bank-secondary'}>{amount}</div>)}</td>}<td><button type="button" className="ab5-account-link" onClick={() => open(`${bank.name}: ${row[0]} ·· ${row[1]}`)}>{row[0]} <span>··{row[1]}</span></button></td><td>{row[2]}</td><td>{row[3]}</td><td>{row[4]}</td></tr>))}</tbody></table></div><Detail title={detail} close={close} />
  </section>;
}
type Operation = { id: string; name: string; logo: string; color: string; bank: 'Альфа-Банк' | 'ВТБ'; account: string; inn: string; purpose: string; amount: number; date: string; status: 'На подпись' | 'Исполнен'; };
const sourceOperations: Operation[] = [
  { id: 'rosatom', name: 'ГК «Росатом»', logo: '◉', color: '#e9f0fb', bank: 'Альфа-Банк', account: '2718', inn: '', purpose: 'Оплата по договору №51/9-12 от 27.07.2025', amount: -120940300, date: '7.08.2025', status: 'На подпись' },
  { id: 'rosneft', name: 'ПАО «НК “Роснефть”»', logo: '♜', color: '#ffe500', bank: 'Альфа-Банк', account: '2718', inn: '', purpose: 'Платёж по договору №51275. Оплата за предоставленные услуги, НДС 20%', amount: -20500300, date: '7.08.2025', status: 'На подпись' },
  { id: 'invoice', name: 'ООО «Инвойс К»', logo: '≋', color: '#d1fa00', bank: 'ВТБ', account: '1215', inn: '', purpose: '', amount: -2800300, date: '6.08.2025', status: 'На подпись' },
];
// Эти две строки допроектированы для проверки интерактивных состояний и не выданы за данные ролика.
const demoOperations: Operation[] = [...sourceOperations,
  { id: 'receipt', name: 'ООО «Демо Поставка»', logo: 'Д', color: '#d8eee8', bank: 'Альфа-Банк', account: '2718', inn: '0000000000', purpose: 'Демонстрационное поступление: оплата поставки', amount: 1450000, date: '6.08.2025', status: 'Исполнен' },
  { id: 'refund', name: 'ООО «Демо Возврат»', logo: 'В', color: '#e7def6', bank: 'ВТБ', account: '1215', inn: '0000000001', purpose: 'Демонстрационный возврат аванса', amount: 120000, date: '5.08.2025', status: 'Исполнен' },
];
const money = (value: number) => `${value < 0 ? '−' : '+'}${Math.abs(value).toLocaleString('ru-RU', { minimumFractionDigits: 2, maximumFractionDigits: 2 })} ₽`;
export type OperationsFeedProps = DetailProps & { reference?: boolean; initialQuery?: string };
export function OperationsFeed({ reference = false, initialQuery = '', onOpen }: OperationsFeedProps) {
  const { open, detail, close } = useDetail(onOpen);
  const [query, setQuery] = useState(initialQuery);
  const [direction, setDirection] = useState<'all' | 'in' | 'out'>('all');
  const [bank, setBank] = useState('all');
  const [status, setStatus] = useState('all');
  const [month, setMonth] = useState(8);
  const [selected, setSelected] = useState<Set<string>>(new Set());
  const [expanded, setExpanded] = useState(false);
  const [minAmount, setMinAmount] = useState('');
  const [account, setAccount] = useState('all');
  const [counterparty, setCounterparty] = useState('all');
  const [interacted, setInteracted] = useState(Boolean(initialQuery));
  const operations = reference ? sourceOperations : demoOperations;
  const visible = useMemo(() => operations.filter(row => {
    const needle = query.trim().toLocaleLowerCase('ru-RU');
    return `${row.name} ${row.inn} ${row.account} ${row.purpose}`.toLocaleLowerCase('ru-RU').includes(needle)
      && (direction === 'all' || (direction === 'in' ? row.amount > 0 : row.amount < 0))
      && (bank === 'all' || row.bank === bank) && (status === 'all' || row.status === status)
      && (account === 'all' || row.account === account) && (counterparty === 'all' || row.id === counterparty)
      && (!minAmount || Math.abs(row.amount) >= Number(minAmount)) && month === 8;
  }), [operations, query, direction, bank, status, account, counterparty, minAmount, month]);
  const visibleSelected = visible.filter(row => selected.has(row.id)).length;
  const allSelected = visible.length > 0 && visibleSelected === visible.length;
  const updateSelection = (ids: string[], checked: boolean) => setSelected(previous => { const next = new Set(previous); ids.forEach(id => checked ? next.add(id) : next.delete(id)); return next; });
  const change = (action: () => void) => { setInteracted(true); action(); };
  const period = reference && !interacted ? 'Апрель' : ['Январь', 'Февраль', 'Март', 'Апрель', 'Май', 'Июнь', 'Июль', 'Август', 'Сентябрь', 'Октябрь', 'Ноябрь', 'Декабрь'][month - 1];
  const reset = () => change(() => { setQuery(''); setDirection('all'); setBank('all'); setStatus('all'); setAccount('all'); setCounterparty('all'); setMinAmount(''); setMonth(8); setSelected(new Set()); });
  return <section className="ab5-operations" data-testid="operations-feed"><h2>Лента операций</h2>
    <div className="ab5-operations-search"><div className="ab5-period"><ButtonDesktop aria-label="Предыдущий месяц" view="transparent" size={32} onClick={() => change(() => setMonth(m => Math.max(1, m - 1)))} disabled={month === 1}><ChevronLeftLine20Icon /></ButtonDesktop><span>{period}</span><ButtonDesktop aria-label="Следующий месяц" view="transparent" size={32} onClick={() => change(() => setMonth(m => Math.min(12, m + 1)))} disabled={month === 12}><ChevronRightLine20Icon /></ButtonDesktop><ButtonDesktop aria-label="Выбрать период" view="transparent" size={32} onClick={() => setExpanded(!expanded)}><CalendarLine20Icon /></ButtonDesktop></div><InputDesktop block size={40} value={query} aria-label="Поиск операций" placeholder="Контрагент, ИНН, назначение платежа или номер счёта" leftAddons={<MagnifierLine20Icon />} onChange={event => change(() => setQuery(event.target.value))} /></div>
    <div className="ab5-operation-filters"><ButtonDesktop size={32} view="secondary" aria-label="Дополнительные фильтры" aria-expanded={expanded} onClick={() => setExpanded(!expanded)}><SlidersHorizontalLine20Icon /></ButtonDesktop>
      <FilterSelect label="Банк" value={bank} onChange={value => change(() => setBank(value))} options={['Альфа-Банк', 'ВТБ']} />
      <TagDesktop size={32} view="filled" shape="rectangular" checked={direction === 'in'} onClick={() => change(() => setDirection(direction === 'in' ? 'all' : 'in'))}>Входящие</TagDesktop>
      <TagDesktop size={32} view="filled" shape="rectangular" checked={direction === 'out'} onClick={() => change(() => setDirection(direction === 'out' ? 'all' : 'out'))}>Исходящие</TagDesktop>
      <FilterSelect label="Счёт" value={account} onChange={value => change(() => setAccount(value))} options={['2718', '1215']} />
      <FilterSelect label="Контрагент" value={counterparty} onChange={value => change(() => setCounterparty(value))} options={operations.map(row => ({ value: row.id, label: row.name }))} />
      <FilterSelect label="Статус" value={status} onChange={value => change(() => setStatus(value))} options={['На подпись', 'Исполнен']} />
      <ButtonDesktop size={32} view="secondary" onClick={() => setExpanded(!expanded)}>Сумма</ButtonDesktop>
    </div>
    {expanded && <div className="ab5-extended-filters"><InputDesktop size={40} label="Сумма от, ₽" type="number" min="0" value={minAmount} onChange={event => change(() => setMinAmount(event.target.value))} /><label>Месяц<select aria-label="Месяц операций" value={month} onChange={event => change(() => setMonth(Number(event.target.value)))}>{['Январь', 'Февраль', 'Март', 'Апрель', 'Май', 'Июнь', 'Июль', 'Август', 'Сентябрь', 'Октябрь', 'Ноябрь', 'Декабрь'].map((name, i) => <option key={name} value={i + 1}>{name} 2025</option>)}</select></label><ButtonDesktop size={32} view="transparent" onClick={reset}>Сбросить фильтры</ButtonDesktop></div>}
    <div className="ab5-operations-meta"><span aria-live="polite">Всего <strong>{reference && !interacted ? 297 : visible.length}</strong>{selected.size > 0 && <span className="ab5-selected-count"> · Выбрано {selected.size}{selected.size !== visibleSelected ? ` (видимых ${visibleSelected})` : ''}</span>}</span><ButtonDesktop size={32} view="transparent" leftAddons={<SlidersHorizontalLine20Icon />} onClick={() => open('Настройка ленты операций')}>Настройка</ButtonDesktop></div>
    <div className="ab5-table-scroll ab5-operation-table-wrap"><table className="ab5-operation-table"><thead><tr><th className="ab5-check-cell"><Checkbox size={20} aria-label="Выбрать все видимые операции" checked={allSelected} indeterminate={visibleSelected > 0 && !allSelected} disabled={visible.length === 0} onChange={(_, payload) => updateSelection(visible.map(row => row.id), payload.checked)} /></th><th>Операция <span aria-hidden="true">≡</span></th><th>Банк <span aria-hidden="true">≡</span></th><th>Статус <span aria-hidden="true">≡</span></th><th>Сумма <span aria-hidden="true">≡</span></th><th>Дата <span aria-hidden="true">≡</span></th></tr></thead><tbody>{visible.map(row => <tr key={row.id} className={selected.has(row.id) ? 'ab5-row-selected' : ''}><td className="ab5-check-cell"><Checkbox size={20} aria-label={`Выбрать ${row.name}`} checked={selected.has(row.id)} onChange={(_, payload) => updateSelection([row.id], payload.checked)} /></td><td><button type="button" className="ab5-operation-name" onClick={() => open(row.name)}><span className="ab5-company-mark" style={{ background: row.color }}>{row.logo}</span><span>{row.name}<small>{row.bank === 'ВТБ' ? 'ПАО Банк «ВТБ»' : 'АО «АЛЬФА-БАНК»'} ·· {row.account}<br />От АО «Спешл Текнолоджис»</small></span></button><p className="ab5-operation-purpose">{row.purpose}</p></td><td><span className={`ab5-inline-bank ab5-inline-bank-${row.bank === 'ВТБ' ? 'vtb' : 'alfa'}`}>{row.bank === 'ВТБ' ? '≋' : 'А'}</span>{row.bank}</td><td><span className={`ab5-operation-status ${row.status === 'Исполнен' ? 'ab5-status-done' : ''}`}>{row.status}</span></td><td className={`ab5-operation-amount ${row.amount > 0 ? 'ab5-amount-in' : ''}`}>{money(row.amount)}</td><td>{row.date}</td></tr>)}</tbody></table>{visible.length === 0 && <div className="ab5-no-operations"><strong>Операции не найдены</strong><p>Попробуйте изменить запрос или сбросить фильтры.</p><ButtonDesktop size={32} view="secondary" onClick={reset}>Сбросить фильтры</ButtonDesktop></div>}</div><Detail title={detail} close={close} />
  </section>;
}
function FilterSelect({ label, value, onChange, options }: { label: string; value: string; onChange: (value: string) => void; options: (string | { value: string; label: string })[] }) {
  return <label className={`ab5-filter-select ${value !== 'all' ? 'ab5-filter-active' : ''}`}><span className="ab5-sr-only">{label}</span><select aria-label={label} value={value} onChange={event => onChange(event.target.value)}><option value="all">{label}</option>{options.map(option => typeof option === 'string' ? <option key={option} value={option}>{option}</option> : <option key={option.value} value={option.value}>{option.label}</option>)}</select><ChevronDownLine24Icon aria-hidden="true" /></label>;
}
