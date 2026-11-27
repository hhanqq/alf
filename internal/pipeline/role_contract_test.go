package pipeline

import (
	"log/slog"
	"slices"
	"testing"

	"alf/internal/mlapi"
)

// В ML уходят только действующие коды ролей: короткие коды первой версии переведены миграцией 00021.
func TestRankRequestsBackendRoleCodes(t *testing.T) {
	want := []string{"owner", "ceo", "cfo", "chief_accountant", "treasurer", "commercial_director", "procurement_head", "logistics_head", "foreign_trade_head", "hr_director", "c_level", "other"}
	ml := rankFunc(func(req mlapi.RankRequest) mlapi.RankResponse {
		if !slices.Equal(req.Roles, want) {
			t.Errorf("backend role dialect lost: got %v, want %v", req.Roles, want)
		}
		return mlapi.RankResponse{Results: []mlapi.RankResult{{NewsID: 1, Status: mlapi.RankRanked, Enrichment: mlapi.Enrichment{Relevant: true, Model: "m", PromptVersion: "rank-v5"}}}}
	})
	p := New(DefaultConfig(), nil, ml, slog.New(slog.DiscardHandler))
	if _, err := p.rank(t.Context(), []item{{RankNews: mlapi.RankNews{NewsItem: mlapi.NewsItem{ID: 1}}}}, nil); err != nil {
		t.Fatal(err)
	}
}
