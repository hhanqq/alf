import {Button} from '@alfalab/core-components/button';
import { useEffect, useState } from 'react';
import { api } from '../api';
import { useSession } from '../App';
import { assistantHref } from '../news-navigation';
import { selectCompetitorBrief } from './competitor-brief';
import { CompetitorAnalytics, type CompetitorOverview } from '../design-system/CompetitorAnalytics';

export function CompetitorOverviewPanel({refreshKey}: {refreshKey:number}) {
    const {me,feed,savedIds,toggleSaved} = useSession();
    const [overview,setOverview] = useState<CompetitorOverview>();
    const [failed,setFailed] = useState(false);
    const [retry,setRetry] = useState(0);
    useEffect(() => {
        const controller = new AbortController();
        setFailed(false);
        api.competitorOverview(controller.signal).then(result => {
            if (!controller.signal.aborted) setOverview(result);
        }).catch(() => {
            if (!controller.signal.aborted) setFailed(true);
        });
        return () => controller.abort();
    }, [refreshKey,retry]);
    const brief = overview && selectCompetitorBrief(overview,feed);
    return <>
        {failed && <div className="competitor-overview-error" role="alert">
            <span>Не удалось обновить аналитику конкурентов.</span>
            <Button type="button" view="secondary" size={40} onClick={() => setRetry(n => n + 1)}>Повторить</Button>
        </div>}
        {overview ? <CompetitorAnalytics overview={overview} brief={brief} context={[me.company,me.role_title].filter(Boolean).join(' · ')} role={me.role}
            saved={!!brief?.storyId && savedIds.includes(brief.storyId)} onSave={toggleSaved} detailHref={assistantHref} settingsHref="#/subscriptions"/> :
            !failed && <p role="status">Загружаем публикации о конкурентах…</p>}
    </>;
}
