package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/tzhnahida/VocabLock/internal/config"
	"github.com/tzhnahida/VocabLock/internal/db"
)

// A plan can allocate questions to types that no due word can serve: reading
// and listening quota while every due word is still in the recognition stage
// (repetitions < 4). That stranded quota used to end the session early — the
// "9/12, 可用题目已结束, but Home still shows 7 due words" report — even though
// the plan had not been used up. The plan length is the contract: keep serving
// the cheapest type the word can actually answer.
func TestQuizNextServesPastStrandedQuota(t *testing.T) {
	s := newTestServer(t)
	withJapaneseCourse(s)
	s.Config.Languages["ja"] = &config.LanguageConfig{QuestionTypes: []string{"choice", "reading_comp"}}
	s.Config.App.SessionTimeBudget = 40
	s.Config.App.DailyTarget = 12
	s.Config.App.MaxSlowTypeRatio = 0

	// reading_comp needs an AI client to be a planned type at all.
	ai := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"choices": []map[string]interface{}{
				{"message": map[string]string{"role": "assistant", "content": `{"question":"q","options":["a","b"],"answer":"a"}`}},
			},
			"usage": map[string]int{"prompt_tokens": 1, "completion_tokens": 1},
		})
	}))
	t.Cleanup(ai.Close)
	s.Config.App.AI.BaseURL = ai.URL
	s.Config.App.AI.APIKey = "test-key"
	s.Config.App.AI.Model = "fake-model"
	s.WireAI()
	if s.AI() == nil {
		t.Fatal("fake AI client not wired")
	}

	past := time.Now().Add(-48 * time.Hour)
	for i, word := range []string{"空", "雨"} {
		id, err := s.DB.InsertWord(&db.Word{
			Word: word, Reading: "よみ", Meaning: "mean", POS: "n",
			Language: "ja", Status: "active", Repetitions: 1, Interval: 1,
			NextReviewAt: &past,
		})
		if err != nil {
			t.Fatalf("seed word %d: %v", i, err)
		}
		if _, err := s.DB.InsertReviewLog(&db.ReviewLog{
			WordID: id, Language: "ja", SubjectType: "word", SubjectID: id,
			QuestionType: "choice", UserAnswer: "x", ExpectedAnswer: "mean",
			Correct: true, Source: "exact",
		}); err != nil {
			t.Fatalf("seed log %d: %v", i, err)
		}
	}

	// The plan's quota sits almost entirely in reading_comp, which an
	// early-stage word cannot serve; the choice quota is already spent.
	s.sessionBudget.setTypeWeights(map[string]int{"choice": 1, "reading_comp": 9})

	rec, _ := newTestRequest(s, "GET", "/api/v1/quiz/next?language=ja", "")
	if rec.Code != 200 {
		t.Fatalf("next = %d %s", rec.Code, rec.Body.String())
	}
	payload := decodeJSON(t, rec)
	t.Logf("plan total=%d quotas=%v served=%v total=%d payload=%v",
		s.sessionBudget.plannedQuestions(), s.sessionBudget.planQuotas, s.sessionBudget.planServed, s.sessionBudget.servedCount(), payload)
	if payload["completed"] == true {
		t.Fatalf("session stopped with due words waiting and plan not used up: %v", payload)
	}
	if payload["id"] == nil {
		t.Fatalf("question payload has no id: %v", payload)
	}
}
