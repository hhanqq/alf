package pipeline

import (
	"log/slog"
	"slices"
	"testing"

	"alf/internal/mlapi"
)

// Existing deployed feed contexts keep their codes; ML accepts both role dialects.
func TestRankRequestsBackendRoleCodes(t *testing.T) {
	want := []string{"owner", "ceo", "cfo", "chief_accountant", "treasurer", "commercial", "procurement", "logistics_head", "foreign_trade", "hr", "c_level", "other", "commercial_director", "procurement_head", "foreign_trade_head", "hr_director"}
	ml := rankFunc(func(req mlapi.RankRequest) mlapi.RankResponse {
		if !slices.Equal(req.Roles, want) {
			t.Errorf("backend role dialect lost: got %v, want %v", req.Roles, want)
		}
		return mlapi.RankResponse{Results: []mlapi.RankResult{{NewsID: 1, Status: mlapi.RankRanked}}}
	})
	p := New(DefaultConfig(), nil, ml, slog.New(slog.DiscardHandler))
	if _, err := p.rank(t.Context(), []item{{RankNews: mlapi.RankNews{NewsItem: mlapi.NewsItem{ID: 1}}}}, nil); err != nil {
		t.Fatal(err)
	}
}
