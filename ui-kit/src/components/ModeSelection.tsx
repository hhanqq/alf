import {useId,type ReactNode} from 'react';
import {BookOpenCheckMIcon} from '@alfalab/icons-glyph/BookOpenCheckMIcon';
import {ArrowsCwMIcon} from '@alfalab/icons-glyph/ArrowsCwMIcon';
import './mode-selection.css';

export type WorkspaceMode='saved'|'live';
export const WORKSPACE_MODES=[
    {id:'saved',title:'Готовые данные',description:'Сохранённые новости и готовые разборы. Работают без моделей и сбора новых публикаций.',icon:BookOpenCheckMIcon},
    {id:'live',title:'Живой сбор',description:'Новые публикации из источников, поиск и разбор с AI. Нужны доступные модели и интернет.',icon:ArrowsCwMIcon},
] as const;
export function ModeOptions({value,onSelect,disabled=false}:{value?:WorkspaceMode;onSelect:(mode:WorkspaceMode)=>void;disabled?:boolean}) {
    return <div className='workspace-mode-options' role='group' aria-label='Режим работы'>{WORKSPACE_MODES.map(({id,title,description,icon:Icon})=><button type='button' key={id} className='workspace-mode-option' aria-pressed={value===id} disabled={disabled} onClick={()=>onSelect(id)}><Icon aria-hidden='true'/><span><strong>{title}</strong><small>{description}</small></span></button>)}</div>;
}
export function ModeSelection({value,onSelect,pending,error,onCancel,brand}:{value?:WorkspaceMode;onSelect:(mode:WorkspaceMode)=>void;pending?:boolean;error?:string|null;onCancel?:()=>void;brand:ReactNode}) {
    return <div className='workspace-mode-page'><header>{brand}</header><main aria-busy={pending}>
        <h1>Как открыть кабинет?</h1><p>Выберите готовые данные для показа или работу со свежими публикациями.</p>
        <ModeOptions value={value} onSelect={onSelect} disabled={pending}/>
        {pending&&<p role='status'>Переключаем режим…</p>}{error&&<p role='alert' className='workspace-mode-error'>{error}</p>}
        {onCancel&&<button className='workspace-mode-cancel' type='button' disabled={pending} onClick={onCancel}>Вернуться в кабинет</button>}
    </main></div>;
}
export function ModeSettings({value,onSelect,pending=false,disabled=false,error}:{value:WorkspaceMode;onSelect:(mode:WorkspaceMode)=>void;pending?:boolean;disabled?:boolean;error?:string|null}) {
    const heading = useId();
    const current = WORKSPACE_MODES.find(option=>option.id===value);
    return <section className='workspace-mode-settings' aria-labelledby={heading}>
        <header className='workspace-mode-settings-heading'>
            <h2 id={heading}>Режим новостной аналитики</h2>
            {current&&<span className='workspace-mode-status'><span aria-hidden='true' data-mode={current.id}/>{current.title}</span>}
        </header>
        <ModeOptions value={value} onSelect={mode=>{if (mode!==value) onSelect(mode);}} disabled={pending||disabled}/>
        {pending&&<p role='status'>Переключаем режим…</p>}
        {error&&<p role='alert' className='workspace-mode-error'>{error}</p>}
    </section>;
}
