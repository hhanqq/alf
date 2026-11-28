import '@alfalab/core-components/themes/corp.css';
import './design-system/tokens.generated.css';
import { createRoot } from 'react-dom/client';
import { SubscriptionFeed, type SubscriptionArticle } from './components/SubscriptionFeed';

declare global {
    interface Window {
        Telegram?: { WebApp: { initData: string; ready: () => void } };
    }
}
const app = window.Telegram?.WebApp;
async function load(before: number, article: number): Promise<SubscriptionArticle[]> {
    const res = await fetch('/api/telegram/feed', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ initData: app?.initData, before, article }),
    });
    const body = await res.json();
    if (!res.ok) throw new Error(body.error ?? 'Не удалось загрузить новости');
    return body;
}
const article = Number(new URLSearchParams(location.search).get('article'));
createRoot(document.getElementById('root')!).render(
    <div className='ab5-theme sub-page'>
        {app?.initData ? (
            <SubscriptionFeed
                load={load}
                article={Number.isSafeInteger(article) && article > 0 ? article : 0}
            />
        ) : (
            <p>Откройте ленту из сообщения Telegram-бота.</p>
        )}
    </div>,
);
app?.ready();
