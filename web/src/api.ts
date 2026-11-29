import {assertLiveMode, requiresLiveMode, type RuntimeMode} from './runtime-mode.ts';
import type {NewsContentMetadata} from "./components/source-content";
import type {CenterNotification} from './notification-center-model';
// Клиент API backend. Типы повторяют internal/api и internal/mlapi.

export type ClaimKind = 'fact' | 'alfa_analytics' | 'model';

export interface ProductProof {ref: string; quote: string}
export interface Claim {
    paid_solution?: {product_id: string; company: ProductProof[]; event: ProductProof};
    text: string;
    kind: ClaimKind;
    sources: string[];
    product?: string;
}

export interface Insight {
    headline: string;
    what_happened: Claim[];
    why_it_matters: Claim[];
    risks: Claim[];
    opportunities: Claim[];
    actions: Claim[];
    bank_view: Claim[];
    confidence: number;
    limitations: string[];
    model: string;
    prompt_version: string;
}

export interface User {
    viewer?: boolean;
    mode?: RuntimeMode;
    saved_at?: string;
    id: number;
    login: string;
    display_name: string;
    role: string;
    role_title: string;
    company_id: string;
    company: string;
    region: string;
    role_selected: boolean;
}
export interface SessionCompany {id:string;title:string;region?:string;selected?:boolean}
export interface PortfolioFeed {companies:(SessionCompany & {role?:string;feed:FeedItem[]})[]}
export interface CompanyLogin {id:string;login:string;title:string;region?:string}
export interface SessionRoles {roles:{id:string;title:string;description:string}[];selected?:string}

export interface MatchedFactor {
    factor: string;
    title: string;
    weight: number;
    reasons: string[];
    ref: string;
}

export interface Relevance {
    score: number;
    components: Record<string, number>;
    matched: MatchedFactor[];
    reasons: string[];
    link?: 'direct' | 'conditional' | 'none';
    link_basis?: string[];
    unknowns?: string[];
}

export interface QuickAssessment {
 relation_status?:'confirmed'|'unconfirmed';
 relation_basis?:(Claim & {news_quote:string;feature_quote:string})[];
 uncertainty?:''|'relation_unconfirmed'|'conditions_unknown'|'evidence_unavailable';
 missing_conditions?:string[];
 tone:'risk'|'opportunity'|'mixed'|'unknown';
 reason:string;
 risks:(Claim & {news_quote:string})[];
 opportunities:(Claim & {news_quote:string})[];
 sources:Record<string,Source>;
 model:string;
 prompt_version:string;
}

export interface CompanySignal {
    risk?: string;
    opportunity?: string;
    conclusion?: string;
    conditions?: string[];
    checks?: string[];
    publications?: {title: string; url: string}[];
}

export interface FeedItem {
    product_claim?: Claim;
    insight_updated_at?: string;
    company_signal?: CompanySignal | null;
    story_id: number;
    is_manual?: boolean;
    news_id: number;
    title: string;
    summary: string;
    source: string;
    source_id: string;
    url: string;
    published_at: string;
    score: number;
    relevance: Relevance;
    factors: string[];
    event_type: string;
    sources: number;
    insight_id: number | null;
    assessment?:QuickAssessment;
}

export interface BackdropEntry {
    story_id: number;
    news_id: number;
    title: string;
    published_at: string;
    insight_id: number | null;
    state: 'ready' | 'preparing' | 'missing' | 'failed' | 'template' | 'insufficient';
    assessment_kind?:'quick'|'full';
    relation_status?:'confirmed'|'unconfirmed'|'unchecked';
    uncertainty?:''|'relation_unconfirmed'|'conditions_unknown'|'evidence_unavailable';
    missing_conditions?:string[];
    evidence_sources?:Source[];
    tone: 'risk' | 'opportunity' | 'mixed' | 'unknown';
    reason?: string;
    risks: string[];
    opportunities: string[];
}

/** All personal events in the period, independently of the paginated feed. */
export interface BackdropView {
    period_hours: number;
    from: string;
    to: string;
    total: number;
    assessed: number;
    related?: number;
    needs_clarification?: number;
    unconfirmed?: number;
    unchecked?: number;
    risks: number;
    opportunities: number;
    unknown: number;
    preparing: number;
    failed: number;
    tone: BackdropEntry['tone'];
    label: string;
    entries: BackdropEntry[];
}

export interface PreparationView {
    status: 'preparing' | 'done' | 'failed' | 'idle';
    total: number;
    completed: number;
    failed: number;
    pending: number;
    story_ids: number[];
    failed_story_ids: number[];
}


export type NewsResearchChoice = {story_id:number}|{candidate:number}|{url:string};
export interface NewsResearchWebCandidate {
    url:string; title:string; source:string; snippet:string; published_at?:string;
    content_scope:string; verdict:'match'|'related'|'unrelated'; reason:string; story_id?:number;
}
export interface NewsResearchResult {
    research_id:number; query:string; question:string;
    status:'searching'|'checking'|'ready'|'ambiguous'|'not_confirmed'|'error';
    search_scope:'corpus'|'web'; outcome?:'confirmed'|'ambiguous'|'not_confirmed';
    ambiguous:boolean; matches:{item:FeedItem;score:number}[];
    web_candidates:NewsResearchWebCandidate[]; error_reason?:string; error_message?:string; selected_story_id?:number;
}
export interface NewsResearchSelection {research_id:number;item:FeedItem;query:string;question:string}

export interface Counterparty {
    id: string;
    okved_name?: string;
    okved_section?: string;
    region?: string;
    amount_rub: number;
    share: number;
}

export interface Exposure {
    factor: string;
    title: string;
    weight: number;
    reasons: string[];
}

export interface Features {
    company_id: string;
    okved_code: string;
    okved_name: string;
    okved_section: string;
    okved_section_name: string;
    revenue_rub: number;
    region?: string;
    products: string[];
    fts_countries: string[];
    assumed_currencies: string[];
    payment_recipients: Counterparty[];
    payment_senders: Counterparty[];
    group_size: number;
    linked_companies: number;
}

export interface BankMaterialFragment {ref:string;page:number;kind:string;origin:'ocr'|'digest';text:string}
export interface BankMaterial {id:string;title:string;published_on:string;stale:boolean;selection_reasons:string[];fragments:BankMaterialFragment[]}
export interface BankMaterialView {company_id:string;user_role:string;profile_hash:string;corpus_version:string;material?:BankMaterial|null}
export interface BankMaterialChat {run_id:number;response:{answer:string;claims:Claim[];suggested_questions:string[]};validation?:unknown;sources:Record<string,Source>}

export interface Profile {
    company_id: string;
    text: string;
    features: Features;
    exposures: Exposure[];
}

export interface Source extends NewsContentMetadata {
    ref: string;
    kind: 'news' | 'analytics' | 'forecast' | 'market' | 'counterparty' | 'feature';
    title: string;
    text?: string;
    url?: string;
    date?: string;
    page?: number;
    stale?: boolean;
    value?: number;
}

export interface TraceStep {
    seq: number;
    kind: string;
    tool?: string;
    args?: Record<string, string>;
    result?: { title?: string; detail?: unknown } & Record<string, unknown>;
    error?: string;
    duration_ms?: number;
}

export interface NewsItem {
    id: number;
    title: string;
    summary?: string;
    source: string;
    url: string;
    published_at: string;
    enrichment?: { event_type?: string; factors?: string[] };
}

export interface ConfirmedFact {
    ref: string;
    topic: string;
    subject: string;
    statement: string;
    valid_until: string;
    confirmed_on: string;
}

export interface InsightView {
    assessment_outcome_kinds?: ('risk' | 'opportunity')[];
    current_context?: ConfirmedFact[];
    applied_context?: ConfirmedFact[];
    context_topics?: Record<string,string>;
    previous_impact?: Claim[] | null;
    feedback_reason?: string;
    id: number;
    story_id: number;
    created_at: string;
    insight: Insight;
    validation: { claims: number; dropped: number; problems: string[] };
    sources: Record<string, Source>;
    trace: TraceStep[];
    news: NewsItem;
    feedback: number | null;
}

/** A source-checked section that is ready while the agent continues its work. */
export interface InsightSectionEvent {
    story_id:number;
    section:'what_happened';
    claims:Claim[];
    sources:Record<string,Source>;
}

export interface ChatResult {
    response: { reply_kind?: 'clarification'; answer: string; claims: Claim[]; limitations?: string[]; suggested_questions: string[] };
    sources: Record<string, Source>;
}

/** A saved dialog of the user in the session company; the server owns its history. */
export interface ConversationSummary {
    id: number;
    general?: boolean;
    story_id: number | null;
    story_title?: string;
    insight_id: number | null;
    user_role: string;
    role_title: string;
    title: string;
    last_message?: string;
    pending: boolean;
    messages: number;
    created_at: string;
    updated_at: string;
}

/** A checked assistant answer stored with the message. */
export interface ConversationAnswer extends ChatResult {
    run_id: number;
    validation?: { claims: number; dropped: number; problems: string[] | null };
}

export interface ConversationMessage {
    id: number;
    author: 'user' | 'assistant';
    text: string;
    status: 'pending' | 'done' | 'error';
    reply_to: number | null;
    answer?: ConversationAnswer;
    created_at: string;
}

export interface ConversationPage {
    conversation: ConversationSummary;
    messages: ConversationMessage[];
    has_more: boolean;
}

export interface AcceptedQuestion {
    question: ConversationMessage;
    answer: ConversationMessage;
}

export interface CollectionResponse {
    answer: string;
    claims: Claim[];
    suggested_questions: string[];
    summary: Claim[];
    connections: Claim[];
    risks: Claim[];
    opportunities: Claim[];
    actions: Claim[];
    limitations: string[];
}
export interface CollectionTurn {
    id: number;
    question: string;
    status: 'pending' | 'done' | 'error';
    created_at: string;
    response?: CollectionResponse;
    sources?: Record<string, Source>;
    error?: string;
}
export interface CollectionSummary {
    id: number;
    title: string;
    story_ids: number[];
    created_at: string;
    updated_at: string;
}
export interface CollectionView extends CollectionSummary {
    items: FeedItem[];
    turns: CollectionTurn[];
}

export interface CardPreview {status:'missing'|'pending'|'ready'|'insufficient'|'error';summary?:string;origin?:'rss'|'ai';news_id:number;version?:string;reason?:'title_only'|'insufficient_evidence';}

export interface MarketPoint {
    date: string;
    value: number;
}

export interface Forecast {
    ref: string;
    indicator: string;
    period: string;
    value: number;
    unit: string;
    doc_title: string;
    page: number;
}

export interface MarketData {
    market: { indicator: string; points: MarketPoint[] };
    forecasts: Forecast[];
}

export interface Metrics {
    news_by_status: Record<string, number>;
    insights: {
        total: number;
        failed_runs: number;
        avg_confidence: number;
        avg_agent_steps: number;
        claims: number;
        dropped_claims: number;
        grounded_share: number;
        without_bank_view: number;
    };
    feedback: { likes: number; dislikes: number };
    dislike_reasons: Record<string, number>;
    llm_spent_today_rub: number;
    sources_with_errors: number;
}

export interface AgentStep {
    seq: number;
    kind: string;
    title: string;
    detail?: string;
}

export class UnauthorizedError extends Error {}
/** A non-2xx response with the server's message and HTTP status. */
export class ApiError extends Error {
    readonly status: number;
    readonly code?: string;
    constructor(message: string, status: number, code?: string) { super(message); this.status = status; this.code = code; }
}
export const SESSION_EXPIRED_EVENT = 'alfa:session-expired';
export const SESSION_CONTEXT_CHANGED_EVENT = 'alfa:session-context-changed';
let expectedSession:User|null=null;
function sessionExpired(message: string): UnauthorizedError {
    window.dispatchEvent(new Event(SESSION_EXPIRED_EVENT));
    return new UnauthorizedError(message);
}

function contextHeaders(init?:HeadersInit,session=expectedSession):Headers {
    const headers=new Headers(init);if(session){headers.set('X-Alfa-User',String(session.id));headers.set('X-Alfa-Company',session.company_id);headers.set('X-Alfa-Role',session.role);if(session.mode)headers.set('X-Alfa-Mode',session.mode);if(session.saved_at)headers.set('X-Alfa-Saved-At',session.saved_at);}return headers;
}
async function request<T>(path: string, init?: RequestInit, session=expectedSession): Promise<T> {
    if(requiresLiveMode(path,init?.method))assertLiveMode(session);
    const headers=path==='/api/me'||path==='/api/session'?new Headers(init?.headers):contextHeaders(init?.headers, session);
    if(init?.body)headers.set('Content-Type','application/json');
    const r = await fetch(path, {
        credentials: 'same-origin',
        ...init,
        headers,
    });
    if (!r.ok) {
        const body = (await r.json().catch(() => ({}))) as { error?: string; code?: string };
        if(r.status===409&&body.code==='session_context_changed'){window.dispatchEvent(new Event(SESSION_CONTEXT_CHANGED_EVENT));throw new ApiError(body.error??'Контекст кабинета изменился',r.status);}
        if (r.status === 401) {
            const message = body.error ?? 'Нужно войти';
            // Invalid login credentials are a form error, not an expired active session.
            throw path === '/api/session' ? new UnauthorizedError(message) : sessionExpired(message);
        }
        if (body.code === 'legacy_unavailable') {
            throw new ApiError('В прежнем разборе есть неподтверждённые данные. Подготовьте новый разбор по источникам.', r.status, body.code);
        }
        throw new ApiError(body.error ?? `Сервер ответил ${r.status}`, r.status);
    }
    return (r.status === 204 ? null : await r.json()) as T;
}

function query(params: Record<string, string | number | undefined>): string {
    const search = new URLSearchParams();
    for (const [key, value] of Object.entries(params)) if (value !== undefined && value !== '') search.set(key, String(value));
    const text = search.toString();
    return text ? `?${text}` : '';
}

export interface SubscriptionSettings { email:string; email_available:boolean; names:string[]; suggestions:string[]; key_news:boolean; linked:boolean; available:boolean }
export interface PublicChatExcerpt {
    title: string;
    text: string;
    url: string;
    date: string;
    kind: 'insight' | 'assessment' | 'publication' | 'general_publication';
}


async function readLiveSession(): Promise<User> {
    const user = await request<User>('/api/me');
    if (user.viewer || user.mode !== 'saved') {
        expectedSession = user;
        return user;
    }
    return sessionMigration ??= migrateSavedSession(user).finally(() => { sessionMigration = undefined; });
}

async function migrateSavedSession(user: User): Promise<User> {
    try {
        const updated = await request<User>('/api/session/mode', {
            method: 'POST',
            body: JSON.stringify({mode: 'live'}),
        }, user);
        assertLiveMode(updated);
        expectedSession = updated;
        return updated;
    } catch (error) {
        // Another tab may have restored the same session in the meantime.
        if (!(error instanceof ApiError) || error.status !== 409) throw error;
        const current = await request<User>('/api/me');
        if (current.mode === 'saved') throw error;
        expectedSession = current;
        return current;
    }
}

let sessionMigration: Promise<User> | undefined;

export const api = {
    publicChat: (question: string, signal?: AbortSignal) => request<{excerpts: PublicChatExcerpt[]; captured_at: string; matched: boolean}>(
        '/api/public/chat', {method: 'POST', body: JSON.stringify({question}), signal},
    ),
    competitorOverview:(signal:AbortSignal)=>request<import('./design-system/CompetitorAnalytics').CompetitorOverview>('/api/subscriptions/competitors/overview',{signal}),
    subscriptionSettings:()=>request<SubscriptionSettings>('/api/subscriptions'),
    saveSubscriptionEmail:(email:string)=>request<SubscriptionSettings>('/api/subscriptions/email',{method:'PUT',body:JSON.stringify({email})}),
    removeSubscriptionEmail:()=>request<SubscriptionSettings>('/api/subscriptions/email',{method:'DELETE'}),
    changeKeyNews:(enabled:boolean)=>request<SubscriptionSettings>('/api/subscriptions/key-news',{method:enabled?'PUT':'DELETE'}),
    changeCompetitor:(name:string,method:'PUT'|'DELETE')=>request<SubscriptionSettings>('/api/subscriptions/competitor',{method,body:JSON.stringify({name})}),
    subscriptionFeed:(before:number)=>request<import('./components/SubscriptionFeed').SubscriptionArticle[]>('/api/subscriptions/feed?before='+before),
    notifications:(signal?:AbortSignal)=>request<{items:CenterNotification[]}>('/api/notifications',{signal}),
    recommendedBankMaterial:(signal?:AbortSignal)=>request<BankMaterialView>('/api/analytics/recommended',{signal}),
    bankMaterial:(id:string,signal?:AbortSignal)=>request<BankMaterialView>(`/api/analytics/docs/${encodeURIComponent(id)}`,{signal}),
    bankMaterialChat:(id:string,question:string,history:{role:string;content:string}[])=>request<BankMaterialChat>(`/api/analytics/docs/${encodeURIComponent(id)}/chat`,{method:'POST',body:JSON.stringify({question,history})}),
    companies: () => request<CompanyLogin[]>('/api/companies'),
    sessionCompanies: () => request<SessionCompany[]>('/api/session/companies'),
    switchCompany: (company_id:string) => request<User>('/api/session/company',{method:'POST',body:JSON.stringify({company_id})}),
    portfolioFeed: () => request<PortfolioFeed>('/api/session/feed?limit=100'),
    sessionRoles: () => request<SessionRoles>('/api/session/roles'),
    selectRole: (role:string) => request<User>('/api/session/role',{method:'POST',body:JSON.stringify({role})}),
    users: () => request<User[]>('/api/users'),
    login: async (login: string, password: string) => {
        const user=await request<User>('/api/session', { method: 'POST', body: JSON.stringify({ login, password }) });expectedSession=user;return user;
    },
    logout: async () => {expectedSession=null;return request<null>('/api/session', { method: 'DELETE' });},
    me: readLiveSession,
    profile: () => request<Profile>('/api/profile'),
    feed: (limit = 30, period: 'week' | 'all' = 'week', signal?: AbortSignal) => request<FeedItem[]>(`/api/feed?limit=${limit}&period=${period}`, {signal}),
    reportFeed: async (limit: number, period: 'all' | 'week' = 'all', signal?: AbortSignal) => {
        const items = await request<FeedItem[]>(`/api/feed?view=report&period=${period}&limit=${limit}`, {signal});
        // An absent field in an older report means the selection was never evaluated.
        return items.map(item => ({...item, company_signal: item.company_signal ?? null}));
    },
    savedFeed: async (storyIds: number[], signal: AbortSignal) => {
        const items: FeedItem[] = [];
        for (let start = 0; start < storyIds.length; start += 100) {
            const query = new URLSearchParams({limit: '100'});
            for (const id of storyIds.slice(start, start + 100)) query.append('story_id', String(id));
            items.push(...await request<FeedItem[]>(`/api/feed?${query}`, {signal}));
        }
        return items;
    },
    feedItem: (id:number, signal?:AbortSignal) => request<FeedItem[]>(`/api/feed?story_id=${id}&limit=1`, {signal}).then(items=>items[0]??null),
    backdrop: (signal?: AbortSignal, hours?: number) =>
        request<BackdropView>(hours === undefined ? '/api/backdrop' : `/api/backdrop?hours=${hours}`, {signal}),
    prepareHome: (draft: {story_id?: number; retry?: boolean}, signal?: AbortSignal) => request<PreparationView>('/api/home/prepare', {method:'POST',body:JSON.stringify(draft),signal}),
    homePreparation: (signal?: AbortSignal) => request<PreparationView>('/api/home/preparation', {signal}),
    researchNews: (draft: {query: string; question?: string; request_id: string},signal?:AbortSignal) => request<NewsResearchResult>('/api/news/research', {method:'POST',body:JSON.stringify(draft),signal}),
    newsResearch: (id:number,signal?:AbortSignal) => request<NewsResearchResult>(`/api/news/research/${id}`,{signal}),
    selectResearchNews: (id:number, choice:number|NewsResearchChoice) => request<NewsResearchSelection>(`/api/news/research/${id}/select`, {method:'POST',body:JSON.stringify(typeof choice==='number'?{story_id:choice}:choice)}),
    manualEvents: () => request<FeedItem[]>('/api/manual-events'),
    createManualEvent: (draft: {text: string; source_url?: string; request_id: string}) => request<FeedItem>('/api/manual-events', {method: 'POST', body: JSON.stringify(draft)}),
    cardPreview:(id:number,signal?:AbortSignal)=>request<CardPreview>(`/api/stories/${id}/preview`,{signal}),
    prepareCardPreview:(id:number,retry=false,signal?:AbortSignal)=>request<CardPreview>(`/api/stories/${id}/preview`,{method:'POST',body:JSON.stringify({retry}),signal}),
    story: (id: number, signal?: AbortSignal) =>
        request<{ story_id: number; news: NewsItem[] }>(`/api/stories/${id}`, {signal}),
    insight: (id: number, signal?: AbortSignal) => request<InsightView>(`/api/insights/${id}`, {signal}),
    conversations: (filter: { story_id?: number; role?: string; limit?: number; offset?: number } = {}, signal?: AbortSignal) =>
        request<ConversationSummary[] | null>(`/api/conversations${query(filter)}`, { signal }).then(list => list ?? []),
    createConversation: (draft: ({ story_id: number; insight_id?: number } | { general: true }) & { title?: string; client_id?: string }, signal?: AbortSignal) =>
        request<ConversationSummary>('/api/conversations', { method: 'POST', body: JSON.stringify(draft), signal }),
    conversationMessages: (id: number, page: { before?: number; limit?: number } = {}, signal?: AbortSignal) =>
        request<ConversationPage>(`/api/conversations/${id}/messages${query(page)}`, { signal })
            .then(result => ({ ...result, messages: result.messages ?? [] })),
    /** 202: the question and a pending answer; the answer is read later through conversationMessages. */
    askConversation: (id: number, text: string, clientId: string, signal?: AbortSignal) =>
        request<AcceptedQuestion>(`/api/conversations/${id}/messages`, {
            method: 'POST',
            signal,
            body: JSON.stringify({ text, client_id: clientId }),
        }),
    collections: (signal?:AbortSignal) => request<CollectionSummary[]>('/api/collections',{signal}),
    collection: (id:number,signal?:AbortSignal) => request<CollectionView>(`/api/collections/${id}`,{signal}),
    createCollection: (storyIds:number[],title:string,requestId:string) => request<CollectionView>('/api/collections',{method:'POST',body:JSON.stringify({story_ids:storyIds,title,request_id:requestId})}),
    askCollection: (id:number,question:string,requestId:string) => request<CollectionTurn>(`/api/collections/${id}/messages`,{method:'POST',body:JSON.stringify({question,request_id:requestId})}),
    saveClarification: (id: number, fact: {subject: string; statement: string; topic: string; valid_until: string; request_id: string; replaces?: string}) =>
        request<ConfirmedFact[]>(`/api/insights/${id}/clarifications`, {method: 'POST', body: JSON.stringify(fact)}),
    feedback: (id: number, rating: 1 | -1 | 0, reason: string, comment?: string) =>
        request<null>(`/api/insights/${id}/feedback`, {
            method: 'POST',
            body: JSON.stringify({ rating, reason, comment }),
        }),
    market: (indicator: string, days = 90, signal?: AbortSignal) =>
        request<MarketData>(`/api/market?indicator=${indicator}&days=${days}`, {signal}),
    metrics: () => request<Metrics>('/api/metrics'),
};

/**
 * Запускает агента для сюжета и читает SSE-поток шагов.
 * Возвращает id готового разбора.
 */
export async function runInsight(
    storyId: number,
    refresh: boolean,
    onStep: (step: AgentStep) => void,
    signal?: AbortSignal,
    onSection?: (section:InsightSectionEvent)=>void,
): Promise<number> {
    assertLiveMode(expectedSession);
    const r = await fetch(`/api/stories/${storyId}/insight${refresh ? '?refresh=1' : ''}`, {
        method: 'POST',
        credentials: 'same-origin',
        headers:contextHeaders(),
        signal,
    });
    if (r.status === 401) throw sessionExpired('Нужно войти');
    if (!r.ok || !r.body) {
        const body = (await r.json().catch(() => ({}))) as { error?: string; code?: string };
        if(r.status===409&&body.code==='session_context_changed'){window.dispatchEvent(new Event(SESSION_CONTEXT_CHANGED_EVENT));throw new ApiError(body.error??'Контекст кабинета изменился',r.status);}
        throw new Error(body.error ?? 'Не удалось запустить разбор');
    }
    const reader = r.body.getReader();
    const decoder = new TextDecoder();
    let buf = '';
    let insightId: number | null = null;
    let failure: string | null = null;
    for (;;) {
        const { done, value } = await reader.read();
        if (done) break;
        buf += decoder.decode(value, { stream: true });
        let i;
        while ((i = buf.indexOf('\n\n')) >= 0) {
            const chunk = buf.slice(0, i);
            buf = buf.slice(i + 2);
            let event = 'message';
            let data = '';
            for (const line of chunk.split('\n')) {
                if (line.startsWith('event:')) event = line.slice(6).trim();
                else if (line.startsWith('data:')) data += line.slice(5).trim();
            }
            const payload = data ? JSON.parse(data) : {};
            if (event === 'step') onStep(payload as AgentStep);
            if (event === 'section') {
                if(payload.story_id!==storyId)throw new Error('Раздел относится к другому событию. Выберите событие заново.');
                onSection?.(payload as InsightSectionEvent);
            }
            if (event === 'done') insightId = payload.insight_id;
            if (event === 'error') failure = payload.message;
        }
    }
    if (failure) throw new Error(failure);
    if (insightId === null) throw new Error('Разбор не получен, попробуйте ещё раз');
    return insightId;
}
