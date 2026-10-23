// Package mlapi — контракт между backend и ML-сервисом.
//
// ML-сервис реализует:
//
//	POST /v1/enrich  — разметка новости (EnrichRequest → Enrichment)
//	POST /v1/insight — агент: персональная интерпретация события, ответ — SSE-поток InsightEvent
//	POST /v1/chat    — уточняющий вопрос по разбору (ChatRequest → ChatResponse)
//	GET  /health
//
// Агент получает данные только через Tool API backend (ToolsAccess): инструменты только читают,
// токен ограничен компанией текущего пользователя, каждый вызов пишется в agent_steps.
// JSON-схемы этих структур лежат в contracts/.
package mlapi

import "time"

// NewsItem — новость для разметки.
type NewsItem struct {
	ID          int64     `json:"id"`
	Title       string    `json:"title"`
	Summary     string    `json:"summary,omitzero"`
	Body        string    `json:"body,omitzero"`
	Source      string    `json:"source"`
	PublishedAt time.Time `json:"published_at"`
}

type EnrichRequest struct {
	News NewsItem `json:"news"`
}

// Enrichment — разметка новости. Factors — значения из taxonomy.Factors.
type Enrichment struct {
	Relevant       bool     `json:"relevant"`   // деловая новость; спорт, происшествия, политика без экономики — false
	EventType      string   `json:"event_type"` // monetary_policy, fx, commodity_prices, regulation, tax, trade, tariffs, demand, industry, corporate, budget, labor, other
	Factors        []string `json:"factors"`
	OkvedSections  []string `json:"okved_sections"`  // A..U
	OkvedDivisions []int    `json:"okved_divisions"` // 01..99
	Countries      []string `json:"countries"`       // как в данных ФТС: КИТАЙ, ТУРЦИЯ ...
	Currencies     []string `json:"currencies"`      // ISO: CNY, USD ...
	Commodities    []string `json:"commodities"`
	Entities       []Entity `json:"entities"`
	KeyFacts       []string `json:"key_facts"`
	Importance     float64  `json:"importance"` // 0..1
	Model          string   `json:"model"`
	PromptVersion  string   `json:"prompt_version"`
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

type InsightRequest struct {
	RunID     int64       `json:"run_id"`
	CompanyID string      `json:"company_id"`
	UserRole  string      `json:"user_role"`
	StoryID   int64       `json:"story_id"`
	NewsID    int64       `json:"news_id"`
	Tools     ToolsAccess `json:"tools"`
}

// InsightEvent — событие SSE-потока /v1/insight.
// event: step    data: Step
// event: insight data: Insight (последнее событие)
// event: error   data: {"message": "..."}
type Step struct {
	Seq    int    `json:"seq"`
	Kind   string `json:"kind"` // plan, tool, llm, check, final
	Title  string `json:"title"`
	Detail string `json:"detail,omitzero"`
}

// Claim — утверждение разбора. Каждое утверждение обязано ссылаться на источники.
//
// Kind: fact — подтверждённый факт из новости или рыночных данных;
// alfa_analytics — позиция Альфа-Банка из его материалов;
// model — вывод модели на основе фактов и признаков компании.
//
// Sources — ссылки из ответов Tool API (поле ref): news:<id>, chunk:<id>, forecast:<id>,
// feature:<name>, market:<indicator>, counterparty:<id>.
type Claim struct {
	Text    string   `json:"text"`
	Kind    string   `json:"kind"`
	Sources []string `json:"sources"`
	Product string   `json:"product,omitzero"` // для actions: продукт банка (loan, deposit, fx_hedge, guarantee ...)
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
	RunID     int64         `json:"run_id"`
	CompanyID string        `json:"company_id"`
	UserRole  string        `json:"user_role"`
	Insight   Insight       `json:"insight"`
	NewsID    int64         `json:"news_id"`
	Question  string        `json:"question"`
	History   []ChatMessage `json:"history"`
	Tools     ToolsAccess   `json:"tools"`
}

type ChatResponse struct {
	Answer             string   `json:"answer"`
	Claims             []Claim  `json:"claims"`
	SuggestedQuestions []string `json:"suggested_questions"`
}

// LogStep — запись шага агента, которую ML передаёт в Tool API (POST log_step):
// план, вызов LLM, самопроверка. Вызовы инструментов backend журналирует сам.
type LogStep struct {
	Kind      string  `json:"kind"` // plan, llm, check, final
	Title     string  `json:"title"`
	Detail    any     `json:"detail,omitzero"`
	Model     string  `json:"model,omitzero"`
	TokensIn  int     `json:"tokens_in,omitzero"`
	TokensOut int     `json:"tokens_out,omitzero"`
	CostRub   float64 `json:"cost_rub,omitzero"`
}
