import {useId, useRef, useState} from 'react';
import {Button} from '@alfalab/core-components/button';
import {IconButton} from '@alfalab/core-components/icon-button';
import {SettingsLineMIcon} from '@alfalab/icons-glyph/SettingsLineMIcon';
import {SelectField} from './SelectField';
import {OVERVIEW_FOCUS, OVERVIEW_PERIODS, type OverviewPreferences, type OverviewPreset} from './overview-period';
import './overview-controls.css';

type Props = {
    title: string;
    period: OverviewPreset;
    preferences: OverviewPreferences;
    loading: boolean;
    onPeriodChange: (period: OverviewPreset) => void;
    onSavePreferences: (preferences: OverviewPreferences) => void;
};

export function OverviewControls({title, period, preferences, loading, onPeriodChange, onSavePreferences}: Props) {
    const dialog = useRef<HTMLDialogElement>(null);
    const trigger = useRef<HTMLButtonElement>(null);
    const titleId = useId();
    const [draft, setDraft] = useState(preferences);
    function openSettings() {
        setDraft(preferences);
        dialog.current?.showModal();
    }

    return <>
        <div className='overview-controls'>
            <SelectField className='overview-period-field' surface='white' aria-label='Период сводки' value={period}
                onChange={event=>onPeriodChange(event.target.value as OverviewPreset)}>
                {Object.entries(OVERVIEW_PERIODS).map(([value,label])=>
                    <option key={value} value={value}>{value==='auto' && period==='auto' ? title : label}</option>)}
            </SelectField>
            <IconButton ref={trigger} icon={SettingsLineMIcon} view='secondary' size={40} className='overview-settings-trigger'
                aria-label='Настройки сводки' aria-haspopup='dialog' onClick={openSettings}/>
        </div>
        {loading && <p className='overview-period-status' role='status'>Обновляем подборку событий…</p>}
        <dialog ref={dialog} className='overview-settings' aria-labelledby={titleId} onClose={()=>trigger.current?.focus()}>
            <form onSubmit={event=>{
                event.preventDefault();
                dialog.current?.close();
                onSavePreferences(draft);
            }}>
                <h2 id={titleId}>Настройки сводки</h2>
                <label>Период по умолчанию
                    <SelectField value={draft.period} onChange={event=>setDraft({...draft,period:event.target.value as OverviewPreset})}>
                        {Object.entries(OVERVIEW_PERIODS).map(([value,label])=><option key={value} value={value}>{label}</option>)}
                    </SelectField>
                </label>
                <label>Что показывать в первую очередь
                    <SelectField value={draft.focus} onChange={event=>setDraft({...draft,focus:event.target.value as OverviewPreferences['focus']})}>
                        {Object.entries(OVERVIEW_FOCUS).map(([value,label])=><option key={value} value={value}>{label}</option>)}
                    </SelectField>
                </label>
                <p className='overview-settings-note'>За день — последние 24 часа. Утро 06:00–12:00, вечер 18:00–22:00, ночь 22:00–06:00 по времени устройства.</p>
                <div className='overview-settings-actions'>
                    <Button type='submit' view='primary' size={40}>Сохранить</Button>
                    <Button type='button' view='secondary' size={40} onClick={()=>dialog.current?.close()}>Отмена</Button>
                </div>
            </form>
        </dialog>
    </>;
}
