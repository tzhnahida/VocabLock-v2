package api

import (
	"strings"
	"unicode"

	"github.com/tzhnahida/VocabLock/internal/db"
	"github.com/tzhnahida/VocabLock/internal/log"
)

// normalizeGrammarTitle builds a comparison key so the same grammar point is
// not inserted twice with cosmetic differences: full-width/half-width tildes,
// whitespace, punctuation, or ASCII case. The visible title is left untouched.
func normalizeGrammarTitle(title string) string {
	s := strings.TrimSpace(title)
	if s == "" {
		return ""
	}
	s = strings.NewReplacer("～", "〜", "~", "〜", "　", " ").Replace(s)
	// "〜たい" and "たい" are the same grammar point; the leading attachment
	// marker is presentation, not part of the name.
	s = strings.TrimLeft(s, "〜")

	var b strings.Builder
	for _, r := range s {
		if unicode.IsSpace(r) {
			continue
		}
		if strings.ContainsRune("（）()「」『』【】[]{}:：,，、。．.！!？?・·—–-", r) {
			continue
		}
		b.WriteRune(unicode.ToLower(r))
	}
	return b.String()
}

// grammarTitleTakenLocked checks all grammar points for the language, not just
// the first page shown in the library. The caller must hold grammarTitleMu.
func (s *Server) grammarTitleTakenLocked(lang, title string, exceptID int64) bool {
	if s.DB == nil {
		return false
	}
	key := normalizeGrammarTitle(title)
	if key == "" {
		return false
	}
	points, _, err := s.DB.ListGrammarPoints(lang, 100000, 0)
	if err != nil {
		log.Warn("grammar", "dedupe lookup failed: %v", err)
		return false
	}
	for _, p := range points {
		if p.ID == exceptID {
			continue
		}
		if normalizeGrammarTitle(p.Title) == key {
			return true
		}
	}
	return false
}

func (s *Server) grammarTitleTaken(lang, title string) bool {
	s.grammarTitleMu.Lock()
	defer s.grammarTitleMu.Unlock()
	return s.grammarTitleTakenLocked(lang, title, 0)
}

func (s *Server) grammarTitleTakenExcept(lang, title string, exceptID int64) bool {
	s.grammarTitleMu.Lock()
	defer s.grammarTitleMu.Unlock()
	return s.grammarTitleTakenLocked(lang, title, exceptID)
}

// insertGrammarPointUnique checks and inserts in one critical section so two
// callers (startup catch-up, session completion, or the library button) cannot
// both pass the check and insert the same title.
func (s *Server) insertGrammarPointUnique(gp *db.GrammarPoint) (int64, bool, error) {
	s.grammarTitleMu.Lock()
	defer s.grammarTitleMu.Unlock()
	if s.grammarTitleTakenLocked(gp.Language, gp.Title, 0) {
		return 0, false, nil
	}
	id, err := s.DB.InsertGrammarPoint(gp)
	if err != nil {
		return 0, false, err
	}
	return id, true, nil
}
