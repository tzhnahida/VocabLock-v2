package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestGrammarMilestoneTarget(t *testing.T) {
	cases := []struct {
		studied, every, batch, want int
	}{
		{0, 20, 2, 2},
		{19, 20, 2, 2},
		{20, 20, 2, 4},
		{39, 20, 2, 4},
		{40, 20, 2, 6},
		{108, 20, 2, 12},
		{20, 20, 0, 4}, // zero batch falls back to two
	}
	for _, tc := range cases {
		if got := grammarMilestoneTarget(tc.studied, tc.every, tc.batch); got != tc.want {
			t.Errorf("grammarMilestoneTarget(%d,%d,%d) = %d, want %d", tc.studied, tc.every, tc.batch, got, tc.want)
		}
	}
}

func TestGrammarMilestoneAdd(t *testing.T) {
	cases := []struct {
		target, current, want int
	}{
		{12, 2, 5},  // far behind: catch up faster than one batch
		{12, 9, 3},  // close the remaining gap
		{12, 10, 2}, // exactly one batch left
		{4, 2, 2},   // first milestone: one batch
		{2, 2, 0},   // already at target
		{2, 3, 0},   // user-added grammar exceeds target
	}
	for _, tc := range cases {
		if got := grammarMilestoneAdd(tc.target, tc.current); got != tc.want {
			t.Errorf("grammarMilestoneAdd(%d,%d) = %d, want %d", tc.target, tc.current, got, tc.want)
		}
	}
}

// A completed session is the point where grammar should catch up with the
// vocabulary the learner has actually studied. The AI call must be fired, not
// awaited, and the point must eventually land in the library.
func TestQuizCompleteGrowsGrammarAtMilestone(t *testing.T) {
	s := newTestServer(t)
	withJapaneseCourse(s)
	s.Config.Languages["ja"].QuestionTypes = []string{"choice", "fill", "grammar"}
	s.Config.App.GrammarUnlockEvery = 20
	s.Config.App.GrammarUnlockBatch = 2

	for i := 0; i < 20; i++ {
		seedScheduledWord(t, s, fmt.Sprintf("語%02d", i), 1, 1, time.Now().Add(-time.Hour))
	}

	ai := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"choices": []map[string]interface{}{
				{"message": map[string]string{
					"role":    "assistant",
					"content": `{"grammar_points":["ます形"],"explanation":"礼貌体","example":"食べます"}`,
				}},
			},
			"usage": map[string]int{"prompt_tokens": 1, "completion_tokens": 1},
		})
	}))
	t.Cleanup(ai.Close)
	s.Config.App.AI.BaseURL = ai.URL
	s.Config.App.AI.APIKey = "test-key"
	s.Config.App.AI.Model = "fake-model"
	s.WireAI()

	completeSession(t, s)

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if s.grammarPointCount("ja") >= 1 {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("session completion did not add a grammar point at the 20-word milestone")
}
