import {useState} from 'react';
import {Button} from '@alfalab/core-components/button';
import {api, type ConfirmedFact, type InsightView} from '../api';
import {newClientId} from './client-id';
import {useSession} from '../App';
import './insight-clarifications.css';

type Props = {
    view: InsightView;
    busy: boolean;
    facts: ConfirmedFact[];
    marked: boolean;
    onMark: () => void;
    onSave: (facts: ConfirmedFact[]) => void;
    onRegenerate: () => void;
};

export function InsightClarifications({view, busy, facts, marked, onMark, onSave, onRegenerate}: Props) {
    const {me} = useSession();
    const [editing, setEditing] = useState<string>();
    const [mode, setMode] = useState<'feedback'|'fact'>();
    const [subject, setSubject] = useState('');
    const [statement, setStatement] = useState('');
    const [comment, setComment] = useState('');
    const [topic, setTopic] = useState('');
    const [until, setUntil] = useState('');
    const [saving, setSaving] = useState(false);
    const [error, setError] = useState('');
    const [request, setRequest] = useState<{key: string; id: string}>();
    const applied = view.applied_context ?? [];
    const pending = facts.length !== applied.length || facts.some((fact, i) => fact.ref !== applied[i]?.ref);
    const previous = view.previous_impact;
    const effects = [...view.insight.risks, ...view.insight.opportunities];
    const earlier = previous?.filter(old => !effects.some(effect => effect.text === old.text)) ?? [];
    const revised = previous ? effects.filter(effect => !previous.some(old => old.text === effect.text)) : [];
    const topics = Object.entries(view.context_topics ?? {});
    const preferred = view.news.enrichment?.factors ?? [];
    topics.sort(([a, titleA],[b, titleB]) => Number(preferred.includes(b)) - Number(preferred.includes(a)) || titleA.localeCompare(titleB,'ru'));

    function open(next: 'feedback'|'fact', existing?: ConfirmedFact) {
        setError('');
        setMode(next);
        setEditing(existing?.ref);
        if (existing) {
            setSubject(existing.subject);
            setStatement(existing.statement);
            setTopic(existing.topic);
            setUntil(existing.valid_until);
        } else if (next === 'fact') {
            setSubject(''); setStatement(''); setTopic(''); setUntil('');
        }
    }
    async function submit(event: React.FormEvent) {
        event.preventDefault();
        if (saving) return;
        setSaving(true);
        setError('');
        try {
            if (mode === 'feedback') {
                await api.feedback(view.id,-1,'not_relevant',comment.trim());
                onMark();
            } else {
                const fact = {subject: subject.trim(), statement: statement.trim(), topic, valid_until: until, replaces: editing};
                const key = JSON.stringify(fact);
                const id = request?.key === key ? request.id : newClientId();
                setRequest({key,id});
                onSave(await api.saveClarification(view.id,{...fact,request_id:id}));
                setSubject(''); setStatement(''); setTopic(''); setUntil(''); setRequest(undefined);
            }
            setMode(undefined);
        } catch (failure) {
            setError(failure instanceof Error ? failure.message : 'Не удалось сохранить. Попробуйте ещё раз.');
        } finally { setSaving(false); }
    }
    return <section className="insight-clarifications" aria-label="Уточнения к разбору">
        <div className="clarification-actions">
            <Button view="secondary" size={32} disabled={saving || marked} onClick={()=>open('feedback')}>{marked?'Отмечено как нерелевантное':'Нерелевантно'}</Button>
            <Button view="secondary" size={32} disabled={saving} onClick={()=>open('fact')}>Уточнить факт</Button>
        </div>
        {mode && <form onSubmit={submit}>
            {mode === 'feedback' ? <label>Почему вывод не подходит? <small>Необязательно</small>
                <textarea value={comment} onChange={e=>setComment(e.target.value)} maxLength={2000}/>
            </label> : <>
                <label>К чему относится уточнение?
                    <input required disabled={!!editing} maxLength={160} placeholder="Например, ставка по оборотному кредиту" value={subject} onChange={e=>setSubject(e.target.value)}/>
                </label>
                <label>Что нужно учесть?
                    <textarea required maxLength={2000} placeholder="По этому договору ставка фиксирована до погашения" value={statement} onChange={e=>setStatement(e.target.value)}/>
                </label>
                <label>Где учитывать
                    <select disabled={!!editing} value={topic} onChange={e=>setTopic(e.target.value)}>
                        <option value="">Только в этом разборе</option>
                        {topics.map(([value,label])=><option key={value} value={value}>В этой компании · {label}</option>)}
                    </select>
                </label>
                <label>Действует до <small>Если известна дата</small><input type="date" value={until} onChange={e=>setUntil(e.target.value)}/></label>
            </>}
            <div className="clarification-actions">
                <Button view="primary" size={32} type="submit" loading={saving} disabled={mode==='fact' && (!subject.trim() || !statement.trim())}>
                    {mode==='feedback'?'Отправить отзыв':topic?'Подтвердить и сохранить для компании':'Сохранить для разбора'}
                </Button>
                <Button view="secondary" size={32} disabled={saving} onClick={()=>setMode(undefined)}>Отмена</Button>
            </div>
            {error && <p role="alert">{error}</p>}
        </form>}
        {facts.length>0 && <ul>{facts.map(fact=><li key={fact.ref}><strong>{fact.subject}</strong> — {fact.statement}
            <small>Подтверждено пользователем · {fact.confirmed_on} · {fact.topic ? view.context_topics?.[fact.topic] ?? fact.topic : 'Только этот разбор'}{fact.valid_until && ' · до '+fact.valid_until}</small>
            <button className="u5-text-button" disabled={saving} onClick={()=>open('fact',fact)}>Уточнить формулировку</button>
        </li>)}</ul>}
        {pending ? <div role="status"><p>Контекст изменился. Вы видите предыдущий разбор.</p>
            {me.mode==='live' ? <Button view="secondary" size={32} disabled={busy || saving} onClick={onRegenerate}>Пересобрать с уточнениями</Button>
                : <p>Для пересборки откройте режим живых источников.</p>}
        </div> : applied.length>0 && <p role="status">Уточнения переданы при подготовке этой версии.</p>}
        {previous && (earlier.length || revised.length ? <details open><summary>Что изменилось после уточнения</summary>
            {earlier.length>0 && <><strong>В предыдущем разборе</strong><ul>{earlier.map((claim,i)=><li key={i}>{claim.text}</li>)}</ul></>}
            {revised.length>0 && <><strong>В новом разборе</strong><ul>{revised.map((claim,i)=><li key={i}>{claim.text}</li>)}</ul></>}
            {effects.length===0 && <p>В новом разборе риски и возможности не подтверждены.</p>}
        </details> : <p>Формулировки рисков и возможностей сохранились.</p>)}
    </section>;
}
