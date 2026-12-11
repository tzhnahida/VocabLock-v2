package api

import (
	"github.com/tzhnahida/VocabLock/internal/log"
)

// grammarStarterPoints is the small set of grammar points a brand-new course
// gets before any words have been studied. Milestone growth is measured on
// top of this starter set, so the first unlock happens after the first full
// GrammarUnlockEvery words.
const grammarStarterPoints = 2

// grammarMaxBatch is the most grammar points one AI expansion may create.
// expandGrammar enforces the same cap, so a configured batch larger than this
// cannot make the milestone target outrun what can actually be generated.
const grammarMaxBatch = 5

// grammarMilestoneTarget returns how many grammar points the learner should
// have after studying the given number of words.
//
// The rule is intentionally based on studied words rather than elapsed days:
// somebody who studies 60 words in a weekend has earned more grammar than
// somebody who logs in once a day. The starter set is included so a course
// that already has two or three hand-written points is not treated as behind.
func grammarMilestoneTarget(studied, every, batch int) int {
	if every <= 0 {
		return grammarStarterPoints
	}
	if batch <= 0 {
		batch = 2
	}
	if batch > grammarMaxBatch {
		batch = grammarMaxBatch
	}
	return grammarStarterPoints + (studied/every)*batch
}

// grammarMilestoneAdd returns how many points to generate in one top-up.
// Normally that is one batch. When the learner is behind (for example after
// importing a large studied word list), it adds up to five so the target is
// reachable; otherwise a learner adding 20 words per day would never close a
// gap that also grows by one batch per day.
func grammarMilestoneAdd(target, current int) int {
	if target <= current {
		return 0
	}
	add := target - current
	if add > grammarMaxBatch {
		add = grammarMaxBatch
	}
	return add
}

// maybeGrowGrammarAtMilestone tops up grammar after a completed session or
// when the app starts. It is deliberately background work: a session must
// never wait for an AI grammar call. At most five points are added per
// top-up, so a learner who is far behind catches up over a few sessions
// instead of receiving a wall of new grammar at once.
func (s *Server) maybeGrowGrammarAtMilestone(lang string) {
	if s == nil || s.Mock || s.DB == nil || s.AI() == nil || s.Config == nil {
		return
	}
	every := s.Config.App.GrammarUnlockEvery
	if every <= 0 {
		return // 0 disables milestone growth
	}
	if !langHasGrammarType(lang, s.Config) {
		return
	}

	studied, err := s.DB.StudiedWordCount(lang)
	if err != nil {
		log.Warn("grammar", "milestone count studied words: %v", err)
		return
	}
	target := grammarMilestoneTarget(studied, every, s.Config.App.GrammarUnlockBatch)
	current := s.grammarPointCount(lang)
	if current >= target {
		return
	}
	add := grammarMilestoneAdd(target, current)
	if add <= 0 {
		return
	}
	if s.startGrammarExpansion(lang, add, false) {
		log.Info("grammar", "milestone: studied=%d current=%d target=%d adding=%d", studied, current, target, add)
	}
}
