package api

import (
	"testing"
	"time"

	"github.com/tzhnahida/VocabLock/internal/clock"
	"github.com/tzhnahida/VocabLock/internal/db"
	"github.com/tzhnahida/VocabLock/internal/engine"
)

func TestSubmitInflectionUpdatesVariantSM2(t *testing.T) {
	s := newTestServer(t)
	withJapaneseCourse(s)
	s.Config.Languages["ja"].QuestionTypes = []string{"choice", "inflection"}
	s.Config.App.DailyTarget = 5
	s.Config.App.SessionTimeBudget = 10

	past := clock.Now().Add(-time.Hour)
	wordID, err := s.DB.InsertWord(&db.Word{
		Word: "待つ", Reading: "まつ", Meaning: "等待", POS: "v5t",
		Language: "ja", Status: "active", NextReviewAt: &past,
	})
	if err != nil {
		t.Fatalf("seed word: %v", err)
	}
	word, _ := s.DB.GetWord(wordID)
	word.Repetitions = 2
	word.Interval = 6
	word.NextReviewAt = &past
	if err := s.DB.UpdateWord(word); err != nil {
		t.Fatalf("update word: %v", err)
	}
	variantID, err := s.DB.UpsertWordVariant(&db.WordVariant{
		WordID: wordID, Language: "ja", FormKey: "te", Form: "待って", Reading: "まって",
	})
	if err != nil {
		t.Fatalf("seed variant: %v", err)
	}
	if err := s.DB.MarkVariantsIntroduced(wordID, "2000-01-01 00:00:00"); err != nil {
		t.Fatalf("mark variants: %v", err)
	}

	qid := engine.QuestionID("variant", engine.TypeInflection, variantID)
	s.cacheQuestion(&engine.Question{
		ID: qid, Type: engine.TypeInflection, SubjectType: "variant", SubjectID: variantID,
		Prompt: "选择正确的词形: て形", Options: []string{"待って", "待ちます"}, Answer: "待って",
		SubjectWord: "待つ", SubjectReading: "まつ", SubjectMeaning: "等待", FormLabel: "て形",
	})

	rec, _ := newTestRequest(s, "POST", "/api/v1/quiz/submit", submitBody(t, map[string]interface{}{
		"question_id": qid, "subject_type": "variant", "subject_id": variantID,
		"question_type": "inflection", "answer": "待って",
	}))
	if rec.Code != 200 {
		t.Fatalf("submit = %d %s", rec.Code, rec.Body.String())
	}
	body := decodeJSON(t, rec)
	if body["correct"] != true {
		t.Fatalf("correct = %v, body=%v", body["correct"], body)
	}
	if body["next_review_at"] == nil {
		t.Fatalf("variant answer did not schedule a review: %v", body)
	}

	v, err := s.DB.GetWordVariant(variantID)
	if err != nil || v == nil {
		t.Fatalf("reload variant: %v", err)
	}
	if v.Repetitions != 1 || v.NextReviewAt == nil || v.IntroducedAt == nil {
		t.Fatalf("variant SM-2 not advanced: %#v", v)
	}
	logs, err := s.DB.GetReviewLogs("variant", variantID, 5)
	if err != nil || len(logs) != 1 {
		t.Fatalf("variant review log = %d, err=%v", len(logs), err)
	}
	if logs[0].QuestionType != "inflection" || logs[0].WordID != wordID {
		t.Fatalf("log = %#v", logs[0])
	}
}

func TestServesDueVariantWhenBaseWordIsNotDue(t *testing.T) {
	s := newTestServer(t)
	withJapaneseCourse(s)
	s.Config.Languages["ja"].QuestionTypes = []string{"choice", "inflection"}
	s.Config.App.DailyTarget = 5
	s.Config.App.SessionTimeBudget = 10

	future := clock.Now().Add(48 * time.Hour)
	wordID, err := s.DB.InsertWord(&db.Word{
		Word: "待つ", Reading: "まつ", Meaning: "等待", POS: "v5t",
		Language: "ja", Status: "active", NextReviewAt: &future,
	})
	if err != nil {
		t.Fatalf("seed word: %v", err)
	}
	word, _ := s.DB.GetWord(wordID)
	word.Repetitions = 2
	word.Interval = 6
	word.NextReviewAt = &future
	if err := s.DB.UpdateWord(word); err != nil {
		t.Fatalf("update word: %v", err)
	}
	for _, f := range []struct{ key, form, reading string }{
		{"te", "待って", "まって"},
		{"masu", "待ちます", "まちます"},
	} {
		if _, err := s.DB.UpsertWordVariant(&db.WordVariant{
			WordID: wordID, Language: "ja", FormKey: f.key, Form: f.form, Reading: f.reading,
		}); err != nil {
			t.Fatalf("seed variant %s: %v", f.key, err)
		}
	}
	if err := s.DB.MarkVariantsIntroduced(wordID, "2000-01-01 00:00:00"); err != nil {
		t.Fatalf("mark variants: %v", err)
	}

	// The base word is not due, so only the due forms can produce a question.
	rec, _ := newTestRequest(s, "POST", "/api/v1/quiz/session/start", "")
	if rec.Code != 200 {
		t.Fatalf("session start = %d %s", rec.Code, rec.Body.String())
	}
	rec, _ = newTestRequest(s, "GET", "/api/v1/quiz/next", "")
	if rec.Code != 200 {
		t.Fatalf("next = %d %s", rec.Code, rec.Body.String())
	}
	body := decodeJSON(t, rec)
	if body["type"] != "inflection" {
		t.Fatalf("type = %v, want inflection (body %v)", body["type"], body)
	}
	if body["subject_type"] != "variant" {
		t.Fatalf("subject_type = %v, want variant", body["subject_type"])
	}

	answer := "待って"
	if body["subject_id"].(float64) == 0 {
		t.Fatalf("missing subject_id: %v", body)
	}
	rec, _ = newTestRequest(s, "POST", "/api/v1/quiz/submit", submitBody(t, map[string]interface{}{
		"question_id": body["question_id"], "subject_type": "variant", "subject_id": body["subject_id"],
		"question_type": "inflection", "answer": answer,
	}))
	if rec.Code != 200 {
		t.Fatalf("submit = %d %s", rec.Code, rec.Body.String())
	}
	res := decodeJSON(t, rec)
	if res["correct"] != true {
		t.Fatalf("correct = %v, body=%v", res["correct"], res)
	}
}
