package mlapi

import (
	"encoding/json"
	"time"
)

// Ответы Tool API. Поле Ref — идентификатор источника для Claim.Sources.
//
//	GET  {base}/news               новость текущего запуска            → ToolNews
//	GET  {base}/company_profile    профиль компании пользователя       → ToolProfile
//	GET  {base}/relevance          почему новость отобрана для компании → ToolRelevance
//	GET  {base}/counterparties     ?direction=recipients|senders&limit → []ToolCounterparty (по платежам)
//	GET  {base}/analytics_corpus   все фрагменты аналитики банка       → ToolCorpus (ML индексирует и ищет сам)
//	GET  {base}/bank_forecasts     ?indicator=                         → []ToolForecast
//	GET  {base}/market_data        ?indicator=key_rate|usd_rub|eur_rub|cny_rub&days= → ToolMarket
//	POST {base}/log_step           LogStep                             → 204

// NewsContent records what was actually retrieved, independently of the model's conclusions.
type NewsContent struct {
	ContentHash      string     `json:"content_hash,omitempty"`
	ContentScope     string     `json:"content_scope"`
	ContentOrigin    string     `json:"content_origin"`
	ContentStatus    string     `json:"content_status"`
	ContentReason    string     `json:"content_reason"`
	ContentURL       string     `json:"content_url,omitempty"`
	ContentFetchedAt *time.Time `json:"content_fetched_at,omitempty"`
	ContentTruncated bool       `json:"content_truncated"`
}

type ToolNews struct {
	NewsContent
	Ref         string      `json:"ref"`
	ID          int64       `json:"id"`
	Title       string      `json:"title"`
	Summary     string      `json:"summary,omitzero"`
	Body        string      `json:"body,omitzero"`
	Source      string      `json:"source"`
	URL         string      `json:"url"`
	PublishedAt time.Time   `json:"published_at"`
	Enrichment  *Enrichment `json:"enrichment,omitzero"`
	// IsManual — событие введено пользователем: описание не проверено, не факт из внешнего источника.
	IsManual bool `json:"is_manual,omitzero"`
}

type ToolProfile struct {
	Ref       string          `json:"ref"`
	CompanyID string          `json:"company_id"`
	Text      string          `json:"text"`
	Features  json.RawMessage `json:"features"` // profile.Features
}

// MatchedFactor — фактор, по которому новость связана с компанией.
type MatchedFactor struct {
	Factor  string   `json:"factor"`
	Title   string   `json:"title"`
	Weight  float64  `json:"weight"`
	Reasons []string `json:"reasons"` // почему компания чувствительна к фактору
	Ref     string   `json:"ref"`     // feature:exposure.<factor>
}

// ToolRelevance — разложение скоринга «компания × новость».
type ToolRelevance struct {
	Score      float64            `json:"score"`
	Components map[string]float64 `json:"components"` // factor, sector, geo, semantic, importance, trust, recency
	Matched    []MatchedFactor    `json:"matched"`
	Reasons    []string           `json:"reasons"` // отрасль, география, контрагенты — человекочитаемо
	// Связь события с компанией до учёта роли: direct — признак компании объясняет канал влияния,
	// conditional — связь есть, но существенное условие неизвестно (Unknowns), none — совпала только общая тема.
	// Пусто — разметка ML до появления поля.
	Link            string   `json:"link,omitzero"`
	LinkBasis       []string `json:"link_basis,omitzero"` // на каких признаках компании держится связь
	Unknowns        []string `json:"unknowns,omitzero"`   // условия, от которых зависит вывод
	Priority        *float64 `json:"priority,omitempty"`
	PriorityVersion string   `json:"priority_version,omitempty"`
	PriorityReasons []string `json:"priority_reasons,omitempty"`
}

// Состояния связи события с компанией (ToolRelevance.Link).
const (
	LinkDirect      = "direct"
	LinkConditional = "conditional"
	LinkNone        = "none"
)

// ToolCounterparty — получатель или отправитель платежей компании. Share — доля в платежах (recipients)
// или поступлениях (senders) без переводов самой себе. Платёж не говорит о типе отношений (поставка, аренда, заём).
type ToolCounterparty struct {
	Ref       string  `json:"ref"`
	ID        string  `json:"id"`
	OkvedName string  `json:"okved_name,omitzero"`
	Section   string  `json:"okved_section,omitzero"`
	Region    string  `json:"region,omitzero"`
	AmountRub float64 `json:"amount_rub"`
	Share     float64 `json:"share"`
}

// ToolChunk — фрагмент аналитики Альфа-Банка. Ref (chunk:<id>) — ссылка для Claim.Sources.
// Score заполняет поиск ML, в корпусе backend его нет.
type ToolChunk struct {
	Ref         string   `json:"ref"`
	DocID       string   `json:"doc_id"`
	DocTitle    string   `json:"doc_title"`
	DocFactors  []string `json:"doc_factors"` // факторы влияния документа из taxonomy.Factors
	PublishedOn string   `json:"published_on"`
	Stale       bool     `json:"stale"`
	Page        int      `json:"page"`
	Kind        string   `json:"kind"`             // thesis, text, table, chart
	Origin      string   `json:"origin,omitempty"` // digest (team paraphrase), ocr (document text)
	Content     string   `json:"content"`
	Score       float64  `json:"score,omitzero"`
}

// ToolCorpus — корпус аналитики для индекса ML. Version меняется при любом изменении корпуса:
// ML перестраивает индекс, только когда версия новая.
type ToolCorpus struct {
	Version string      `json:"version"`
	Chunks  []ToolChunk `json:"chunks"`
}

type ToolForecast struct {
	Ref       string  `json:"ref"`
	Indicator string  `json:"indicator"`
	Period    string  `json:"period"`
	Value     float64 `json:"value"`
	Unit      string  `json:"unit"`
	DocID     string  `json:"doc_id"`
	DocTitle  string  `json:"doc_title"`
	Page      int     `json:"page"`
	Note      string  `json:"note,omitzero"`
}

type MarketPoint struct {
	Date  string  `json:"date"`
	Value float64 `json:"value"`
}

type ToolMarket struct {
	Ref       string        `json:"ref"`
	Indicator string        `json:"indicator"`
	Points    []MarketPoint `json:"points"` // по возрастанию даты
}
