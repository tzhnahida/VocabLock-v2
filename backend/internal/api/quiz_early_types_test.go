package api

import (
	"testing"

	"github.com/tzhnahida/VocabLock/internal/db"
	"github.com/tzhnahida/VocabLock/internal/engine"
)

func TestTypesForWordKeepsTypedAnswersAwayFromNewWords(t *testing.T) {
	available := []engine.QuestionType{
		engine.TypeChoice, engine.TypeFill, engine.TypeSpelling,
		engine.TypeReadWord, engine.TypeMeaning, engine.TypePronounce,
	}
	fresh := &db.Word{Repetitions: 0, Interval: 0}
	got := typesForWord(fresh, available)
	want := map[engine.QuestionType]bool{engine.TypeChoice: true, engine.TypePronounce: true}
	if len(got) != len(want) {
		t.Fatalf("new word types = %v, want only choice and pronounce", got)
	}
	for _, qt := range got {
		if !want[qt] {
			t.Errorf("new word was offered %s, which needs a Japanese IME", qt)
		}
	}
}

func TestTypesForWordReopensTypedAnswersWhenMature(t *testing.T) {
	available := []engine.QuestionType{
		engine.TypeChoice, engine.TypeFill, engine.TypeSpelling,
		engine.TypeReadWord, engine.TypeMeaning, engine.TypePronounce,
	}
	mature := &db.Word{Repetitions: 5, Interval: 30}
	got := typesForWord(mature, available)
	if len(got) != len(available) {
		t.Fatalf("mature word types = %v, want all %v", got, available)
	}
}
