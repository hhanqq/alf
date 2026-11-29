import {forwardRef, useEffect, useImperativeHandle, useId, useRef, useState} from 'react';
import {Button} from '@alfalab/core-components/button';
import {api, type ConfirmedFact, type InsightView} from '../api';
import {newClientId} from './client-id';
import {useSession} from '../App';
import type {ClarifyGap} from './ClarifiableText';
import {clarificationGaps, type ClarificationGap} from './clarification-gaps';
import type {InsightCheck} from './InsightDecision';
import './insight-clarifications.css';

type Props = {
    view: InsightView;
    busy: boolean;
    checks: InsightCheck[];
    facts: ConfirmedFact[];
    marked: boolean;
    onMark: () => void;
    onSave: (facts: ConfirmedFact[]) => void;
    onRegenerate: () => void;
};

type ClarificationChoice = InsightCheck & {subject: string; gap?: ClarificationGap};

function clarificationChoices(checks: InsightCheck[]): ClarificationChoice[] {
    const byText = checks.map(check => {
        const matches = check.kind === 'context' ? clarificationGaps(check.text) : [];
        return {...check, gap: matches.length === 1 ? matches[0].gap : undefined};
    });
    const subjects = new Set<string>();
    return byText.map(check => {
        const sameTopic = check.gap && byText.filter(other => other.gap?.subject === check.gap?.subject).length > 1;
        const base = check.gap && !sameTopic ? check.gap.subject : check.text;
        const chars = Array.from(base);
        const label = chars.length > 160 ? chars.slice(0, 159).join('').replace(/\s+\S*$/u, '') + '…' : base;
        let subject = label;
        for (let index = 2; subjects.has(subject.toLocaleLowerCase('ru')); index++) {
            const suffix = ` (${index})`;
            subject = Array.from(label).slice(0, 160 - suffix.length).join('') + suffix;
        }
        subjects.add(subject.toLocaleLowerCase('ru'));
        return {...check, subject};
    });
}

function ClarificationChoiceText({choice}: {choice: ClarificationChoice}) {
    const title = choice.gap?.subject ?? choice.title;
    return <>
        {title && <strong>{title}</strong>}
        {choice.text && (title ? <span>{choice.text}</span> : choice.text)}
        {!title && !choice.text && <strong>{choice.subject}</strong>}
    </>;
}

export type InsightClarificationsHandle = {openGap: ClarifyGap};

export const InsightClarifications = forwardRef<InsightClarificationsHandle, Props>(function InsightClarifications(
    {view, busy, checks, facts, marked, onMark, onSave, onRegenerate}, ref
) {
    const {me} = useSession();
    const [editing, setEditing] = useState<string>();
    const [mode, setMode] = useState<'feedback'|'fact'>();
    const [choice, setChoice] = useState<ClarificationChoice>();
    const [choosing, setChoosing] = useState(false);
    const [statement, setStatement] = useState('');
    const [comment, setComment] = useState('');
    const [topic, setTopic] = useState('');
    const [until, setUntil] = useState('');
    const [saving, setSaving] = useState(false);
    const [error, setError] = useState('');
    const [request, setRequest] = useState<{key: string; id: string}>();
    const choices = clarificationChoices(checks);
    const trigger = useRef<HTMLButtonElement>();
    const form = useRef<HTMLFormElement>(null);
    const choiceHeading = useRef<HTMLHeadingElement>(null);
    const statementField = useRef<HTMLTextAreaElement>(null);
    const headingId = useId();
    useEffect(() => {
        if (mode !== 'fact') return;
        if (choosing) {
            choiceHeading.current?.focus();
        } else if (choice) {
            statementField.current?.focus({preventScroll:true});
            statementField.current?.scrollIntoView({block:'nearest'});
        }
    }, [choice, choosing, mode]);
    useImperativeHandle(ref, () => ({
        openGap(gap, button) {
            if (saving) return;
            const candidates = choices.filter(item => item.gap?.subject === gap.subject);
            trigger.current = button;
            open('fact', candidates.length === 1 ? candidates[0] :
                {text: '', kind: 'context', subject: gap.subject, gap});
            form.current?.scrollIntoView({block:'center'});
        },
    }));

    const applied = view.applied_context ?? [];
    const pending = facts.length !== applied.length || facts.some((fact, i) => fact.ref !== applied[i]?.ref);
    const previous = view.previous_impact;
    const effects = [...view.insight.risks, ...view.insight.opportunities];
    const earlier = previous?.filter(old => !effects.some(effect => effect.text === old.text)) ?? [];
    const revised = previous ? effects.filter(effect => !previous.some(old => old.text === effect.text)) : [];
    const topics = Object.entries(view.context_topics ?? {});
    const preferred = view.news.enrichment?.factors ?? [];
    topics.sort(([a, titleA],[b, titleB]) => Number(preferred.includes(b)) - Number(preferred.includes(a)) || titleA.localeCompare(titleB,'ru'));

    function open(next: 'feedback'|'fact', selected?: ClarificationChoice, existing?: ConfirmedFact) {
        setError('');
        setMode(next);
        if (next === 'fact') {
            setChoosing(!selected);
            select(selected, existing);
        }
    }
    function select(selected?: ClarificationChoice, existing?: ConfirmedFact) {
        const saved = existing ?? (selected && facts.find(fact => !fact.topic &&
            fact.subject.toLocaleLowerCase('ru') === selected.subject.toLocaleLowerCase('ru')));
        setEditing(saved?.ref);
        setChoice(selected);
        setStatement(saved?.statement ?? '');
        setTopic(saved?.topic ?? '');
        setUntil(saved?.valid_until ?? '');
    }
    function choose(selected: ClarificationChoice) {
        if (selected.subject !== choice?.subject) select(selected);
        setError('');
        setChoosing(false);
    }
    function close() {
        setMode(undefined);
        if (trigger.current?.isConnected) trigger.current.focus();
    }

    async function submit(event: React.FormEvent) {
        event.preventDefault();
        if (!mode || saving || (mode === 'fact' && (choosing || !choice || !statement.trim()))) return;
        setSaving(true);
        setError('');
        try {
            if (mode === 'feedback') {
                await api.feedback(view.id,-1,'not_relevant',comment.trim());
                onMark();
            } else if (choice) {
                const fact = {subject: choice.subject, statement: statement.trim(), topic, valid_until: until, replaces: editing};
                const key = JSON.stringify(fact);
                const id = request?.key === key ? request.id : newClientId();
                setRequest({key,id});
                onSave(await api.saveClarification(view.id,{...fact,request_id:id}));
                select(); setRequest(undefined);
            }
            close();
        } catch (failure) {
            setError(failure instanceof Error ? failure.message : 'Не удалось сохранить. Попробуйте ещё раз.');
        } finally { setSaving(false); }
    }
    return <section className="insight-clarifications" aria-label="Уточнения к разбору">
        <div className="clarification-actions">
            <Button view="secondary" size={32} disabled={saving || marked} onClick={(event: React.MouseEvent<HTMLButtonElement>)=>{trigger.current=event.currentTarget; open('feedback');}}>{marked?'Отмечено как нерелевантное':'Нерелевантно'}</Button>
            <Button view="secondary" size={32} disabled={saving} onClick={(event: React.MouseEvent<HTMLButtonElement>)=>{trigger.current=event.currentTarget; open('fact');}}>Уточнить факт</Button>
        </div>
        {mode && <form ref={form} onSubmit={submit}>
            {mode === 'feedback' ? <label>Почему вывод не подходит?
                <textarea value={comment} onChange={e=>setComment(e.target.value)} maxLength={2000}/>
            </label> : <div className="clarification-fact">
                <section className="clarification-subject" aria-labelledby={headingId}>
                    <h4 id={headingId} ref={choiceHeading} tabIndex={-1}>К чему относится уточнение?</h4>
                    {choosing ? (choices.length ? ([
                        ['context', 'Данные компании'],
                        ['source', 'Материалы и источники'],
                    ] as const).map(([kind, label]) => {
                        const options = choices.filter(item => item.kind === kind);
                        return options.length > 0 && <div className="clarification-choice-group" key={kind}>
                            <h5>{label}</h5>
                            {options.map(item => <button className="clarification-choice" type="button" key={item.text}
                                aria-pressed={choice?.subject === item.subject} onClick={()=>choose(item)}>
                                <ClarificationChoiceText choice={item} />
                            </button>)}
                        </div>;
                    }) : <p className="clarification-empty">В этом разборе нет пунктов для уточнения.</p>) : choice &&
                        <div className="clarification-selection">
                            <div><ClarificationChoiceText choice={choice} /></div>
                            {choices.length > 0 && <button type="button" className="u5-text-button" disabled={saving} onClick={()=>setChoosing(true)}>Сменить пункт</button>}
                        </div>}
                </section>
                {!choosing && choice && <>
                    <label className="clarification-answer">Что нужно учесть?
                        <textarea ref={statementField} required maxLength={2000} disabled={saving}
                            placeholder={choice.gap?.placeholder ?? (choice.kind === 'source' ? 'Укажите источник или опишите, что в нём важно' : 'Напишите, что известно по этому пункту')}
                            value={statement} onChange={e=>setStatement(e.target.value)}/>
                    </label>
                    <div className="clarification-settings">
                        <label>Где учитывать
                            <select disabled={saving || !!editing || choice.kind === 'source'} value={topic} onChange={e=>setTopic(e.target.value)}>
                                <option value="">Только в этом разборе</option>
                                {topics.map(([value,label])=><option key={value} value={value}>В этой компании · {label}</option>)}
                            </select>
                        </label>
                        <label>Действует до <span className="sr-only">, если известна дата</span>
                            <input type="date" disabled={saving} value={until} onChange={e=>setUntil(e.target.value)}/>
                        </label>
                    </div>
                </>}
            </div>}
            <div className="clarification-actions">
                {(mode === 'feedback' || !choosing && choice) && <Button view="primary" size={32} type="submit" loading={saving}
                    disabled={mode === 'fact' && !statement.trim()}>
                    {mode==='feedback'?'Отправить отзыв':topic?'Сохранить для компании':'Сохранить для разбора'}
                </Button>}
                <Button view="secondary" size={32} disabled={saving} onClick={close}>Отмена</Button>
            </div>
            {error && <p role="alert">{error}</p>}
        </form>}
        {facts.length>0 && <ul>{facts.map(fact=><li key={fact.ref}><strong>{fact.subject}</strong> — {fact.statement}
            <small>Подтверждено пользователем · {fact.confirmed_on} · {fact.topic ? view.context_topics?.[fact.topic] ?? fact.topic : 'Только этот разбор'}{fact.valid_until && ' · до '+fact.valid_until}</small>
            <button className="u5-text-button" disabled={saving} onClick={event=>{
                trigger.current=event.currentTarget;
                open('fact', choices.find(choice=>choice.subject === fact.subject) ?? {subject:fact.subject, text:'', kind:'context'}, fact);
            }}>Уточнить формулировку</button>
        </li>)}</ul>}
        {pending ? <div role="status"><p>Контекст изменился. Вы видите предыдущий разбор.</p>
            <Button view="secondary" size={32} disabled={busy || saving} onClick={onRegenerate}>Пересобрать с уточнениями</Button>
        </div> : applied.length>0 && <p role="status">Уточнения переданы при подготовке этой версии.</p>}
        {previous && (earlier.length || revised.length ? <details open><summary>Что изменилось после уточнения</summary>
            {earlier.length>0 && <><strong>В предыдущем разборе</strong><ul>{earlier.map((claim,i)=><li key={i}>{claim.text}</li>)}</ul></>}
            {revised.length>0 && <><strong>В новом разборе</strong><ul>{revised.map((claim,i)=><li key={i}>{claim.text}</li>)}</ul></>}
            {effects.length===0 && <p>В новом разборе риски и возможности не подтверждены.</p>}
        </details> : <p>Формулировки рисков и возможностей сохранились.</p>)}
    </section>;
});
