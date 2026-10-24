package mlstub

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/pgvector/pgvector-go"

	"alf/internal/mlapi"
	"alf/internal/profile"
)

// fakeEmbedder: тексты про ставку — один вектор, про футбол — ортогональный; считает тексты на входе.
type fakeEmbedder struct{ texts []string }

func (f *fakeEmbedder) vec(text string) pgvector.Vector {
	v := make([]float32, 4)
	switch t := strings.ToLower(text); {
	case strings.Contains(t, "ставк"):
		v[0] = 1
	case strings.Contains(t, "футбол"):
		v[1] = 1
	default:
		v[2] = 1
	}
	return pgvector.NewVector(v)
}

func (f *fakeEmbedder) Query(_ context.Context, texts ...string) ([]pgvector.Vector, error) {
	f.texts = append(f.texts, texts...)
	out := make([]pgvector.Vector, len(texts))
	for i, t := range texts {
		out[i] = f.vec(t)
	}
	return out, nil
}

func (f *fakeEmbedder) Passage(ctx context.Context, texts ...string) ([]pgvector.Vector, error) {
	return f.Query(ctx, texts...)
}

func borrower(t *testing.T) mlapi.RankProfile {
	raw, err := json.Marshal(profile.Features{CompanyID: "C1", Exposures: []profile.Exposure{
		{Factor: "key_rate", Weight: 1, Reasons: []string{"есть кредиты"}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	return mlapi.RankProfile{CompanyID: "C1", Hash: "h1", Text: "Компания с кредитами, чувствительна к ставке", Features: raw}
}

func TestRank(t *testing.T) {
	emb := &fakeEmbedder{}
	r := NewRanker(DefaultRankConfig(), emb)
	now := time.Now()
	news := func(id int64, title string, age time.Duration) mlapi.RankNews {
		return mlapi.RankNews{NewsItem: mlapi.NewsItem{ID: id, Title: title, Source: "demo", PublishedAt: now.Add(-age)}, Trust: 1}
	}
	req := mlapi.RankRequest{
		Profiles: []mlapi.RankProfile{borrower(t)},
		News: []mlapi.RankNews{
			news(1, "Банк России сохранил ключевую ставку на уровне 14%", 3*time.Hour),
			news(2, "ЦБ оставил ключевую ставку без изменений", time.Hour),
			news(3, "Сборная выиграла матч по футболу", time.Hour),
		},
	}
	resp, err := r.Rank(t.Context(), req)
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Results) != 3 {
		t.Fatalf("results = %+v", resp.Results)
	}
	first, dup, football := resp.Results[0], resp.Results[1], resp.Results[2]
	if first.Status != mlapi.RankRanked || first.DuplicateOf != 0 || !slices.Contains(first.Enrichment.Factors, "key_rate") {
		t.Errorf("first = %+v", first)
	}
	if dup.Status != mlapi.RankRanked || dup.DuplicateOf != 1 {
		t.Errorf("duplicate = %+v, want duplicate_of 1", dup)
	}
	if football.Status != mlapi.RankPrefiltered || len(football.Matches) != 0 ||
		!strings.HasPrefix(football.Enrichment.PromptVersion, "max_sim=") {
		t.Errorf("football = %+v, want prefiltered", football)
	}

	roles := map[string]bool{}
	for _, m := range first.Matches {
		if m.CompanyID != "C1" || m.Score <= 0 || m.Score > 1 || m.Score != m.Breakdown.Score ||
			len(m.Breakdown.Matched) == 0 || m.Breakdown.Matched[0].Factor != "key_rate" {
			t.Errorf("match = %+v", m)
		}
		roles[m.UserRole] = true
	}
	if !roles["treasurer"] || !roles["cfo"] {
		t.Errorf("roles in feed = %v", roles)
	}

	// Профиль с тем же хэшем не пересчитывается; пересчёт ленты с готовой разметкой не размечает и не ищет дубль.
	emb.texts = nil
	enr := first.Enrichment
	again := news(2, "ЦБ оставил ключевую ставку без изменений", time.Hour)
	again.Enrichment = &enr
	resp, err = r.Rank(t.Context(), mlapi.RankRequest{Profiles: req.Profiles, News: []mlapi.RankNews{again}})
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(emb.texts, req.Profiles[0].Text) {
		t.Error("profile with unchanged hash embedded again")
	}
	if got := resp.Results[0]; got.Status != mlapi.RankRanked || got.DuplicateOf != 0 || len(got.Matches) == 0 {
		t.Errorf("rescore result = %+v", got)
	}
}

// Поиск берёт корпус через Tool API один раз, фильтрует по фактору документа и сортирует по близости.
func TestSearchFind(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/analytics_corpus" || r.Header.Get("Authorization") != "Bearer tok" {
			http.Error(w, "unexpected "+r.URL.Path, http.StatusNotFound)
			return
		}
		calls++
		json.NewEncoder(w).Encode(mlapi.ToolCorpus{Version: "v1", Chunks: []mlapi.ToolChunk{ //nolint:errcheck
			{Ref: "chunk:1", DocTitle: "Ставка", DocFactors: []string{"key_rate"}, Content: "прогноз ставки 13,5%"},
			{Ref: "chunk:2", DocTitle: "Золото", DocFactors: []string{"metals"}, Content: "золото дорожает"},
		}})
	}))
	defer srv.Close()
	s := NewSearch(&fakeEmbedder{})
	tl := newTools(mlapi.ToolsAccess{BaseURL: srv.URL, Token: "tok"})

	got, err := s.Find(t.Context(), tl, "что со ставкой", "", 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Ref != "chunk:1" || got[0].Score <= got[1].Score {
		t.Errorf("found = %+v", got)
	}
	got, err = s.Find(t.Context(), tl, "что со ставкой", "metals", 2)
	if err != nil || len(got) != 1 || got[0].Ref != "chunk:2" {
		t.Errorf("factor filter = %+v, err %v", got, err)
	}
	if calls != 1 {
		t.Errorf("corpus fetched %d times, want 1 within TTL", calls)
	}
}
