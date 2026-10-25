package mlstub

import (
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"alf/internal/mlapi"
	"github.com/pgvector/pgvector-go"
)

func scoredNewsVector(score float64) pgvector.Vector {
	return pgvector.NewVector([]float32{float32(math.Sqrt(1 - score*score)), 0, float32(score), 0})
}
func TestNewsResearchRankingRequiresClearMatch(t *testing.T) {
	for _, test := range []struct {
		name      string
		scores    []float64
		query     string
		ambiguous bool
		count     int
	}{
		{"weak", []float64{.8}, "Описание новости своими словами", true, 1},
		{"strong", []float64{.92, .8}, "Описание новости своими словами", false, 2},
		{"close", []float64{.92, .915}, "Описание новости своими словами", true, 2},
		{"none", []float64{.6}, "Описание новости своими словами", true, 0},
		{"exact", []float64{.8, .8}, "Первая публикация", false, 2},
	} {
		t.Run(test.name, func(t *testing.T) {
			search := NewNewsSearch(&fakeEmbedder{})
			search.checked = time.Now()
			search.items = []mlapi.ResearchNews{}
			for i, score := range test.scores {
				title := "Другая публикация"
				if i == 0 {
					title = "Первая публикация"
				}
				search.items = append(search.items, mlapi.ResearchNews{ID: int64(i + 1), StoryID: int64(i + 1), Title: title})
				search.vecs = append(search.vecs, scoredNewsVector(score))
			}
			got, err := search.Find(t.Context(), nil, test.query, 3)
			if err != nil || got.Ambiguous != test.ambiguous || len(got.Matches) != test.count {
				t.Fatalf("got=%+v err=%v", got, err)
			}
		})
	}
}
func TestNewsResearchDeduplicatesStoriesAndCachesCorpus(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		json.NewEncoder(w).Encode(mlapi.NewsCorpus{Version: "v1", Items: []mlapi.ResearchNews{{ID: 1, StoryID: 1, Title: "Первая публикация"}, {ID: 2, StoryID: 1, Title: "Дубликат публикации"}, {ID: 3, StoryID: 2, Title: "Другой сюжет"}}})
	}))
	defer server.Close()
	emb := &fakeEmbedder{}
	search := NewNewsSearch(emb)
	tools := newTools(mlapi.ToolsAccess{BaseURL: server.URL})
	for i := 0; i < 2; i++ {
		got, err := search.Find(t.Context(), tools, "Описание новости своими словами", 3)
		if err != nil || len(got.Matches) != 2 || !got.Ambiguous {
			t.Fatalf("got=%+v err=%v", got, err)
		}
	}
	if calls != 1 || len(emb.texts) != 5 {
		t.Fatalf("cache missed corpus calls=%d embedded texts=%d", calls, len(emb.texts))
	}
	search.checked = time.Now().Add(-newsCorpusTTL - time.Second)
	if _, err := search.Find(t.Context(), tools, "Описание новости своими словами", 3); err != nil {
		t.Fatal(err)
	}
	if calls != 2 || len(emb.texts) != 6 {
		t.Fatalf("unchanged corpus reembedded calls=%d texts=%d", calls, len(emb.texts))
	}
}
