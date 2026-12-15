package api

import (
	"net/http"

	"github.com/tzhnahida/VocabLock/internal/clock"
	"github.com/tzhnahida/VocabLock/internal/db"
	"github.com/tzhnahida/VocabLock/internal/engine"
)

// ensureWordVariants derives the Japanese forms for one word and persists them
// so each form has a stable SM-2 row. It is idempotent: a form that already
// exists keeps its repetitions, interval and introduced_at.
func (s *Server) ensureWordVariants(word *db.Word) ([]*db.WordVariant, error) {
	if s.DB == nil || word == nil {
		return nil, nil
	}
	forms := engine.JapaneseInflections(word.Word, word.Reading, word.POS)
	if len(forms) == 0 {
		return nil, nil
	}
	out := make([]*db.WordVariant, 0, len(forms))
	for _, f := range forms {
		v := &db.WordVariant{
			WordID:   word.ID,
			Language: word.Language,
			FormKey:  f.Key,
			Form:     f.Form,
			Reading:  f.Reading,
		}
		id, err := s.DB.UpsertWordVariant(v)
		if err != nil {
			return out, err
		}
		v.ID = id
		out = append(out, v)
	}
	return out, nil
}

// variantStudyCard is the form lesson for one word. The card shows every
// derived form together; the learner advances it once, which marks all forms
// as taught and makes them eligible for the inflection question.
func (s *Server) variantStudyCard(word *db.Word, variants []*db.WordVariant, explLang string) map[string]interface{} {
	forms := make([]map[string]interface{}, 0, len(variants))
	for _, v := range variants {
		forms = append(forms, map[string]interface{}{
			"id":      v.ID,
			"key":     v.FormKey,
			"label":   engine.InflectionLabel(v.FormKey, explLang),
			"form":    v.Form,
			"reading": v.Reading,
		})
	}
	return map[string]interface{}{
		"word_id": word.ID,
		"word":    word.Word,
		"reading": word.Reading,
		"meaning": displayMeaning(word),
		"pos":     displayPOS(word),
		"forms":   forms,
	}
}

// handleQuizStudyIntroduce records that the learner actually advanced a study
// card. Grammar must not be quizzed before this call, and variant forms are
// quizzed only after their word's card was advanced.
func (s *Server) handleQuizStudyIntroduce(w http.ResponseWriter, r *http.Request) {
	if s.DB == nil {
		writeError(w, 500, "database not available")
		return
	}
	var req struct {
		GrammarIDs []int64 `json:"grammar_ids"`
		WordIDs    []int64 `json:"word_ids"`
	}
	if err := readJSON(r, &req); err != nil {
		writeError(w, 400, "invalid request body")
		return
	}
	at := clock.Now().Format("2006-01-02 15:04:05")
	if len(req.GrammarIDs) > 0 {
		if err := s.DB.MarkGrammarIntroduced(req.GrammarIDs, at); err != nil {
			writeError(w, 500, "mark grammar introduced: "+err.Error())
			return
		}
	}
	for _, id := range req.WordIDs {
		if err := s.DB.MarkVariantsIntroduced(id, at); err != nil {
			writeError(w, 500, "mark variants introduced: "+err.Error())
			return
		}
	}
	writeJSON(w, map[string]interface{}{"ok": true})
}
