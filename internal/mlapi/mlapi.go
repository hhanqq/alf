// Package mlapi — контракт между backend и ML-сервисом.
//
// ML-сервис реализует:
//
//	POST /v1/rank    — разметка, отсев, дубли и ранжирование пачки новостей (RankRequest → RankResponse)
//	POST /v1/insight — агент: персональная интерпретация события, ответ — SSE-поток InsightEvent
//	POST /v1/chat    — уточняющий вопрос по разбору (ChatRequest → ChatResponse)
//	GET  /health
//
// Векторы, семантическое сходство, поиск и ранжирование — на стороне ML; backend хранит тексты,
// результаты и ленту и не работает с эмбеддингами. Агент получает данные только через Tool API backend
// (ToolsAccess): инструменты только читают, токен ограничен компанией текущего пользователя, каждый вызов
// пишется в agent_steps. JSON-схемы этих структур лежат в contracts/.
package mlapi

import (
	"encoding/json"
	"time"
)

// NewsItem — новость для разметки.
type NewsItem struct {
	ID          int64     `json:"id"`
	Title       string    `json:"title"`
	Summary     string    `json:"summary,omitzero"`
	Body        string    `json:"body,omitzero"`
	Source      string    `json:"source"`
	PublishedAt time.Time `json:"published_at"`
}

// RankRequest — пачка новостей и профили компаний, для которых строится лента.
type RankRequest struct {
	News     []RankNews    `json:"news"`
	Profiles []RankProfile `json:"profiles"`
	Roles    []string      `json:"roles,omitzero"` // backend role codes to return; omitted means the ML default
}

// RankNews — новость на ранжирование.
//
// Enrichment задан при пересчёте ленты: новость уже размечена и отнесена к сюжету, ML не размечает её
// заново и не ищет дубль, а только ранжирует. Такие новости помогают ML восстановить индекс после рестарта.
type RankNews struct {
	NewsItem
	Trust      float64     `json:"trust"` // вес источника: 0.8–1.2, 1 — обычный
	Enrichment *Enrichment `json:"enrichment,omitzero"`
}

// RankProfile — профиль компании. Hash меняется при любом изменении профиля: по нему ML кэширует эмбеддинг.
type RankProfile struct {
	CompanyID string          `json:"company_id"`
	Hash      string          `json:"hash"`
	Text      string          `json:"text"`
	Features  json.RawMessage `json:"features"` // profile.Features
}

type RankResponse struct {
	Results []RankResult `json:"results"` // по одному на каждую новость запроса
}

const (
	RankRanked      = "ranked"      // деловая новость: размечена, есть Matches (может быть пусто)
	RankIrrelevant  = "irrelevant"  // не деловая: спорт, происшествия и т. п.
	RankPrefiltered = "prefiltered" // отсеяна до разметки: далека от всех профилей (заглушка ML)
	// RankFailed — модель ответила, но разметку этой новости не разобрать. Попытка списывается, причина — в Error;
	// разметки правилами вместо LLM нет.
	RankFailed = "failed"
)

// RankResult — итог по новости. DuplicateOf — id ранее присланной новости того же сюжета (0 — новый сюжет).
type RankResult struct {
	NewsID      int64      `json:"news_id"`
	Status      string     `json:"status"`
	Enrichment  Enrichment `json:"enrichment"` // для prefiltered — пустая, Model и PromptVersion объясняют причину
	DuplicateOf int64      `json:"duplicate_of,omitzero"`
	// DedupChecked — ML искал дубль этой новости (векторы, кандидаты, проверка LLM). С ним ответ «не дубль»
	// окончательный: backend не склеивает поверх него по отпечатку заголовка. Заглушка ML флаг не ставит.
	DedupChecked bool    `json:"dedup_checked,omitzero"`
	Matches      []Match `json:"matches"`
	Error        string  `json:"error,omitzero"` // причина для RankFailed
}

// Match — новость в ленте компании для роли. Breakdown показывается пользователю в блоке «почему вам»
// и отдаётся агенту инструментом relevance.
type Match struct {
	CompanyID       string        `json:"company_id"`
	UserRole        string        `json:"user_role"`
	Score           float64       `json:"score"` // 0..1
	Breakdown       ToolRelevance `json:"breakdown"`
	Priority        *float64      `json:"priority,omitempty"`
	PriorityVersion string        `json:"priority_version,omitempty"`
	PriorityReasons []string      `json:"priority_reasons,omitempty"`
}

// Enrichment — разметка новости. Factors — значения из taxonomy.Factors.
type Enrichment struct {
	Relevant       bool     `json:"relevant"`   // деловая новость; спорт, происшествия, политика без экономики — false
	EventType      string   `json:"event_type"` // monetary_policy, fx, prices, commodity_prices, regulation, tax, trade, tariffs, demand, industry, corporate, budget, labor, markets, other
	Factors        []string `json:"factors"`
	OkvedSections  []string `json:"okved_sections"`  // A..U
	OkvedDivisions []int    `json:"okved_divisions"` // 01..99
	// Markets — рынки события из закрытого списка ML (ml/app/markets.py). nil — разметка до rank-v5:
	// скоринг сравнивает по классам ОКВЭД; пустой список — событие без конкретного рынка.
	Markets     []string `json:"markets"`
	Impact      string   `json:"impact,omitzero"` // механизм влияния одной фразой
	Countries   []string `json:"countries"`       // как в данных ФТС: КИТАЙ, ТУРЦИЯ ...
	Currencies  []string `json:"currencies"`      // ISO: CNY, USD ...
	Commodities []string `json:"commodities"`
	Entities    []Entity `json:"entities"`
	KeyFacts    []string `json:"key_facts"`
	Importance  float64  `json:"importance"` // 0..1
	// EffectiveDate — дата вступления изменения в силу (ГГГГ-ММ-ДД), если текст её называет; пусто — нет.
	// Скоринг ML не даёт такому событию затухать до даты и 14 дней после.
	EffectiveDate string `json:"effective_date,omitzero"`
	Model         string `json:"model"`
	PromptVersion string `json:"prompt_version"`
}

type Entity struct {
	Name string `json:"name"`
	Type string `json:"type"` // company, regulator, government, country, person, commodity, index
}

// ToolsAccess — доступ агента к Tool API на время одного запуска.
type ToolsAccess struct {
	BaseURL string `json:"base_url"` // например http://api:8079/internal/tools
	Token   string `json:"token"`    // Authorization: Bearer <token>
}

type ConfirmedFact struct {
	Ref         string `json:"ref"`
	Topic       string `json:"topic"`
	Subject     string `json:"subject"`
	Statement   string `json:"statement"`
	ValidUntil  string `json:"valid_until"`
	ConfirmedOn string `json:"confirmed_on"`
}

type InsightRequest struct {
	ProductRules   map[string]string `json:"product_rules,omitempty"`
	ConfirmedFacts []ConfirmedFact   `json:"confirmed_facts,omitempty"`
	RunID          int64             `json:"run_id"`
	CompanyID      string            `json:"company_id"`
	UserRole       string            `json:"user_role"`
	StoryID        int64             `json:"story_id"`
	NewsID         int64             `json:"news_id"`
	Tools          ToolsAccess       `json:"tools"`
}

// InsightEvent — событие SSE-потока /v1/insight.
// event: step    data: Step
// event: section data: InsightSection (готовый проверяемый блок; запуск ещё продолжается)
// event: insight data: Insight (последнее событие)
// event: error   data: {"message": "..."}
type Step struct {
	Seq    int    `json:"seq"`
	Kind   string `json:"kind"` // plan, tool, search, llm, check, final
	Title  string `json:"title"`
	Detail string `json:"detail,omitzero"`
}

// InsightSection — готовая часть разбора до итогового Insight. Пока ML присылает только
// what_happened: буквальные факты основной опубликованной новости, до поиска и вызова LLM.
// Источники backend проверяет и расшифровывает самостоятельно; частичный блок не сохраняется как разбор.
type InsightSection struct {
	Section string  `json:"section"`
	Claims  []Claim `json:"claims"`
}

// Claim — утверждение разбора. Каждое утверждение обязано ссылаться на источники.
//
// Kind: fact — подтверждённый факт из новости или рыночных данных;
// alfa_analytics — позиция Альфа-Банка из его материалов;
// model — вывод модели на основе фактов и признаков компании.
//
// Sources — ссылки из ответов Tool API (поле ref): news:<id>, chunk:<id>, forecast:<id>,
// feature:<name>, market:<indicator>, counterparty:<id>.
type ProductProof struct {
	Ref   string `json:"ref"`
	Quote string `json:"quote"`
}

type PaidSolution struct {
	ProductID string         `json:"product_id"`
	Company   []ProductProof `json:"company"`
	Event     ProductProof   `json:"event"`
}

type Claim struct {
	PaidSolution *PaidSolution `json:"paid_solution,omitempty"`
	Text         string        `json:"text"`
	Kind         string        `json:"kind"`
	Sources      []string      `json:"sources"`
	Product      string        `json:"product,omitzero"` // для actions: продукт банка (loan, deposit, fx_hedge, guarantee ...)
}

const (
	KindFact      = "fact"
	KindAnalytics = "alfa_analytics"
	KindModel     = "model"
)

// Insight — персонализированная интерпретация события: ответы на 6 вопросов кейса.
type Insight struct {
	Headline      string   `json:"headline"`
	WhatHappened  []Claim  `json:"what_happened"`  // что произошло
	WhyItMatters  []Claim  `json:"why_it_matters"` // почему важно этой компании
	Risks         []Claim  `json:"risks"`          // последствия: риски
	Opportunities []Claim  `json:"opportunities"`  // последствия: возможности
	Actions       []Claim  `json:"actions"`        // что делать
	BankView      []Claim  `json:"bank_view"`      // как оценивает банк; нет материалов — пусто и запись в Limitations
	Confidence    float64  `json:"confidence"`     // 0..1: полнота оснований (эвристика), не вероятность
	Limitations   []string `json:"limitations"`    // чего не хватило для вывода
	Model         string   `json:"model"`
	PromptVersion string   `json:"prompt_version"`
}

type ChatMessage struct {
	Role    string `json:"role"` // user, assistant
	Content string `json:"content"`
}

type ChatRequest struct {
	SuggestedFollowup bool          `json:"suggested_followup,omitempty"` // Текст совпал с подсказкой последнего сохранённого ответа этого диалога.
	General           bool          `json:"general,omitempty"`
	AnalyticsDocID    string        `json:"analytics_doc_id,omitempty"`
	RunID             int64         `json:"run_id"`
	CompanyID         string        `json:"company_id"`
	UserRole          string        `json:"user_role"`
	Insight           Insight       `json:"insight,omitzero"`
	NewsID            int64         `json:"news_id,omitempty"`
	Question          string        `json:"question"`
	History           []ChatMessage `json:"history"`
	Tools             ToolsAccess   `json:"tools"`
}

type ChatResponse struct {
	ReplyKind          string   `json:"reply_kind,omitempty"` // clarification — служебная реплика без утверждений в общем чате
	UnavailableReason  string   `json:"unavailable_reason,omitempty"`
	Model              string   `json:"model,omitempty"`
	Answer             string   `json:"answer"`
	Claims             []Claim  `json:"claims"`
	SuggestedQuestions []string `json:"suggested_questions"`
	Limitations        []string `json:"limitations,omitzero"`    // оговорки о полноте материалов: неполный текст, ручной ввод
	PromptVersion      string   `json:"prompt_version,omitzero"` // версия промпта чата: ответы до и после изменения различимы
}

// LogStep — запись шага агента, которую ML передаёт в Tool API (POST log_step):
// план, поиск в собственном индексе, вызов LLM, самопроверка. Вызовы инструментов backend журналирует сам.
type LogStep struct {
	Kind       string  `json:"kind"` // plan, search, llm, check, final
	Title      string  `json:"title"`
	Detail     any     `json:"detail,omitzero"`
	Model      string  `json:"model,omitzero"`
	TokensIn   int     `json:"tokens_in,omitzero"`
	TokensOut  int     `json:"tokens_out,omitzero"`
	CostRub    float64 `json:"cost_rub,omitzero"`
	DurationMs int     `json:"duration_ms,omitzero"` // длительность этапа на стороне ML
}
