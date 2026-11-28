import { useCallback, useEffect, useState } from 'react';
import { ButtonDesktop } from '@alfalab/core-components/button/desktop';
import { api, type Metrics as MetricsData } from '../api';
import { FEEDBACK_REASONS, fmtNum } from '../format';
import '../profile-report.css';
import '../secondary-scanability.css';

const STATUS_TITLE: Record<string, string> = { new: 'В очереди', matched: 'В подборках', skipped: 'Не подошли', failed: 'С ошибкой' };

export function Metrics() {
    const [metrics, setMetrics] = useState<MetricsData | null>(null);
    const [error, setError] = useState<string | null>(null);
    const [loading, setLoading] = useState(true);
    const load = useCallback(async () => {
        setError(null); setLoading(true);
        try { setMetrics(await api.metrics()); }
        catch (reason) { setError(reason instanceof Error ? reason.message : 'Попробуйте загрузить данные ещё раз.'); }
        finally { setLoading(false); }
    }, []);
    useEffect(() => { void load(); }, [load]);
    const ins = metrics?.insights;
    return <div className='u5-service-quality utility-page'>
        <header className='u5-detail-heading'><h1>Качество сервиса</h1><p>Работа сервиса и обратная связь · для команды проекта</p></header>
        {error && <section className='u5-quality-error' role='alert'><strong>Не удалось загрузить показатели</strong><p>{error}</p><ButtonDesktop view='secondary' size={40} onClick={() => void load()} disabled={loading}>Повторить</ButtonDesktop></section>}
        {loading && <div className='u5-quality-skeleton' role='status'>Загружаем показатели…</div>}
        {!loading && metrics && ins && <>
            <section className='u5-quality-summary' aria-label='Основные показатели'>
                <div><span>Готовые разборы</span><strong>{fmtNum(ins.total)}</strong><small>Неудачных запусков: {ins.failed_runs}</small></div>
                <div><span>Утверждения с источниками</span><strong>{Math.round(ins.grounded_share * 100)}%</strong><small>Из {fmtNum(ins.claims)} утверждений</small><span className='u5-quality-caveat'>Ссылка не подтверждает достоверность</span></div>
                <div><span>Оценки пользователей</span><strong>{metrics.feedback.likes} / {metrics.feedback.dislikes}</strong><small>Полезно / не полезно</small></div>
            </section>
            <div className='u5-profile-payments'>
                <section className='u5-profile-panel'><h2>Обработка новостей</h2><dl className='u5-quality-table'>{Object.entries(metrics.news_by_status).map(([status, count]) => <div key={status}><dt>{STATUS_TITLE[status] ?? status}</dt><dd>{fmtNum(count)}</dd></div>)}<div><dt>Источники с ошибками<small>При последней проверке</small></dt><dd>{metrics.sources_with_errors}</dd></div></dl></section>
                <section className='u5-profile-panel'><h2>Проверка разборов</h2><dl className='u5-quality-table'><div><dt>Без материалов банка</dt><dd>{fmtNum(ins.without_bank_view)}</dd></div><div><dt>Отброшенные утверждения</dt><dd>{fmtNum(ins.dropped_claims)}</dd></div><div><dt>Полнота оснований<small>Эвристика сервиса, не вероятность</small></dt><dd>{Math.round(ins.avg_confidence * 100)}%</dd></div><div><dt>Расход на модели сегодня</dt><dd>{fmtNum(metrics.llm_spent_today_rub)} ₽</dd></div></dl></section>
            </div>
            {Object.keys(metrics.dislike_reasons).length > 0 && <section className='u5-profile-panel'><h2>Что стоит улучшить</h2><dl className='u5-quality-table'>{Object.entries(metrics.dislike_reasons).map(([reason, count]) => <div key={reason}><dt>{FEEDBACK_REASONS.find(item => item.value === reason)?.title ?? (reason || 'Причина не указана')}</dt><dd>{count}</dd></div>)}</dl></section>}
            <details className='u5-data-details'><summary>Как читать показатели</summary><dl className='u5-reference-facts'><div><dt>Область оценки</dt><dd>Показатели работы сервиса. Они не заменяют проверку качества аналитики.</dd></div><div><dt>Полнота оснований</dt><dd>Эвристика сервиса, не вероятность и не оценка достоверности.</dd></div><div><dt>Шагов агента в среднем</dt><dd>{fmtNum(ins.avg_agent_steps)}</dd></div></dl></details>
        </>}
    </div>;
}
