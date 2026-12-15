package api

import (
	"context"
	"sort"
	"time"

	"github.com/tzhnahida/VocabLock/internal/db"
	"github.com/tzhnahida/VocabLock/internal/engine"
	"github.com/tzhnahida/VocabLock/internal/log"
)

// prefetchQuestionKey names a generated question by the material it tests.
// The engine's question IDs are deterministic for a subject+type, so the live
// selection path can look up work that finished during the study cards.
func prefetchQuestionKey(subjectType string, qtype engine.QuestionType, subjectID int64) string {
	return engine.QuestionID(subjectType, qtype, subjectID)
}

func (s *Server) resetPrefetchedQuestions() {
	s.prefetchMu.Lock()
	defer s.prefetchMu.Unlock()
	// Invalidate work from an older session and cancel it so a new study phase
	// is never blocked by a prefetch that is still generating.
	s.prefetchGen++
	if s.prefetchCancel != nil {
		s.prefetchCancel()
		s.prefetchCancel = nil
	}
	s.prefetchRunning = false
	s.prefetchedQuestions = make(map[string]*engine.Question)
}

func (s *Server) storePrefetchedQuestion(q *engine.Question, gen int) {
	if q == nil {
		return
	}
	s.prefetchMu.Lock()
	defer s.prefetchMu.Unlock()
	if gen != s.prefetchGen {
		return
	}
	if len(s.prefetchedQuestions) >= 40 {
		// A session never needs this many; drop stale work rather than grow.
		s.prefetchedQuestions = make(map[string]*engine.Question)
	}
	s.prefetchedQuestions[prefetchQuestionKey(q.SubjectType, q.Type, q.SubjectID)] = q
}

// takePrefetchedQuestion consumes a matching pre-generated question. A miss is
// normal: the live plan can choose a different type for this subject.
func (s *Server) takePrefetchedQuestion(subjectType string, qtype engine.QuestionType, subjectID int64) *engine.Question {
	key := prefetchQuestionKey(subjectType, qtype, subjectID)
	s.prefetchMu.Lock()
	defer s.prefetchMu.Unlock()
	q, ok := s.prefetchedQuestions[key]
	if !ok {
		return nil
	}
	delete(s.prefetchedQuestions, key)
	return q
}

// prefetchAIWordTypes are the word question types that make a network call.
// Local types are instant and need no prefetch.
func prefetchAIWordTypes() map[engine.QuestionType]bool {
	return map[engine.QuestionType]bool{
		engine.TypeReadSentence:  true,
		engine.TypeListening:     true,
		engine.TypeReadingComp:   true,
		engine.TypeDialogueWrite: true,
		engine.TypeDialogueSpeak: true,
	}
}

// startQuestionPrefetch warms the expensive AI questions while the learner is
// reading study cards. The live selection path still owns all budget and
// serving state; a prefetched question is used only when the same subject and
// type are chosen later.
func (s *Server) startQuestionPrefetch(lang string) {
	if s.Mock || s.DB == nil || s.AI() == nil {
		return
	}
	s.prefetchMu.Lock()
	if s.prefetchRunning {
		s.prefetchMu.Unlock()
		return
	}
	s.prefetchRunning = true
	gen := s.prefetchGen
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	s.prefetchCancel = cancel
	s.prefetchMu.Unlock()

	go func() {
		defer func() {
			cancel()
			s.prefetchMu.Lock()
			if s.prefetchGen == gen {
				s.prefetchRunning = false
				s.prefetchCancel = nil
			}
			s.prefetchMu.Unlock()
		}()

		// Grammar questions are always AI-generated and are the longest wait.
		// Warm both review grammar and the grammar cards this study phase is about
		// to introduce: the card can finish while the question is being generated,
		// and the live selection path still refuses unintroduced grammar.
		grammar := make([]*db.GrammarPoint, 0, 6)
		if due, err := s.DB.GetReviewGrammarPoints(lang, 3); err == nil {
			grammar = append(grammar, due...)
		}
		if study, err := s.DB.GetStudyGrammarPoints(lang, 3); err == nil {
			grammar = append(grammar, study...)
		}
		seenGrammar := make(map[int64]bool, len(grammar))
		for _, gp := range grammar {
			if seenGrammar[gp.ID] {
				continue
			}
			seenGrammar[gp.ID] = true
			if err := ctx.Err(); err != nil {
				return
			}
			q, genErr := s.aiGenerateGrammarQuestion(ctx, gp)
			if genErr != nil {
				log.Debug("prefetch", "grammar %d: %v", gp.ID, genErr)
				continue
			}
			s.storePrefetchedQuestion(q, gen)
		}

		words, err := s.DB.GetReviewWords(lang, 6)
		if err != nil || len(words) == 0 {
			return
		}
		available := planTypes(langQuestionTypes(lang, s.Config), s.AI() != nil, s.HasPronounce(), s.HasASR())
		aiTypes := prefetchAIWordTypes()
		weights := s.sessionBudget.getTypeWeights()
		created := 0
		for _, word := range words {
			if created >= 4 || ctx.Err() != nil {
				return
			}
			variants, _ := s.DB.GetQuizVariants(word.ID)
			wordTypes := typesForQuizWord(word, available, len(variants) > 0)
			var candidates []engine.QuestionType
			for _, t := range wordTypes {
				if aiTypes[t] {
					candidates = append(candidates, t)
				}
			}
			if len(candidates) == 0 {
				continue
			}
			sort.SliceStable(candidates, func(i, j int) bool {
				return weights[string(candidates[i])] > weights[string(candidates[j])]
			})
			q, genErr := s.aiGenerateQuestion(ctx, wordToInfo(word), candidates[0])
			if genErr != nil {
				log.Debug("prefetch", "word %d %s: %v", word.ID, candidates[0], genErr)
				continue
			}
			s.storePrefetchedQuestion(q, gen)
			created++
		}
	}()
}
