package mlapi

import (
	"context"
	"time"
)

// Research searches the connected publication corpus by meaning; it is not an open-web search.
type ResearchRequest struct {
	RunID int64       `json:"run_id"`
	Query string      `json:"query"`
	Limit int         `json:"limit"`
	Tools ToolsAccess `json:"tools"`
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
type ResearchResponse struct {
	Matches   []ResearchMatch `json:"matches"`
	Ambiguous bool            `json:"ambiguous"`
	Model     string          `json:"model"`
}

func (c *Client) Research(ctx context.Context, req ResearchRequest) (ResearchResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	var out ResearchResponse
	err := c.postJSON(ctx, "/v1/research", req, &out)
	return out, err
}
