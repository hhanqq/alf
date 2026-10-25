import { useState } from 'react';
import type { Meta, StoryObj } from '@storybook/react-vite';
import { SelectField } from '../components/SelectField';
const meta={title:'Проектные компоненты/Поля фильтров',parameters:{layout:'padded',docs:{description:{component:'Общий SelectField для календаря, новостей, группировки и напоминаний. Нативная клавиатура и системный список, Core-chevron в16px, фиксированные высоты32/40px (44px на touch), отступы12/38px. Длинное значение обрезается внутри поля; полное название доступно в списке и title. Ширину задаёт родительская сетка, выбор не растягивает контейнер.'}}}} satisfies Meta;
export default meta;type Story=StoryObj<typeof meta>;
function Example({long=false}:{long?:boolean}) {
    const [value,setValue]=useState(long?'trade':'all');
    return <div style={{width:280,maxWidth:'100%'}}><SelectField aria-label='Тема события' value={value} onChange={event=>setValue(event.target.value)}><option value='all'>Все темы</option><option value='rates'>Ставки и кредиты</option><option value='trade'>Внешняя торговля и санкционные ограничения для бизнеса</option></SelectField></div>;
}
export const Topic:Story={name:'Тема · обычное значение',render:()=> <Example/>};
export const LongValue:Story={name:'Тема · длинное значение',render:()=> <Example long/>};
