package db

import (
	"testing"
	"time"
)

func TestGrammarStudyCardsGateQuizUntilIntroduced(t *testing.T) {
	d := openTestDB(t)

	id, err := d.InsertGrammarPoint(&GrammarPoint{
		Title: "て形", Explanation: "连接动作", Example: "食べて", Language: "ja", Source: "test",
	})
	if err != nil {
		t.Fatalf("insert grammar: %v", err)
	}
	// A newly generated point may already carry a future schedule; the study
	// card must make it due immediately.
	gp, err := d.GetGrammarPoint(id)
	if err != nil || gp == nil {
		t.Fatalf("get grammar: %v", err)
	}
	future := time.Now().Add(48 * time.Hour)
	gp.NextReviewAt = &future
	if err := d.UpdateGrammarPoint(gp); err != nil {
		t.Fatalf("schedule grammar: %v", err)
	}

	review, err := d.GetReviewGrammarPoints("ja", 10)
	if err != nil {
		t.Fatalf("review before intro: %v", err)
	}
	if len(review) != 0 {
		t.Fatalf("unintroduced grammar was quiz-ready: %d", len(review))
	}
	study, err := d.GetStudyGrammarPoints("ja", 10)
	if err != nil {
		t.Fatalf("study list: %v", err)
	}
	if len(study) != 1 || study[0].ID != id {
		t.Fatalf("study list = %#v, want grammar %d", study, id)
	}

	if err := d.MarkGrammarIntroduced([]int64{id}, "2000-01-01 00:00:00"); err != nil {
		t.Fatalf("mark introduced: %v", err)
	}
	study, _ = d.GetStudyGrammarPoints("ja", 10)
	if len(study) != 0 {
		t.Fatalf("introduced grammar still shown as new: %#v", study)
	}
	gp, _ = d.GetGrammarPoint(id)
	if gp == nil || gp.NextReviewAt != nil {
		t.Fatalf("introduced grammar kept a future due date: %#v", gp)
	}
	review, _ = d.GetReviewGrammarPoints("ja", 10)
	if len(review) != 1 || review[0].ID != id {
		t.Fatalf("introduced grammar not quiz-ready: %#v", review)
	}
}

func TestVariantIntroducedAndSM2SurviveResync(t *testing.T) {
	d := openTestDB(t)
	next := time.Now().Add(24 * time.Hour)
	wordID, err := d.InsertWord(&Word{
		Word: "待つ", Reading: "まつ", Meaning: "等待", POS: "v5t",
		Language: "ja", Status: "active", Source: "test",
	})
	if err != nil {
		t.Fatalf("insert word: %v", err)
	}
	word, _ := d.GetWord(wordID)
	word.Repetitions = 2
	word.Interval = 6
	word.NextReviewAt = &next
	if err := d.UpdateWord(word); err != nil {
		t.Fatalf("update word: %v", err)
	}

	forms := []struct{ key, form, reading string }{
		{"masu", "待ちます", "まちます"},
		{"te", "待って", "まって"},
		{"ta", "待った", "まった"},
	}
	ids := map[string]int64{}
	for _, f := range forms {
		id, err := d.UpsertWordVariant(&WordVariant{
			WordID: wordID, Language: "ja", FormKey: f.key, Form: f.form, Reading: f.reading,
		})
		if err != nil {
			t.Fatalf("upsert %s: %v", f.key, err)
		}
		ids[f.key] = id
	}

	quiz, _ := d.GetQuizVariants(wordID)
	if len(quiz) != 0 {
		t.Fatalf("unintroduced variants were quiz-ready: %d", len(quiz))
	}
	study, _ := d.GetVariantStudyWords("ja", 10)
	if len(study) != 1 || study[0].ID != wordID {
		t.Fatalf("variant study words = %#v", study)
	}

	if err := d.MarkVariantsIntroduced(wordID, "2000-01-01 00:00:00"); err != nil {
		t.Fatalf("mark variants: %v", err)
	}
	quiz, _ = d.GetQuizVariants(wordID)
	if len(quiz) != 3 {
		t.Fatalf("quiz variants after intro = %d, want 3", len(quiz))
	}
	study, _ = d.GetVariantStudyWords("ja", 10)
	if len(study) != 0 {
		t.Fatalf("introduced word still needs a form lesson: %#v", study)
	}

	// A reviewed form must not be asked again today.
	if _, err := d.InsertReviewLog(&ReviewLog{
		WordID: wordID, Language: "ja", SubjectType: "variant", SubjectID: ids["te"],
		QuestionType: "inflection", Correct: true, Score: 1,
	}); err != nil {
		t.Fatalf("review log: %v", err)
	}
	quiz, _ = d.GetQuizVariants(wordID)
	if len(quiz) != 2 {
		t.Fatalf("quiz variants after one review = %d, want 2", len(quiz))
	}

	// Updating SM-2 then re-syncing the text must keep the learned state.
	v, _ := d.GetWordVariant(ids["te"])
	v.Repetitions = 3
	v.Interval = 15
	v.EasinessFactor = 2.6
	if err := d.UpdateWordVariant(v); err != nil {
		t.Fatalf("update variant: %v", err)
	}
	if _, err := d.UpsertWordVariant(&WordVariant{
		WordID: wordID, Language: "ja", FormKey: "te", Form: "待って", Reading: "まって",
	}); err != nil {
		t.Fatalf("resync variant: %v", err)
	}
	got, _ := d.GetWordVariant(ids["te"])
	if got.ID != ids["te"] || got.Repetitions != 3 || got.Interval != 15 {
		t.Fatalf("resync reset SM-2: %#v", got)
	}
	if got.IntroducedAt == nil {
		t.Fatalf("resync reset introduced_at: %#v", got)
	}
}

func TestGetDueVariantsOnlyTaughtDueActive(t *testing.T) {
	d := openTestDB(t)
	future := time.Now().Add(48 * time.Hour)

	seed := func(wordText string) (int64, map[string]int64) {
		wordID, err := d.InsertWord(&Word{
			Word: wordText, Reading: wordText, Meaning: "test", POS: "v5t",
			Language: "ja", Status: "active", NextReviewAt: &future,
		})
		if err != nil {
			t.Fatalf("insert word %s: %v", wordText, err)
		}
		w, _ := d.GetWord(wordID)
		w.NextReviewAt = &future
		if err := d.UpdateWord(w); err != nil {
			t.Fatalf("schedule word %s: %v", wordText, err)
		}
		ids := map[string]int64{}
		for _, key := range []string{"te", "masu"} {
			id, err := d.UpsertWordVariant(&WordVariant{
				WordID: wordID, Language: "ja", FormKey: key, Form: wordText + key,
			})
			if err != nil {
				t.Fatalf("upsert %s/%s: %v", wordText, key, err)
			}
			ids[key] = id
		}
		return wordID, ids
	}

	// Taught and due.
	wordID, _ := seed("待つ")
	if err := d.MarkVariantsIntroduced(wordID, "2000-01-01 00:00:00"); err != nil {
		t.Fatalf("mark taught: %v", err)
	}

	// Taught but already answered today: excluded.
	reviewedWord, reviewed := seed("飲む")
	if err := d.MarkVariantsIntroduced(reviewedWord, "2000-01-01 00:00:00"); err != nil {
		t.Fatalf("mark reviewed: %v", err)
	}
	for _, id := range reviewed {
		if _, err := d.InsertReviewLog(&ReviewLog{
			WordID: reviewedWord, Language: "ja", SubjectType: "variant", SubjectID: id,
			QuestionType: "inflection", Correct: true, Score: 1,
		}); err != nil {
			t.Fatalf("review log: %v", err)
		}
	}

	// Taught but scheduled for the future: excluded.
	futureWord, futureVariant := seed("読む")
	if err := d.MarkVariantsIntroduced(futureWord, "2000-01-01 00:00:00"); err != nil {
		t.Fatalf("mark future: %v", err)
	}
	for _, id := range futureVariant {
		v, _ := d.GetWordVariant(id)
		v.NextReviewAt = &future
		if err := d.UpdateWordVariant(v); err != nil {
			t.Fatalf("schedule variant: %v", err)
		}
	}

	// Unintroduced: excluded.
	_, _ = seed("話す")

	got, err := d.GetDueVariants("ja", 20)
	if err != nil {
		t.Fatalf("due variants: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("due variants = %d, want 2 (the taught 待つ forms): %#v", len(got), got)
	}
	for _, v := range got {
		if v.WordID != wordID {
			t.Fatalf("unexpected due variant %#v", v)
		}
	}
	count, err := d.CountDueVariants("ja")
	if err != nil || count != 2 {
		t.Fatalf("count due variants = %d, err=%v, want 2", count, err)
	}
}
