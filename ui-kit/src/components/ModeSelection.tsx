import type {ReactNode} from 'react';
import {BookOpenCheckMIcon} from '@alfalab/icons-glyph/BookOpenCheckMIcon';
import {ArrowsCwMIcon} from '@alfalab/icons-glyph/ArrowsCwMIcon';
import './mode-selection.css';

export type WorkspaceMode='saved'|'live';
export const WORKSPACE_MODES=[
    {id:'saved',title:'Готовые данные',description:'Сохранённые новости и готовые разборы. Работают без моделей и сбора новых публикаций.',icon:BookOpenCheckMIcon},
    {id:'live',title:'Живой сбор',description:'Новые публикации из источников, поиск и разбор с AI. Нужны доступные модели и интернет.',icon:ArrowsCwMIcon},
] as const;
export function ModeOptions({value,onSelect,disabled=false}:{value?:WorkspaceMode;onSelect:(mode:WorkspaceMode)=>void;disabled?:boolean}) {
    return <div className='workspace-mode-options' aria-label='Режим работы'>{WORKSPACE_MODES.map(({id,title,description,icon:Icon})=><button type='button' key={id} className='workspace-mode-option' aria-pressed={value===id} disabled={disabled} onClick={()=>onSelect(id)}><Icon aria-hidden='true'/><span><strong>{title}</strong><small>{description}</small></span></button>)}</div>;
}
export function ModeSelection({value,onSelect,pending,error,onCancel,brand}:{value?:WorkspaceMode;onSelect:(mode:WorkspaceMode)=>void;pending?:boolean;error?:string|null;onCancel?:()=>void;brand:ReactNode}) {
    return <div className='workspace-mode-page'><header>{brand}</header><main aria-busy={pending}>
        <h1>Как открыть кабинет?</h1><p>Выберите готовые данные для показа или работу со свежими публикациями.</p>
        <ModeOptions value={value} onSelect={onSelect} disabled={pending}/>
        {pending&&<p role='status'>Переключаем режим…</p>}{error&&<p role='alert' className='workspace-mode-error'>{error}</p>}
        {onCancel&&<button className='workspace-mode-cancel' type='button' disabled={pending} onClick={onCancel}>Вернуться в кабинет</button>}
    </main></div>;
}
export function ModeControl({mode,onClick,disabled=false}:{mode:WorkspaceMode;onClick:()=>void;disabled?:boolean}) {
    return <button className='workspace-mode-control' type='button' onClick={onClick} disabled={disabled} aria-label={`Режим: ${mode==='saved'?'Готовые данные':'Живой сбор'}. Сменить режим`}><span aria-hidden='true' data-mode={mode}/>{mode==='saved'?'Готовые данные':'Живой сбор'}</button>;
}
