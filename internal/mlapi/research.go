package mlapi

import (
	"context"
	"time"
)

// Research ищет публикацию по описанию пользователя: в подключённом корпусе и, если WebSearch, в открытом вебе
// через инструменты web_search и fetch_page. Описание пользователя — не факт, а поисковый запрос.
type ResearchRequest struct {
	RunID     int64       `json:"run_id"`
	Query     string      `json:"query"`
	Limit     int         `json:"limit"`
	WebSearch bool        `json:"web_search"` // веб-поиск подключён: ML может вызывать web_search и fetch_page
	Tools     ToolsAccess `json:"tools"`
}
type ResearchNews struct {
	ID          int64     `json:"id"`
	StoryID     int64     `json:"story_id"`
	Title       string    `json:"title"`
	Summary     string    `json:"summary"`
	Source      string    `json:"source"`
	URL         string    `json:"url"`
	PublishedAt time.Time `json:"published_at"`
}
type NewsCorpus struct {
	Version string         `json:"version"`
	Items   []ResearchNews `json:"items"`
}
type ResearchMatch struct {
	NewsID  int64   `json:"news_id"`
	StoryID int64   `json:"story_id"`
	Score   float64 `json:"score"`
}

// WebCandidate — публикация из веб-выдачи, оценённая ML. Backend принимает только ссылки из выдачи
// web_search этого запуска; заголовок, источник и дату берёт из выдачи, а не из ответа ML.
type WebCandidate struct {
	URL     string `json:"url"`
	Verdict string `json:"verdict"` // match — то самое событие, related — похожее или другое событие, unrelated — не о том
	Reason  string `json:"reason"`  // коротко: почему подходит или нет (дата, статус сообщения, первоисточник)
}

// Итог веб-поиска.
const (
	OutcomeConfirmed    = "confirmed"     // событие определено однозначно
	OutcomeAmbiguous    = "ambiguous"     // несколько существенно разных событий: нужен выбор
	OutcomeNotConfirmed = "not_confirmed" // по найденным источникам подтвердить не удалось
)

// ResearchResponse: без web_candidates и outcome (ML до веб-поиска) — прежний поиск по корпусу.
type ResearchResponse struct {
	Matches       []ResearchMatch `json:"matches"`
	Ambiguous     bool            `json:"ambiguous"`
	Model         string          `json:"model"`
	WebCandidates []WebCandidate  `json:"web_candidates,omitzero"`
	Outcome       string          `json:"outcome,omitzero"`
}

func (c *Client) Research(ctx context.Context, req ResearchRequest) (ResearchResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeouts.Research)
	defer cancel()
	var out ResearchResponse
	err := c.postJSON(ctx, "/v1/research", req, &out)
	return out, err
}
