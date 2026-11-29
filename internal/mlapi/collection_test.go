package mlapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestCollectionClientContract(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/v1/collection" {
			t.Errorf("request %s %s", r.Method, r.URL.Path)
		}
		var req CollectionRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
		}
		if req.RunID != 17 || req.UserRole != "cfo" || len(req.Items) != 2 || req.Sources["news:7"].SourceID != "rbc" || req.Sources["news:7"].Text != "Полный текст" {
			t.Errorf("request %+v", req)
		}
		json.NewEncoder(w).Encode(CollectionResponse{ChatResponse: ChatResponse{Model: "test", Answer: "Итог"}, Summary: []Claim{{Text: "Факт", Kind: KindFact, Sources: []string{"news:7"}}}})
	}))
	defer srv.Close()
	resp, err := NewClient(srv.URL).Collection(t.Context(), CollectionRequest{RunID: 17, UserRole: "cfo", Items: []CollectionItem{{StoryID: 1}, {StoryID: 2}}, Sources: map[string]CollectionSource{"news:7": {Ref: "news:7", Kind: "news", Text: "Полный текст", SourceID: "rbc"}}})
	if err != nil || resp.Model != "test" || resp.Answer != "Итог" || len(resp.Summary) != 1 {
		t.Fatalf("response %+v %v", resp, err)
	}
}

func TestCollectionClientTimeoutAndHTTPError(t *testing.T) {
	for _, timeout := range []bool{false, true} {
		t.Run(map[bool]string{false: "http", true: "timeout"}[timeout], func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if timeout {
					select {
					case <-r.Context().Done():
					case <-time.After(200 * time.Millisecond):
					}
					return
				}
				http.Error(w, "budget exhausted", 429)
			}))
			defer srv.Close()
			limits := DefaultTimeouts()
			limits.Chat = 20 * time.Millisecond
			_, err := NewClient(srv.URL, limits).Collection(t.Context(), CollectionRequest{})
			if err == nil {
				t.Fatal("expected error")
			}
		})
	}
}
