import { useId, useState } from 'react';
import { ButtonDesktop } from '@alfalab/core-components/button/desktop';
import { UniversalDateInputDesktop } from '@alfalab/core-components/universal-date-input/desktop';
import { Textarea } from '@alfalab/core-components/textarea';
import { SelectDesktop } from '@alfalab/core-components/select/desktop';
import { CloseIcon, ChevronRight, ArrowUpIcon, DocumentIcon, EyeIcon } from '../icons';
import { DetailDialog, IconButton } from '../components/primitives';
import { dateLabel, evidenceLabels, importanceLabels, kindLabels, type ChatMessage, type Company, type Insight, type Source, type ViewState } from './model';
import './project.css';

export function InsightCard({ insight, saved = false, compact = false, onOpen, onSave }: { insight: Insight; saved?: boolean; compact?: boolean; onOpen?: (id: string) => void; onSave?: (id: string) => void }) {
  return <article className={`ds-insight-card ${compact ? 'ds-insight-card--compact' : ''}`} data-insight-id={insight.id}>
    <div className="ds-insight-meta"><span className={`ds-type ds-type--${insight.kind}`}>{kindLabels[insight.kind]}</span><span className="ds-importance" data-importance={insight.importance}>{importanceLabels[insight.importance]}</span>{insight.freshness === 'updated' && <span className="ds-updated">Обновлено</span>}</div>
    <h3><button onClick={() => onOpen?.(insight.id)}>{insight.title}</button></h3>
    {!compact && <><p className="ds-insight-summary">{insight.summary}</p><div className="ds-relevance"><strong>Почему это касается компании</strong><p>{insight.relevance}</p></div></>}
    {insight.deadline && <p className="ds-deadline">{insight.deadline.origin === 'source' || insight.deadline.origin === 'internal-plan' ? 'Проверить до' : 'Предлагаемый срок проверки:'} {dateLabel(insight.deadline.date)} <span title={insight.deadline.reason}>· основание в разборе</span></p>}
    {insight.applicability?.status === 'not-relevant' && <p className="ds-applicability">Влияние пересмотрено: {insight.applicability.reason}</p>}
    <footer><span>{dateLabel(insight.publishedAt)} · {insight.sources.length} {insight.sources.length === 1 ? 'источник' : 'источника'}</span><div>{onSave && <button aria-label={saved ? 'Убрать из сохранённого' : 'Сохранить инсайт'} aria-pressed={saved} onClick={() => onSave(insight.id)}>{saved ? 'Сохранено' : 'Сохранить'}</button>}<button className="ds-detail-link" onClick={() => onOpen?.(insight.id)} aria-label={`Разобрать: ${insight.title}`}>Разобрать<ChevronRight /></button></div></footer>
  </article>;
}

export function InsightSummary({ insights, onOpen }: { insights: Insight[]; onOpen?: (id:string) => void }) {
  const titleId = useId();
  const priority = [...insights].sort((a,b) => ({high:0,medium:1,low:2}[a.importance]-{high:0,medium:1,low:2}[b.importance]));
  return <section className="ds-summary" aria-labelledby={titleId}><div className="ds-section-title"><h2 id={titleId}>Главное для компании</h2><span>По доступным материалам</span></div><div className="ds-summary-content">{priority.length ? priority.slice(0,3).map(item => <button className="ds-summary-row" key={item.id} onClick={() => onOpen?.(item.id)}><span className={`ds-type ds-type--${item.kind}`}>{kindLabels[item.kind]}</span><span>{item.title}</span><ChevronRight /></button>) : <p>За выбранный период значимых изменений не найдено.</p>}</div></section>;
}

export function SourceEvidence({ source, initiallyExpanded = false }: { source: Source; initiallyExpanded?: boolean }) {
  return <details className="ds-source" id={`source-${source.id}`} open={initiallyExpanded || undefined}><summary><span className="ds-source-icon"><DocumentIcon /></span><span><strong>{source.publisher}</strong><span>{source.title}</span></span><time dateTime={source.publishedAt}>{dateLabel(source.publishedAt)}</time><ChevronRight /></summary><div className="ds-source-details"><dl><div><dt>Тип материала</dt><dd>{{primary:'Первичный документ',bank:'Материал банка',media:'Публикация СМИ'}[source.kind]}</dd></div><div><dt>Что подтверждает</dt><dd>{source.supports}</dd></div><div><dt>Авторитетность в этой теме</dt><dd><strong>{source.authority.status === 'assessed' ? source.authority.label : 'Оценка ещё не завершена'}.</strong> {source.authority.reason}</dd></div><div><dt>Контекст оценки</dt><dd>{source.authority.topic??'Тема оценки не уточнена'} · {source.authority.assessedAt?`проверено ${dateLabel(source.authority.assessedAt)}`:'дата оценки не указана'}</dd></div><div><dt>Доступность текста</dt><dd>{source.availability === 'available' ? 'Текст доступен для проверки' : 'Текст недоступен. Поддержка утверждения не подтверждена.'}</dd></div></dl>{source.url ? <a href={source.url} target="_blank" rel="noreferrer">Открыть источник ↗</a> : <span className="ds-caption">Демонстрационный источник для проверки UI</span>}</div></details>;
}

export function ImpactChain({ steps }: { steps: Insight['chain'] }) {
  return <section className="ds-impact"><h2>Как событие связано с бизнесом</h2><ol>{steps.map((step,i) => <li key={step.title}><span className="ds-step-number">{i+1}</span><div><strong>{step.title}</strong><p>{step.description}</p><span className="ds-origin">{step.origin === 'event' ? 'Внешнее событие' : step.origin === 'company' ? 'Контекст компании' : 'Вывод модели'}</span></div></li>)}</ol></section>;
}
export function AdvicePanel({ advice, onDiscuss }: { advice: Insight['advice']; onDiscuss?: () => void }) {
  return <section className="ds-advice"><h2>Что можно сделать</h2><h3>{advice.title}</h3><p>{advice.reason}</p><div><span>{advice.horizon}</span><ButtonDesktop view="secondary" size={40} onClick={onDiscuss}>Уточнить условия</ButtonDesktop></div></section>;
}
export function ReviewPrompt({ unknowns, importance }: { unknowns: string[]; importance?: Insight['importance'] }) {
  return <section className="ds-review-prompt"><div className="ds-section-title"><h2>Стоит проверить</h2>{importance && <span>{importanceLabels[importance]}</span>}</div><p>Эти сведения помогут оценить применимость и возможное влияние.</p><ul>{unknowns.map(text => <li key={text}>{text}</li>)}</ul></section>;
}
export function BankView({ value }: { value: NonNullable<Insight['bankView']> }) {
  return <section className="ds-bank-view"><div className="ds-section-title"><h2>Оценка Альфа-Банка</h2><span>На {dateLabel(value.asOf)}</span></div><p>{value.text}</p><p className="ds-caption">{value.document}</p><details><summary>Условия и актуальность</summary><p>{value.condition}</p></details></section>;
}
export function EvidenceNotice({ status, freshness = 'current' }: { status: Insight['evidence']; freshness?: Insight['freshness'] }) {
  return <div className={`ds-evidence-notice ds-evidence-notice--${status}`}><strong>{evidenceLabels[status]}</strong><span>{status === 'conflicting' ? 'Сравните версии и даты. Единый вывод пока не установлен.' : status === 'unavailable' ? 'Само наличие ссылки не подтверждает содержание.' : status === 'partial' ? 'Событие обосновано; условия и масштаб влияния на компанию требуют проверки.' : 'Связь с компанией и вывод модели показаны отдельно от источника.'}</span>{freshness === 'superseded' && <p>Есть более новая версия. Перед решением откройте обновлённые основания.</p>}</div>;
}
export function FeedbackControl({ onFeedback }: { onFeedback?: (value: string, reason?: string) => void }) {
  const [value,setValue] = useState(''); const [reason,setReason] = useState('');
  return <section className="ds-feedback" aria-label="Обратная связь"><div><span>{value ? `Вы выбрали: ${value==='useful'?'полезно':'не совсем полезно'}` : 'Этот разбор был полезен?'}</span>{!value && <><button onClick={() => { setValue('useful'); onFeedback?.('useful'); }}>Да</button><button onClick={() => { setValue('not-useful'); onFeedback?.('not-useful'); }}>Не совсем</button></>}</div>{value === 'not-useful' && <div className="ds-feedback-reasons"><label>Что можно улучшить? <span>Необязательно</span><select value={reason} onChange={e => { setReason(e.target.value); onFeedback?.(value,e.target.value); }}><option value="">Выберите причину</option><option>Не относится к компании</option><option>Недостаточно оснований</option><option>Уже знаю об этом</option><option>Непонятно возможное влияние</option></select></label></div>}</section>;
}
export function InsightState({ state, onRetry }: { state: Exclude<ViewState,'ready'>; onRetry?: () => void }) {
  const labels = {loading:['Собираем сводку','Сопоставляем события с выбранной компанией.'],empty:['Пока нет значимых изменений','Попробуйте другой период. Сохранённые разборы остаются доступны.'],error:['Не удалось обновить сводку','Обновление не завершено. Повторите попытку.'],partial:['Часть источников недоступна','Показываем доступные материалы. Полнота этой сводки ограничена.'],'no-access':['Компания недоступна','Выберите компанию, к которой у вас есть доступ.']};
  return <section className={`ds-state ds-state--${state}`} role={state === 'error' ? 'alert' : 'status'} aria-live="polite"><h2>{labels[state][0]}</h2><p>{labels[state][1]}</p>{state === 'loading' && <div className="ds-skeleton" aria-hidden="true"><i/><i/><i/></div>}{onRetry && state !== 'loading' && <ButtonDesktop size={40} view="secondary" onClick={onRetry}>{state === 'no-access' ? 'Выбрать компанию' : state === 'empty' ? 'Изменить период' : 'Повторить'}</ButtonDesktop>}</section>;
}

export function AnalyticsAssistant({ company, insight, messages = [], status = 'ready', onSubmit, onRetry }: { company: Company; insight?: Insight; messages?: ChatMessage[]; status?: 'ready'|'loading'|'error'; onSubmit: (query:string) => void; onRetry?: () => void }) {
  const [query,setQuery]=useState(''); const id=useId();
  return <section className="ds-assistant" aria-labelledby={id}><header><h2 id={id}>Разобраться подробнее</h2><span>{company.name}</span></header>{insight && <p className="ds-assistant-context">В контексте: {insight.title}</p>}<div className="ds-messages" aria-live="polite">{!messages.length && <p className="ds-chat-empty">Уточните основания, условия влияния или следующий шаг.</p>}{messages.map(message => <div key={message.id} className={`ds-message ds-message--${message.role}`}><span>{message.role === 'user' ? 'Вы' : 'Помощник · вывод модели'}</span><p>{message.text}</p>{message.sourceIds?.length ? <div className="ds-message-sources">{message.sourceIds.map((source,index)=><a href={`#source-${source}`} key={source}>Источник {index+1}</a>)}</div> : null}</div>)}{status==='loading'&&<p className="ds-caption" role="status">Проверяем контекст и основания…</p>}{status==='error'&&<div role="alert"><p>Ответ не получен. Ваш вопрос сохранён.</p><button className="ds-text-button" onClick={onRetry}>Повторить запрос</button></div>}</div><form onSubmit={event=>{event.preventDefault();if(query.trim()){onSubmit(query.trim());setQuery('');}}}><Textarea aria-label="Вопрос по разбору" placeholder="Что это меняет для нашей компании?" value={query} onChange={event=>setQuery(event.target.value)} block minRows={2} maxRows={4}/><ButtonDesktop view="primary" size={40} disabled={!query.trim()||status==='loading'} type="submit" rightAddons={<ArrowUpIcon/>}>Спросить</ButtonDesktop></form></section>;
}

const dateKey=(date:Date)=>`${date.getFullYear()}-${String(date.getMonth()+1).padStart(2,'0')}-${String(date.getDate()).padStart(2,'0')}`;

export function ReportBuilder({ company, insights, onClose }: { company: Company; insights: Insight[]; onClose: () => void }) {
  const [from,setFrom]=useState('2026-10-22');const [to,setTo]=useState('2026-10-25');const [format,setFormat]=useState('full');const [preview,setPreview]=useState(false);
  const invalid=!from||!to||from>to;
  const list=insights.filter(item=>item.companyId===company.id && item.publishedAt.slice(0,10)>=from && item.publishedAt.slice(0,10)<=to).sort((a,b)=>({high:0,medium:1,low:2}[a.importance]-{high:0,medium:1,low:2}[b.importance]));
  return <DetailDialog title="Отчёт за период" onClose={onClose}><div className="ds-report-builder"><p>{company.name}</p><div className="ds-report-dates"><UniversalDateInputDesktop label="Начало периода" view="date" value={from ? new Date(`${from}T12:00:00`) : null} onChange={(date:Date|null)=>{setFrom(date?dateKey(date):'');setPreview(false);}}/><UniversalDateInputDesktop label="Конец периода" view="date" value={to ? new Date(`${to}T12:00:00`) : null} onChange={(date:Date|null)=>{setTo(date?dateKey(date):'');setPreview(false);}} error={invalid?'Проверьте период':undefined}/></div><SelectDesktop label="Содержание" selected={format} options={[{key:'full',content:'Подробный отчёт: влияние и основания'},{key:'brief',content:'Короткая сводка'}]} onChange={({selected})=>{if(selected)setFormat(selected.key);setPreview(false);}}/><p className="ds-caption">События сгруппированы по важности. Компания, период, дата подготовки и основания сохраняются в отчёте.</p><ButtonDesktop view="primary" size={40} disabled={invalid} onClick={()=>setPreview(true)}>Подготовить предпросмотр</ButtonDesktop>{preview&&<section className="ds-report-preview"><h3>{format==='full'?'Подробный отчёт':'Короткая сводка'}</h3><p>{from} — {to} · {list.length} события</p>{list.length?list.map(item=><article key={item.id}><strong>{item.title}</strong><p>{importanceLabels[item.importance]}</p>{format==='full'&&<><p>{item.summary}</p><small>{item.sources.map(s=>s.publisher).join(', ')}</small></>}</article>):<p>За этот период событий нет.</p>}<p className="ds-caption">Это предпросмотр UI. Генератор PDF подключается отдельно.</p></section>}</div></DetailDialog>;
}
