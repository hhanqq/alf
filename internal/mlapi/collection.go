package mlapi

import (
	"context"
	"encoding/json"
)

// CollectionSource is immutable server evidence, never client-provided text.
// Text contains the evidence itself; SourceID preserves primary publisher provenance.
type CollectionSource struct {
	NewsContent
	Ref      string  `json:"ref"`
	Kind     string  `json:"kind"`
	Title    string  `json:"title"`
	Text     string  `json:"text"`
	URL      string  `json:"url,omitempty"`
	Date     string  `json:"date,omitempty"`
	Page     int     `json:"page,omitempty"`
	Stale    bool    `json:"stale,omitempty"`
	Value    float64 `json:"value,omitempty"`
	SourceID string  `json:"source_id,omitempty"`
	StoryID  int64   `json:"story_id,omitempty"`
	NewsID   int64   `json:"news_id,omitempty"`
}

type CollectionItem struct {
	StoryID int64    `json:"story_id"`
	Title   string   `json:"title"`
	Insight *Insight `json:"insight,omitempty"`
}

type CollectionProfile struct {
	Text     string          `json:"text"`
	Features json.RawMessage `json:"features"`
}

type CollectionRequest struct {
	ProductRules map[string]string           `json:"product_rules,omitempty"`
	RunID        int64                       `json:"run_id"`
	CompanyID    string                      `json:"company_id"`
	UserRole     string                      `json:"user_role"`
	Question     string                      `json:"question"`
	History      []ChatMessage               `json:"history"`
	Items        []CollectionItem            `json:"items"`
	Sources      map[string]CollectionSource `json:"sources"`
	Profile      CollectionProfile           `json:"profile"`
	Tools        ToolsAccess                 `json:"tools"`
}

type CollectionResponse struct {
	Model string `json:"model,omitempty"`
	ChatResponse
	Summary       []Claim  `json:"summary"`
	Connections   []Claim  `json:"connections"`
	Risks         []Claim  `json:"risks"`
	Opportunities []Claim  `json:"opportunities"`
	Actions       []Claim  `json:"actions"`
	Limitations   []string `json:"limitations"`
}

func (c *Client) Collection(ctx context.Context, req CollectionRequest) (CollectionResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeouts.Chat)
	defer cancel()
	var out CollectionResponse
	err := c.postJSON(ctx, "/v1/collection", req, &out)
	return out, err
}
