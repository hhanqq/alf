package mlapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPreviewClientContract(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/v1/preview" {
			t.Errorf("wrong request %s %s", r.Method, r.URL.Path)
		}
		var req CardPreviewRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
		}
		if req.RunID != 42 || req.MaxChars != 140 || req.News.Body != "Полный сохранённый текст." || req.Tools.Token != "log-only" {
			t.Errorf("wrong payload %+v", req)
		}
		json.NewEncoder(w).Encode(CardPreviewResponse{Status: "ready", Summary: "Банк сохранил ставку.", Quotes: []string{"сохранил"}, Model: "m", PromptVersion: CardPreviewPromptVersion})
	}))
	defer server.Close()
	out, err := NewClient(server.URL).Preview(context.Background(), CardPreviewRequest{RunID: 42, MaxChars: 140, News: ToolNews{Body: "Полный сохранённый текст."}, Tools: ToolsAccess{Token: "log-only"}})
	if err != nil || out.Status != "ready" || out.PromptVersion != CardPreviewPromptVersion {
		t.Fatalf("response %+v %v", out, err)
	}
}
