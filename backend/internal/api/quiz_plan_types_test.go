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

// seedScheduledWord inserts a word and puts it on the review schedule.
// InsertWord() always starts at repetitions 0 / no next_review_at, so the SM-2
// fields have to be written back through UpdateWord().
func seedScheduledWord(t *testing.T, s *Server, word string, reps, interval int, due time.Time) *db.Word {
	t.Helper()
	id, err := s.DB.InsertWord(&db.Word{
		Word: word, Reading: "よみ", Meaning: "mean", POS: "n",
		Language: "ja", Status: "active",
	})
	if err != nil {
		t.Fatalf("insert word %s: %v", word, err)
	}
	w, err := s.DB.GetWord(id)
	if err != nil {
		t.Fatalf("load word %s: %v", word, err)
	}
	w.Repetitions = reps
	w.Interval = interval
	w.NextReviewAt = &due
	if err := s.DB.UpdateWord(w); err != nil {
		t.Fatalf("schedule word %s: %v", word, err)
	}
	return w
}

// The daily plan must not reserve quota in a type none of today's cards can
// answer. Somebody with only recognition-stage words would otherwise be handed
// a plan that is mostly reading comprehension, and the session stalls the
// moment the answerable quota runs out.
func TestSessionPlanSkipsUnservableTypes(t *testing.T) {
	s := newTestServer(t)
	withJapaneseCourse(s)
	s.Config.Languages["ja"] = &config.LanguageConfig{QuestionTypes: []string{"choice", "reading_comp"}}
	s.Config.App.SessionTimeBudget = 40
	s.Config.App.DailyTarget = 12
	wireFakeAI(t, s)

	past := time.Now().Add(-48 * time.Hour)
	seedScheduledWord(t, s, "空", 1, 1, past)
	seedScheduledWord(t, s, "雨", 1, 1, past)

	s.ensureSessionPlan("ja")
	quotas := s.sessionBudget.planQuotas
	if _, ok := quotas["reading_comp"]; ok {
		t.Fatalf("plan reserved unservable reading_comp quota: %v", quotas)
	}
	if quotas["choice"] == 0 {
		t.Fatalf("plan left no answerable quota: %v", quotas)
	}
	total := 0
	for _, n := range quotas {
		total += n
	}
	if total != s.Config.App.DailyTarget {
		t.Fatalf("plan total = %d, want %d: %v", total, s.Config.App.DailyTarget, quotas)
	}
}

// Once a mature word (repetitions >= 4, interval > 14) is due, advanced types
// are genuinely answerable and must come back into the plan.
func TestSessionPlanKeepsServableAdvancedTypes(t *testing.T) {
	s := newTestServer(t)
	withJapaneseCourse(s)
	s.Config.Languages["ja"] = &config.LanguageConfig{QuestionTypes: []string{"choice", "reading_comp"}}
	s.Config.App.SessionTimeBudget = 40
	s.Config.App.DailyTarget = 12
	wireFakeAI(t, s)

	seedScheduledWord(t, s, "見る", 5, 30, time.Now().Add(-48*time.Hour))

	s.ensureSessionPlan("ja")
	if s.sessionBudget.planQuotas["reading_comp"] == 0 {
		t.Fatalf("mature word should allow reading_comp: %v", s.sessionBudget.planQuotas)
	}
}

func wireFakeAI(t *testing.T, s *Server) {
	t.Helper()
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
}
