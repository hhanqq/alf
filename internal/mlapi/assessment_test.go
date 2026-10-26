package mlapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestAssessSendsOneBatchAndRejectsOversize(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		var req AssessmentRequest
		if r.URL.Path != "/v1/assess" || json.NewDecoder(r.Body).Decode(&req) != nil || len(req.Items) != 2 || req.UserRole != "cfo" {
			t.Errorf("unexpected batch: %s %+v", r.URL.Path, req)
		}
		json.NewEncoder(w).Encode(AssessmentResponse{Results: []QuickAssessment{{StoryID: 1, Tone: "unknown"}, {StoryID: 2, Tone: "unknown"}}})
	}))
	defer server.Close()
	client := NewClient(server.URL)
	resp, err := client.Assess(t.Context(), AssessmentRequest{CompanyID: "C1", UserRole: "cfo", Items: []AssessmentItem{{StoryID: 1}, {StoryID: 2}}})
	if err != nil || len(resp.Results) != 2 || calls.Load() != 1 {
		t.Fatalf("response=%+v calls=%d err=%v", resp, calls.Load(), err)
	}
	for _, n := range []int{0, 13} {
		if _, err := client.Assess(t.Context(), AssessmentRequest{Items: make([]AssessmentItem, n)}); err == nil {
			t.Errorf("accepted %d items", n)
		}
	}
	if calls.Load() != 1 {
		t.Errorf("invalid batch reached ML: %d calls", calls.Load())
	}
}
