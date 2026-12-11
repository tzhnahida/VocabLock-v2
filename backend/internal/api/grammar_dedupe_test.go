package api

import (
	"testing"

	"github.com/tzhnahida/VocabLock/internal/db"
)

func TestNormalizeGrammarTitle(t *testing.T) {
	same := [][2]string{
		{"〜たい", "～たい"},
		{"～たい", "~たい"},
		{"~たい", "たい"},
		{"ます形 (polite)", "ます形（polite）"},
		{"N5: ます形", "N5：ます形"},
		{"　〜たい　", "たい"},
	}
	for _, pair := range same {
		if got, want := normalizeGrammarTitle(pair[0]), normalizeGrammarTitle(pair[1]); got != want {
			t.Errorf("normalizeGrammarTitle(%q)=%q, normalizeGrammarTitle(%q)=%q, want equal", pair[0], got, pair[1], want)
		}
	}

	if got := normalizeGrammarTitle(""); got != "" {
		t.Errorf("normalizeGrammarTitle(empty) = %q, want empty", got)
	}
	if normalizeGrammarTitle("ます形（礼貌体）") == normalizeGrammarTitle("ます形") {
		t.Error("different grammar point glosses must not collapse to the same key")
	}
}

func TestInsertGrammarPointUniqueRejectsCosmeticDuplicate(t *testing.T) {
	s := newTestServer(t)

	first := &db.GrammarPoint{Title: "〜たい", Language: "ja", Source: "ai_expansion"}
	id, ok, err := s.insertGrammarPointUnique(first)
	if err != nil || !ok || id == 0 {
		t.Fatalf("first insert: id=%d ok=%v err=%v", id, ok, err)
	}

	dup := &db.GrammarPoint{Title: "～たい", Language: "ja", Source: "ai_expansion"}
	if _, ok, err := s.insertGrammarPointUnique(dup); err != nil || ok {
		t.Fatalf("cosmetic duplicate insert: ok=%v err=%v, want skipped", ok, err)
	}

	other := &db.GrammarPoint{Title: "ます形", Language: "ja", Source: "ai_expansion"}
	if _, ok, err := s.insertGrammarPointUnique(other); err != nil || !ok {
		t.Fatalf("distinct insert: ok=%v err=%v, want inserted", ok, err)
	}
}
