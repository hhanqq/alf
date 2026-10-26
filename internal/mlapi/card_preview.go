package mlapi

import (
	"context"
	"time"
)

const CardPreviewPromptVersion = "card-preview-v2"
const CardPreviewMaxChars = 140

type CardPreviewRequest struct {
	RunID    int64       `json:"run_id"`
	News     ToolNews    `json:"news"`
	MaxChars int         `json:"max_chars"`
	Tools    ToolsAccess `json:"tools"`
}

type CardPreviewResponse struct {
	Status        string   `json:"status"`
	Summary       string   `json:"summary"`
	Quotes        []string `json:"quotes"`
	Model         string   `json:"model"`
	PromptVersion string   `json:"prompt_version"`
}

// Preview only summarizes the supplied public source; it never requests an insight or downloads it.
func (c *Client) Preview(ctx context.Context, req CardPreviewRequest) (CardPreviewResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	var out CardPreviewResponse
	err := c.postJSON(ctx, "/v1/preview", req, &out)
	return out, err
}
