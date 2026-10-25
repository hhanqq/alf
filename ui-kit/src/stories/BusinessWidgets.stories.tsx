import { useState, type ReactNode } from 'react';
import type { Meta, StoryObj } from '@storybook/react-vite';
import { ButtonDesktop } from '@alfalab/core-components/button/desktop';
import { ActivityChart, CoverageGauge, RollingNumber, type ActivityDay } from '../components/business-widgets';

const meta = {
  title: 'Альфа-Бизнес 5.0/Бизнес-виджеты и движение',
  tags: ['autodocs'],
  decorators: [(Story) => <div className="ab5-theme" style={{ maxWidth: 640, padding: 20, background: '#f1f4f5' }}><Story /></div>],
  parameters: {
    docs: { description: { component: 'Механика дополнительного видео от 25.10.2026: пары столбцов растут от основания за 150–250 мс; старты соседних пар разделены примерно 1 с. Дуга меняется за 200–400 мс. Программная кривая неизвестна: ease-out — выбранное приближение. В рабочих компонентах данные приходят через props, анимация не рассчитывает бизнес-показатели. Покрытие — готовые разборы/события, не финансовый риск и не достоверность. Все числа в этих stories — демонстрационные fixtures. prefers-reduced-motion отключает движение.' } },
  },
} satisfies Meta;
export default meta;
type Story = StoryObj<typeof meta>;
const days: ActivityDay[] = [
  { date:'2026-10-19',label:'19 окт',events:12,ready:8 },
  { date:'2026-10-20',label:'20 окт',events:9,ready:5 },
  { date:'2026-10-21',label:'21 окт',events:0,ready:0 },
  { date:'2026-10-22',label:'22 окт',events:15,ready:11 },
  { date:'2026-10-23',label:'23 окт',events:18,ready:10 },
  { date:'2026-10-24',label:'24 окт',events:14,ready:9 },
  { date:'2026-10-25',label:'25 окт',events:11,ready:7 },
];
function Replay({ children }: { children: (key: number) => ReactNode }) {
  const [key, setKey] = useState(0);
  return <><div style={{ marginBottom: 16 }}><ButtonDesktop size={32} view="secondary" onClick={() => setKey(value => value + 1)}>Повторить анимацию</ButtonDesktop></div>{children(key)}</>;
}
export const CoverageEmpty: Story = { name:'Покрытие · нет событий', render: () => <CoverageGauge ready={0} total={0} /> };
export const CoverageFull: Story = { name:'Покрытие · всё готово', render: () => <Replay>{key => <CoverageGauge ready={24} total={24} saved={4} replayKey={key} />}</Replay> };
export const CoveragePartial: Story = { name:'Покрытие · часть разобрана', render: () => <Replay>{key => <CoverageGauge ready={16} total={24} saved={4} replayKey={key} />}</Replay> };
export const CoverageUpdates: Story = {
  name:'Покрытие · обновление реального значения',
  render: function Demo() { const [ready,setReady]=useState(5); return <><ButtonDesktop size={32} view="secondary" onClick={()=>setReady(value=>value===12?5:value+1)}>Получить следующий разбор (демо)</ButtonDesktop><div style={{marginTop:16}}><CoverageGauge ready={ready} total={12} saved={2}/></div></>; },
  parameters:{docs:{description:{story:'Дуга переходит от прежнего отношения к новому за 320 мс. Число использует декоративные вертикальные разряды около 1,65 с, screenreader сразу получает конечное число. Изменение props не обнуляет исходные данные.'}}},
};
export const ActivityReference: Story = {
  name:'Столбцы · 3 пары с темпом референса',
  render:()=> <Replay>{key => <ActivityChart title="Три периода · демонстрация" days={[{date:'1',label:'Период 1',events:30,ready:15},{date:'2',label:'Период 2',events:40,ready:25},{date:'3',label:'Период 3',events:50,ready:32}]} staggerMs={975} replayKey={key}/>}</Replay>,
  parameters:{docs:{description:{story:'00:00,50–0,70 первая пара; 00:01,45–1,65 вторая; 00:02,45–2,65 третья. Рост 220 мс, задержка 975 мс — приближение к измеренному. В отличие от демонстрационного ролика конечные значения остаются на месте: автоматического сброса и loop нет. Кнопка запускает явный replay.'}}},
};
export const ActivityWeek: Story = { name:'Столбцы · рабочие 7 дней', render:()=> <Replay>{key=><ActivityChart days={days} replayKey={key}/>}</Replay>, parameters:{docs:{description:{story:'Адаптация для рабочей ленты: 220 мс на пару, 90 мс между парами. Нулевая дата не получает декоративный ненулевой столбец. Красная серия «С разбором» является частью зелёной, не отдельным объёмом.'}}} };
export const ActivityUpdates: Story = {
  name:'Столбцы · обновление без обнуления',
  render: function Demo() { const [updated,setUpdated]=useState(false);return <><ButtonDesktop size={32} view="secondary" onClick={()=>setUpdated(value=>!value)}>Обновить подборку (демо)</ButtonDesktop><div style={{marginTop:16}}><ActivityChart days={days.map((day,index)=>updated&&index===6?{...day,events:16,ready:12}:day)} /></div></>; },
};
export const ActivityEmpty: Story = { name:'Столбцы · нет данных',render:()=> <ActivityChart days={[]}/> };
export const RollingNumbers: Story = {
  name:'Число · вертикальные разряды',
  render: function Demo() { const [value,setValue]=useState(246147);return <Replay>{key=><><div style={{fontSize:48,fontWeight:700,background:'#fff',padding:24,borderRadius:16,marginBottom:16}}><RollingNumber value={value} replayKey={key} label="События" /></div><ButtonDesktop size={32} view="secondary" onClick={()=>setValue(number=>number===246147?312058:246147)}>Изменить число</ButtonDesktop></>}</Replay>; },
  parameters:{docs:{description:{story:'Декоративные разряды aria-hidden; единственное доступное скринридеру значение — фактическое число props. Цикл 1650 мс, последовательное завершение цифр. Промежуточные рисунки цифр не используются в расчётах, aria-label, tooltip или данных приложения.'}}},
};
export const BelowViewport: Story = { name:'Начало движения · при появлении',render:()=> <div><p style={{marginBottom:'100vh'}}>Прокрутите вниз: график начинает движение только при появлении.</p><ActivityChart days={days}/></div> };
