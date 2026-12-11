package api

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/tzhnahida/VocabLock/internal/config"
	"github.com/tzhnahida/VocabLock/internal/db"
	"github.com/tzhnahida/VocabLock/internal/log"
)

// seedWord represents a word in a seed JSON file.
type seedWord struct {
	Word    string `json:"word"`
	Reading string `json:"reading"`
	Meaning string `json:"meaning"`
	POS     string `json:"pos"`
}

// loadSeedWords reads seed words from configs/languages/seeds/<lang>.json and
// inserts any that do not already exist in the database. Returns the number of
// newly inserted words.
// loadPackSeedWords seeds the first course words from the installed content
// pack, in curated order (basics first), before any AI expansion.
func (s *Server) loadPackSeedWords(lang string, limit int) int {
	if s.Content == nil || s.DB == nil {
		return 0
	}
	inserted := 0
	for _, e := range s.Content.SeedEntries(lang, limit) {
		exists, err := s.DB.WordExists(lang, e.Word)
		if err != nil || exists {
			continue
		}
		meaning := ""
		if len(e.Senses) > 0 && len(e.Senses[0].Glosses) > 0 {
			meaning = e.Senses[0].Glosses[0]
		}
		pos := ""
		if len(e.POS) > 0 {
			pos = e.POS[0]
		}
		if _, err := s.DB.InsertWord(&db.Word{
			Word: e.Word, Reading: e.Reading, Meaning: meaning, POS: pos,
			Level: e.Level, Language: lang, Source: "content-pack", Status: "active",
		}); err != nil {
			continue
		}
		inserted++
	}
	return inserted
}

func loadSeedWords(s *Server, lang string) (int, error) {
	safe, ok := config.SafeLanguageCode(lang)
	if !ok {
		return 0, fmt.Errorf("unsafe language code %q", lang)
	}
	path := filepath.Join(s.ConfigDir, "languages", "seeds", filepath.Base(safe)+".json")
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, fmt.Errorf("read seed file %s: %w", path, err)
	}

	var seeds []seedWord
	if err := json.Unmarshal(data, &seeds); err != nil {
		return 0, fmt.Errorf("parse seed file %s: %w", path, err)
	}

	inserted := 0
	for _, sw := range seeds {
		if sw.Word == "" {
			continue
		}
		exists, err := s.DB.WordExists(lang, sw.Word)
		if err != nil {
			return inserted, fmt.Errorf("check word exists: %w", err)
		}
		if exists {
			continue
		}
		_, err = s.DB.InsertWord(&db.Word{
			Word:     sw.Word,
			Reading:  sw.Reading,
			Meaning:  sw.Meaning,
			POS:      sw.POS,
			Language: lang,
			Source:   "seed",
			Status:   "active",
		})
		if err != nil {
			return inserted, fmt.Errorf("insert seed word %q: %w", sw.Word, err)
		}
		inserted++
	}
	return inserted, nil
}

// EnsureBootstrap checks whether the given language has any words or grammar
// points in the database; if not, it loads seed data from the seed file and
// language config. It is safe to call multiple times — duplicate inserts are
// prevented by existence checks.
func (s *Server) EnsureBootstrap(lang string) {
	if s.Mock {
		return
	}
	if s.DB == nil {
		return
	}
	if lang == "" {
		// No language selected yet — user hasn't completed onboarding.
		// Bootstrap will run when language is set via PUT /api/v1/config.
		s.markBootstrapDone()
		return
	}

	log.Info("bootstrap", "start: lang=%s", lang)

	_, total, err := s.DB.ListWords(lang, 1, 0)
	if err != nil {
		log.Error("bootstrap", "list words: %v", err)
		s.markBootstrapDone()
		return
	}

	if total == 0 {
		// Prefer the curated content pack: basics first, before any AI topics.
		if n := s.loadPackSeedWords(lang, s.Config.App.DailyTarget); n > 0 {
			log.Info("bootstrap", "loaded %d pack words for %s", n, lang)
			total = n
		}
	}

	if total == 0 && s.AI() != nil && s.DictProvider != nil {
		// AI available — generate initial words from plan direction
		expandCount, extraCtx := s.planExpandParams(lang)
		if expandCount <= 0 {
			expandCount = s.Config.App.DailyTarget
		}
		log.Debug("bootstrap", "generating initial words via AI for %s", lang)
		if !s.tryStartExpanding() {
			log.Debug("bootstrap", "another expansion already running, marking done")
			s.markBootstrapDone()
			return
		}
		go func() {
			defer s.stopExpanding()
			verified, pending, err := s.expandWords(context.Background(), lang, expandCount, extraCtx)
			if err != nil {
				log.Error("bootstrap", "AI expansion failed: %v", err)
				if _, seedErr := loadSeedWords(s, lang); seedErr != nil {
					log.Error("bootstrap", "load seed words: %v", seedErr)
				}
			} else {
				log.Debug("bootstrap", "AI generated %d verified + %d pending words", verified, pending)
				go s.fillMissingDetails(lang)
			}

			// Grammar is independent of the word path: generate it before
			// releasing the quiz gate so the first practice can include it.
			gc := s.grammarPointCount(lang)
			if gc == 0 && langHasGrammarType(lang, s.Config) {
				var gErr error
				gc, gErr = s.expandGrammarGuarded(context.Background(), lang, grammarStarterPoints)
				if gErr != nil {
					log.Error("bootstrap", "grammar expansion failed: %v", gErr)
				} else {
					log.Debug("bootstrap", "AI generated %d grammar points", gc)
				}
			}
			log.Info("bootstrap", "done: lang=%s words=%d grammar=%d", lang, verified+pending, gc)
			s.markBootstrapDone()
		}()
		return
	}

	if total == 0 {
		n, err := loadSeedWords(s, lang)
		if err != nil {
			log.Error("bootstrap", "load seed words: %v", err)
		} else if n > 0 {
			total = n
			log.Debug("bootstrap", "loaded %d seed words for %s", n, lang)
		}
	}

	// Fill missing detail fields for words that lack them (runs in background)
	if s.AI() != nil && s.DictProvider != nil {
		go s.fillMissingDetails(lang)
	}

	// Grammar points are generated by AI via expandGrammar (same lifecycle as
	// words) — ja.yaml tells the AI HOW, not WHAT. Generate them even when the
	// word bank already exists; otherwise an existing vault never gets grammar.
	grammarTotal := s.grammarPointCount(lang)
	if grammarTotal == 0 && s.startGrammarExpansion(lang, grammarStarterPoints, true) {
		log.Info("bootstrap", "grammar expansion started: lang=%s", lang)
		return
	}
	log.Info("bootstrap", "done: lang=%s words=%d grammar=%d", lang, total, grammarTotal)
	s.markBootstrapDone()
	// Catch grammar up with words that were already studied before this
	// feature existed (or before the last few sessions). This is a background
	// call; opening the app never waits for AI.
	s.maybeGrowGrammarAtMilestone(lang)
}

// grammarPointCount returns the number of grammar points for the language,
// or 0 when it cannot be read (treated as "needs generation").
func (s *Server) grammarPointCount(lang string) int {
	if s.DB == nil {
		return 0
	}
	_, total, err := s.DB.ListGrammarPoints(lang, 1, 0)
	if err != nil {
		log.Error("bootstrap", "list grammar points: %v", err)
		return 0
	}
	return total
}

// expandGrammarGuarded runs expandGrammar while holding the grammar guard.
// It is used inside the synchronous word-bootstrap goroutine.
func (s *Server) expandGrammarGuarded(ctx context.Context, lang string, count int) (int, error) {
	if !s.tryStartGrammarExpanding() {
		return 0, nil
	}
	defer s.stopGrammarExpanding()
	return s.expandGrammar(ctx, lang, count)
}

// startGrammarExpansion launches grammar generation in the background.
// finishBootstrap keeps the quiz gate closed until generation finishes, so
// the first practice already contains grammar items.
func (s *Server) startGrammarExpansion(lang string, count int, finishBootstrap bool) bool {
	if s.Mock || s.DB == nil || s.AI() == nil {
		return false
	}
	if s.Config == nil || !langHasGrammarType(lang, s.Config) {
		return false
	}
	if count <= 0 {
		count = 3
	}
	if !s.tryStartGrammarExpanding() {
		return false
	}
	go func() {
		defer s.stopGrammarExpanding()
		n, err := s.expandGrammar(context.Background(), lang, count)
		if err != nil {
			log.Error("bootstrap", "grammar expansion failed: %v", err)
		} else {
			log.Info("bootstrap", "generated %d grammar points for %s", n, lang)
		}
		if finishBootstrap {
			s.markBootstrapDone()
		}
	}()
	return true
}

// fillMissingDetails fills missing reading/meaning/detail for words in the
// background. For words lacking reading/meaning, it tries dict lookup first;
// if found, AI generates the detail JSON. Covers both bootstrap leftovers and
// pending-review words that the earlier batch retry missed.
func (s *Server) fillMissingDetails(lang string) {
	if s.AI() == nil || s.DB == nil {
		return
	}
	words, _, err := s.DB.ListWords(lang, 100, 0)
	if err != nil {
		return
	}
	_, level, _, _ := s.expandLangContext(lang)
	filled := 0
	for _, w := range words {
		// Skip words that are already fully populated
		if w.Meaning != "" && w.Detail != "" && w.Detail != "{}" && len(w.Detail) > 10 {
			continue
		}

		// If missing reading/meaning, try dict lookup first
		if w.Reading == "" || w.Meaning == "" {
			if s.DictProvider != nil {
				ctx2, cancel2 := context.WithTimeout(context.Background(), 10*time.Second)
				entry := s.lookupDict(ctx2, w.Word)
				cancel2()
				if entry != nil {
					if w.Reading == "" {
						w.Reading = entry.Reading
					}
					if w.Meaning == "" {
						w.Meaning = entry.Meaning
					}
					if w.POS == "" {
						w.POS = entry.POS
					}
					if w.Level == "" {
						w.Level = entry.Level
					}
				}
			}
			// Still no meaning after dict → can't generate useful detail
			if w.Meaning == "" {
				continue
			}
		}

		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		aiDetail := s.generateDetail(ctx, w.Word, w.Reading, w.Meaning, w.POS, level, lang)
		cancel()
		if aiDetail == "" || aiDetail == "{}" {
			continue
		}
		if w.Detail != "" && w.Detail != "{}" {
			aiDetail = mergeJSON(aiDetail, w.Detail)
		}
		w.Detail = aiDetail
		if lv := extractFieldFromDetail(aiDetail, "level"); lv != "" && w.Level == "" {
			w.Level = lv
		}
		if s.DB.UpdateWord(w) == nil {
			filled++
		}
		time.Sleep(500 * time.Millisecond)
	}
	if filled > 0 {
		log.Debug("bootstrap", "filled detail for %d words in %s", filled, lang)
	}
}
