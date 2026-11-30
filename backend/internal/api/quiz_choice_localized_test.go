package api

import (
	"testing"
	"time"

	"github.com/tzhnahida/VocabLock/internal/config"
	"github.com/tzhnahida/VocabLock/internal/db"
)

// Multiple-choice options are rendered from displayMeaning(), so grading has to
// use the very same string. A dictionary row that carries an English gloss
// ("river") plus a localized detail ("河流、河") was served as a Chinese option
// but graded against "river": picking the visibly correct option was scored 0
// and pushed the word's SM-2 interval down.
func TestChoiceGradingMatchesLocalizedOption(t *testing.T) {
	s := newTestServer(t)
	withJapaneseCourse(s)
	s.Config.Languages["ja"] = &config.LanguageConfig{QuestionTypes: []string{"choice"}}

	id, err := s.DB.InsertWord(&db.Word{
		Word: "川", Reading: "かわ", Meaning: "river",
		Detail: `{"meaning":"河流、河"}`, POS: "n", Language: "ja", Status: "active",
	})
	if err != nil {
		t.Fatalf("seed: %v", err)
	}
	word, err := s.DB.GetWord(id)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	due := time.Now().Add(-48 * time.Hour)
	word.Repetitions = 1
	word.Interval = 1
	word.NextReviewAt = &due
	if err := s.DB.UpdateWord(word); err != nil {
		t.Fatalf("schedule: %v", err)
	}

	if rec, _ := newTestRequest(s, "POST", "/api/v1/quiz/session/start", `{}`); rec.Code != 200 {
		t.Fatalf("session start = %d %s", rec.Code, rec.Body.String())
	}
	rec, _ := newTestRequest(s, "GET", "/api/v1/quiz/next?language=ja", "")
	if rec.Code != 200 {
		t.Fatalf("next = %d %s", rec.Code, rec.Body.String())
	}
	payload := decodeJSON(t, rec)
	if payload["completed"] == true {
		t.Fatalf("no question served: %v", payload)
	}
	if payload["type"] != "choice" {
		t.Fatalf("served type %v, want choice", payload["type"])
	}

	options, _ := payload["options"].([]interface{})
	var picked string
	for _, opt := range options {
		if s, ok := opt.(string); ok && s == "河流、河" {
			picked = s
		}
	}
	if picked == "" {
		t.Fatalf("localized option missing from %v", options)
	}

	rec, _ = newTestRequest(s, "POST", "/api/v1/quiz/submit", submitBody(t, map[string]interface{}{
		"question_id":   payload["id"],
		"subject_type":  "word",
		"subject_id":    payload["subject_id"],
		"question_type": "choice",
		"answer":        picked,
	}))
	if rec.Code != 200 {
		t.Fatalf("submit = %d %s", rec.Code, rec.Body.String())
	}
	got := decodeJSON(t, rec)
	if got["correct"] != true {
		t.Fatalf("picking the served correct option was graded wrong: %s", rec.Body.String())
	}
	// The response only echoes expected_answer when the pick was wrong, so the
	// localized key is asserted through the option list above and the score.
	if ea, ok := got["expected_answer"].(string); ok && ea != "河流、河" {
		t.Fatalf("expected_answer = %q, want the localized option", ea)
	}
}
