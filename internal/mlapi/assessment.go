package mlapi

import (
	"context"
	"errors"
	"time"
)

// QuickClaim is a preliminary model inference with a literal fragment of the current news.
type QuickClaim struct {
	Claim
	NewsQuote string `json:"news_quote"`
}

type AssessmentItem struct {
	StoryID   int64         `json:"story_id"`
	News      ToolNews      `json:"news"`
	Relevance ToolRelevance `json:"relevance"`
}

type AssessmentRequest struct {
	RunID     int64            `json:"run_id"`
	CompanyID string           `json:"company_id"`
	UserRole  string           `json:"user_role"`
	Profile   ToolProfile      `json:"profile"`
	Items     []AssessmentItem `json:"items"`
	Tools     ToolsAccess      `json:"tools"`
}

// RelationBasis binds the company relationship to literal news and profile evidence.
type RelationBasis struct {
	QuickClaim
	FeatureQuote string `json:"feature_quote"`
}

type QuickAssessment struct {
	RelationStatus    string          `json:"relation_status"`
	RelationBasis     []RelationBasis `json:"relation_basis"`
	Uncertainty       string          `json:"uncertainty"`
	MissingConditions []string        `json:"missing_conditions"`
	StoryID           int64           `json:"story_id"`
	Tone              string          `json:"tone"`
	Reason            string          `json:"reason"`
	Risks             []QuickClaim    `json:"risks"`
	Opportunities     []QuickClaim    `json:"opportunities"`
	Model             string          `json:"model"`
	PromptVersion     string          `json:"prompt_version"`
}

type AssessmentResponse struct {
	Results []QuickAssessment `json:"results"`
}

// Assess makes one bounded request for at most twelve preliminary assessments.
func (c *Client) Assess(ctx context.Context, req AssessmentRequest) (AssessmentResponse, error) {
	if len(req.Items) == 0 || len(req.Items) > 12 {
		return AssessmentResponse{}, errors.New("assessment batch must contain 1..12 items")
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	var out AssessmentResponse
	err := c.postJSON(ctx, "/v1/assess", req, &out)
	return out, err
}
