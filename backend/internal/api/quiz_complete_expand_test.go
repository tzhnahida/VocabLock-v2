package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tzhnahida/VocabLock/internal/db"
)

// countingAI wires a fake AI endpoint and returns the number of chat calls it
// has served. The expansion prompt is never really answered — the test only
// checks that the request happens — so any well-formed reply is enough.
func countingAI(t *testing.T, s *Server) *int64 {
	t.Helper()
	var calls int64
	ai := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&calls, 1)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"choices": []map[string]interface{}{
				{"message": map[string]string{"role": "assistant", "content": `{"status":"ready","words":[]}`}},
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
	return &calls
}

// waitCalls blocks until at least want calls arrived or the deadline passes.
func waitCalls(t *testing.T, calls *int64, want int64) int64 {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if n := atomic.LoadInt64(calls); n >= want {
			return n
		}
		time.Sleep(20 * time.Millisecond)
	}
	return atomic.LoadInt64(calls)
}

func completeSession(t *testing.T, s *Server) {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/quiz/complete", nil)
	rec := httptest.NewRecorder()
	s.handleQuizComplete(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("complete: status %d body %s", rec.Code, rec.Body.String())
	}
}

// A finished session is the only moment the app can decide to grow the pool.
// When every word is already on the schedule (SessionCounts newWords == 0) the
// completion handler must pull the next batch, otherwise the learner's study
// cards stay empty forever and every session degenerates into pure review.
func TestQuizCompleteExpandsWhenNewWordsRunOut(t *testing.T) {
	s := newTestServer(t)
	withJapaneseCourse(s)
	s.Config.App.AutoExpandWords = true
	s.Config.App.ExpandBatchSize = 3
	s.Config.App.DailyTarget = 12
	calls := countingAI(t, s)

	// One word that is due today, and nothing unscheduled: the pool is "full"
	// from the planner's point of view, so session start would never expand.
	seedScheduledWord(t, s, "空", 1, 1, time.Now().Add(-48*time.Hour))
	if nw, _, _, _, err := s.DB.SessionCounts("ja"); err != nil || nw != 0 {
		t.Fatalf("setup: new words = %d err = %v, want 0", nw, err)
	}

	completeSession(t, s)

	if got := waitCalls(t, calls, 1); got < 1 {
		t.Fatal("session completion did not request new words for the next session")
	}
}

// If the pool still has unscheduled words, completion must not spend AI budget
// on another batch.
func TestQuizCompleteKeepsQuietWhenNewWordsRemain(t *testing.T) {
	s := newTestServer(t)
	withJapaneseCourse(s)
	s.Config.App.AutoExpandWords = true
	s.Config.App.ExpandBatchSize = 3
	calls := countingAI(t, s)

	seedScheduledWord(t, s, "雨", 1, 1, time.Now().Add(-48*time.Hour))
	if _, err := s.DB.InsertWord(&db.Word{
		Word: "山", Reading: "やま", Meaning: "mountain", POS: "n",
		Language: "ja", Status: "active",
	}); err != nil {
		t.Fatalf("insert unscheduled word: %v", err)
	}
	if nw, _, _, _, err := s.DB.SessionCounts("ja"); err != nil || nw != 1 {
		t.Fatalf("setup: new words = %d err = %v, want 1", nw, err)
	}

	completeSession(t, s)

	time.Sleep(300 * time.Millisecond)
	if n := atomic.LoadInt64(calls); n != 0 {
		t.Fatalf("completion expanded although %d new word(s) were waiting", n)
	}
}
