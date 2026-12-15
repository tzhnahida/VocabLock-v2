package db

import (
	"fmt"
	"strings"
)

func (d *Database) migrate() error {
	// Enable WAL mode for better concurrent read performance
	if _, err := d.DB.Exec(`PRAGMA journal_mode=WAL;`); err != nil {
		return fmt.Errorf("enable WAL: %w", err)
	}

	_, err := d.DB.Exec(`
		CREATE TABLE IF NOT EXISTS words (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			word TEXT NOT NULL,
			reading TEXT NOT NULL DEFAULT '',
			meaning TEXT NOT NULL DEFAULT '',
			pos TEXT NOT NULL DEFAULT '',
			language TEXT NOT NULL DEFAULT '',
			source TEXT NOT NULL DEFAULT 'manual',
			easiness_factor REAL NOT NULL DEFAULT 2.5,
			interval INTEGER NOT NULL DEFAULT 0,
			repetitions INTEGER NOT NULL DEFAULT 0,
			next_review_at TEXT,
			last_review_at TEXT,
			total_attempts INTEGER NOT NULL DEFAULT 0,
			total_correct INTEGER NOT NULL DEFAULT 0,
			created_at TEXT NOT NULL DEFAULT (datetime('now','localtime')),
			updated_at TEXT NOT NULL DEFAULT (datetime('now','localtime'))
		);

		CREATE TABLE IF NOT EXISTS review_log (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			word_id INTEGER NOT NULL,
			question_type TEXT NOT NULL,
			user_answer TEXT NOT NULL DEFAULT '',
			expected_answer TEXT NOT NULL DEFAULT '',
			correct INTEGER NOT NULL DEFAULT 0,
			score REAL NOT NULL DEFAULT 0.0,
			source TEXT NOT NULL DEFAULT 'exact',
			created_at TEXT NOT NULL DEFAULT (datetime('now','localtime')),
			FOREIGN KEY (word_id) REFERENCES words(id)
		);

		CREATE TABLE IF NOT EXISTS daily_stats (
			date TEXT NOT NULL,
			language TEXT NOT NULL DEFAULT '',
			words_reviewed INTEGER NOT NULL DEFAULT 0,
			words_correct INTEGER NOT NULL DEFAULT 0,
			time_spent_sec INTEGER NOT NULL DEFAULT 0,
			PRIMARY KEY (date, language)
		);

		CREATE TABLE IF NOT EXISTS config (
			key TEXT PRIMARY KEY,
			value TEXT NOT NULL DEFAULT ''
		);

		CREATE TABLE IF NOT EXISTS assignments (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			language TEXT NOT NULL DEFAULT '',
			type TEXT NOT NULL,
			prompt TEXT NOT NULL DEFAULT '',
			context TEXT NOT NULL DEFAULT '',
			answer TEXT NOT NULL DEFAULT '',
			score REAL NOT NULL DEFAULT 0.0,
			feedback TEXT NOT NULL DEFAULT '',
			status TEXT NOT NULL DEFAULT 'pending',
			created_at TEXT NOT NULL DEFAULT (datetime('now','localtime')),
			updated_at TEXT NOT NULL DEFAULT (datetime('now','localtime'))
		);

		CREATE TABLE IF NOT EXISTS assignment_cadence (
			language TEXT PRIMARY KEY,
			last_given_at TEXT NOT NULL DEFAULT (datetime('now','localtime'))
		);

		CREATE INDEX IF NOT EXISTS idx_words_next_review ON words(next_review_at);
		CREATE INDEX IF NOT EXISTS idx_words_language ON words(language);
		CREATE INDEX IF NOT EXISTS idx_review_log_word_id ON review_log(word_id);
		CREATE INDEX IF NOT EXISTS idx_review_log_created ON review_log(created_at);
		CREATE INDEX IF NOT EXISTS idx_assignments_status ON assignments(status);
	`)
	if err != nil {
		return err
	}

	// Phase 2: add confidence column for AI-expanded words
	if _, err := d.DB.Exec(`ALTER TABLE words ADD COLUMN confidence TEXT NOT NULL DEFAULT ''`); err != nil {
		if !strings.Contains(err.Error(), "duplicate column") {
			return fmt.Errorf("add confidence column: %w", err)
		}
	}

	// Phase 3: direction, status, tags for words + training_plans
	if _, err := d.DB.Exec(`ALTER TABLE words ADD COLUMN direction TEXT NOT NULL DEFAULT ''`); err != nil {
		if !strings.Contains(err.Error(), "duplicate column") {
			return fmt.Errorf("add direction column: %w", err)
		}
	}
	if _, err := d.DB.Exec(`ALTER TABLE words ADD COLUMN status TEXT NOT NULL DEFAULT 'active'`); err != nil {
		if !strings.Contains(err.Error(), "duplicate column") {
			return fmt.Errorf("add status column: %w", err)
		}
	}
	if _, err := d.DB.Exec(`ALTER TABLE words ADD COLUMN tags TEXT NOT NULL DEFAULT ''`); err != nil {
		if !strings.Contains(err.Error(), "duplicate column") {
			return fmt.Errorf("add tags column: %w", err)
		}
	}

	if _, err := d.DB.Exec(`
		CREATE TABLE IF NOT EXISTS training_plans (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			language TEXT NOT NULL,
			direction TEXT NOT NULL DEFAULT 'general',
			direction_confidence REAL NOT NULL DEFAULT 0.0,
			plan_json TEXT NOT NULL DEFAULT '',
			is_active INTEGER NOT NULL DEFAULT 1,
			created_at TEXT NOT NULL DEFAULT (datetime('now','localtime'))
		)
	`); err != nil {
		return fmt.Errorf("create training_plans table: %w", err)
	}

	// Phase 4: grammar_points table (SM-2 for grammar) + review_log generalization
	if _, err := d.DB.Exec(`
		CREATE TABLE IF NOT EXISTS grammar_points (
			id              INTEGER PRIMARY KEY AUTOINCREMENT,
			title           TEXT NOT NULL DEFAULT '',
			explanation     TEXT NOT NULL DEFAULT '',
			example         TEXT NOT NULL DEFAULT '',
			language        TEXT NOT NULL DEFAULT '',
			source          TEXT NOT NULL DEFAULT 'ai',
			status          TEXT NOT NULL DEFAULT 'active',
			easiness_factor REAL NOT NULL DEFAULT 2.5,
			interval        INTEGER NOT NULL DEFAULT 0,
			repetitions     INTEGER NOT NULL DEFAULT 0,
			next_review_at  TEXT,
			last_review_at  TEXT,
			total_attempts  INTEGER NOT NULL DEFAULT 0,
			total_correct   INTEGER NOT NULL DEFAULT 0,
			created_at      TEXT NOT NULL DEFAULT (datetime('now','localtime')),
			updated_at      TEXT NOT NULL DEFAULT (datetime('now','localtime'))
		)
	`); err != nil {
		return fmt.Errorf("create grammar_points table: %w", err)
	}

	if _, err := d.DB.Exec(`
		CREATE TABLE IF NOT EXISTS pending_question (
			date TEXT NOT NULL,
			language TEXT NOT NULL,
			question_json TEXT NOT NULL DEFAULT '',
			expected_answer TEXT NOT NULL DEFAULT '',
			word_id INTEGER NOT NULL DEFAULT 0,
			PRIMARY KEY (date, language)
		)
	`); err != nil {
		return fmt.Errorf("create pending_question table: %w", err)
	}
	// Existing databases predate expected_answer. The column is required to
	// restore the answer after a restart; a duplicate-column error is expected
	// on databases created with the statement above.
	_, _ = d.DB.Exec(`ALTER TABLE pending_question ADD COLUMN expected_answer TEXT NOT NULL DEFAULT ''`)

	if _, err := d.DB.Exec(`
		CREATE TABLE IF NOT EXISTS session_progress (
			date TEXT NOT NULL,
			language TEXT NOT NULL,
			study_index INTEGER NOT NULL DEFAULT 0,
			study_done INTEGER NOT NULL DEFAULT 0,
			updated_at TEXT NOT NULL DEFAULT (datetime('now','localtime')),
			PRIMARY KEY (date, language)
		)
	`); err != nil {
		return fmt.Errorf("create session_progress table: %w", err)
	}

	if _, err := d.DB.Exec(`
		CREATE TABLE IF NOT EXISTS unknown_word_hits (
			language TEXT NOT NULL,
			word TEXT NOT NULL,
			hits INTEGER NOT NULL DEFAULT 0,
			first_seen_at TEXT NOT NULL DEFAULT (datetime('now','localtime')),
			last_seen_at TEXT NOT NULL DEFAULT (datetime('now','localtime')),
			PRIMARY KEY (language, word)
		)
	`); err != nil {
		return fmt.Errorf("create unknown_word_hits table: %w", err)
	}

	_, _ = d.DB.Exec(`CREATE INDEX IF NOT EXISTS idx_grammar_points_next_review ON grammar_points(next_review_at)`)
	_, _ = d.DB.Exec(`CREATE INDEX IF NOT EXISTS idx_grammar_points_language ON grammar_points(language)`)
	_, _ = d.DB.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS idx_words_word_lang ON words(word, language)`)

	if _, err := d.DB.Exec(`ALTER TABLE review_log ADD COLUMN subject_type TEXT NOT NULL DEFAULT 'word'`); err != nil {
		if !strings.Contains(err.Error(), "duplicate column") {
			return fmt.Errorf("add subject_type column: %w", err)
		}
	}
	if _, err := d.DB.Exec(`ALTER TABLE review_log ADD COLUMN subject_id INTEGER NOT NULL DEFAULT 0`); err != nil {
		if !strings.Contains(err.Error(), "duplicate column") {
			return fmt.Errorf("add subject_id column: %w", err)
		}
	}
	if _, err := d.DB.Exec(`ALTER TABLE review_log ADD COLUMN language TEXT NOT NULL DEFAULT ''`); err != nil {
		if !strings.Contains(err.Error(), "duplicate column") {
			return fmt.Errorf("add language column: %w", err)
		}
	}
	if _, err := d.DB.Exec(`ALTER TABLE review_log ADD COLUMN phonemes_json TEXT NOT NULL DEFAULT ''`); err != nil {
		if !strings.Contains(err.Error(), "duplicate column") {
			return fmt.Errorf("add phonemes_json column: %w", err)
		}
	}
	if _, err := d.DB.Exec(`ALTER TABLE review_log ADD COLUMN error_category TEXT NOT NULL DEFAULT ''`); err != nil {
		if !strings.Contains(err.Error(), "duplicate column") {
			return fmt.Errorf("add error_category column: %w", err)
		}
	}
	if _, err := d.DB.Exec(`ALTER TABLE review_log ADD COLUMN dispute INTEGER NOT NULL DEFAULT 0`); err != nil {
		if !strings.Contains(err.Error(), "duplicate column") {
			return fmt.Errorf("add dispute column: %w", err)
		}
	}
	if _, err := d.DB.Exec(`CREATE INDEX IF NOT EXISTS idx_review_log_subject ON review_log(subject_type, subject_id)`); err != nil {
		return fmt.Errorf("add review_log subject index: %w", err)
	}
	if _, err := d.DB.Exec(`CREATE INDEX IF NOT EXISTS idx_review_log_source ON review_log(source, created_at)`); err != nil {
		return fmt.Errorf("add review_log source index: %w", err)
	}

	// Phase 5: student_state table for AI-evaluated persistent level
	if _, err := d.DB.Exec(`
		CREATE TABLE IF NOT EXISTS student_state (
			language TEXT PRIMARY KEY,
			level TEXT NOT NULL DEFAULT 'beginner',
			updated_at TEXT NOT NULL DEFAULT (datetime('now','localtime'))
		)
	`); err != nil {
		return fmt.Errorf("create student_state table: %w", err)
	}

	// Phase 6: add level, detail columns to words (extension fields for AI detail)
	if _, err := d.DB.Exec(`ALTER TABLE words ADD COLUMN level TEXT NOT NULL DEFAULT ''`); err != nil {
		if !strings.Contains(err.Error(), "duplicate column") {
			return fmt.Errorf("add level column: %w", err)
		}
	}
	if _, err := d.DB.Exec(`ALTER TABLE words ADD COLUMN detail TEXT NOT NULL DEFAULT ''`); err != nil {
		if !strings.Contains(err.Error(), "duplicate column") {
			return fmt.Errorf("add detail column: %w", err)
		}
	}

	// Phase 7: add detail column to grammar_points (extension fields like words)
	if _, err := d.DB.Exec(`ALTER TABLE grammar_points ADD COLUMN detail TEXT NOT NULL DEFAULT ''`); err != nil {
		if !strings.Contains(err.Error(), "duplicate column") {
			return fmt.Errorf("add grammar detail column: %w", err)
		}
	}

	// Phase 10: per-form SM-2. A verb's te/ta/nai forms are separate memory
	// items: seeing the dictionary form does not mean the learner can produce
	// the te-form. introduced_at keeps a form out of the quiz until its study
	// card has actually been shown.
	if _, err := d.DB.Exec(`
		CREATE TABLE IF NOT EXISTS word_variants (
			id              INTEGER PRIMARY KEY AUTOINCREMENT,
			word_id         INTEGER NOT NULL,
			language        TEXT NOT NULL DEFAULT '',
			form_key        TEXT NOT NULL,
			form            TEXT NOT NULL,
			reading         TEXT NOT NULL DEFAULT '',
			easiness_factor REAL NOT NULL DEFAULT 2.5,
			interval        INTEGER NOT NULL DEFAULT 0,
			repetitions     INTEGER NOT NULL DEFAULT 0,
			next_review_at  TEXT,
			last_review_at  TEXT,
			total_attempts  INTEGER NOT NULL DEFAULT 0,
			total_correct   INTEGER NOT NULL DEFAULT 0,
			introduced_at   TEXT,
			created_at      TEXT NOT NULL DEFAULT (datetime('now','localtime')),
			updated_at      TEXT NOT NULL DEFAULT (datetime('now','localtime')),
			UNIQUE(word_id, form_key)
		)
	`); err != nil {
		return fmt.Errorf("create word_variants table: %w", err)
	}
	_, _ = d.DB.Exec(`CREATE INDEX IF NOT EXISTS idx_word_variants_word ON word_variants(word_id)`)
	_, _ = d.DB.Exec(`CREATE INDEX IF NOT EXISTS idx_word_variants_language ON word_variants(language)`)
	_, _ = d.DB.Exec(`CREATE INDEX IF NOT EXISTS idx_word_variants_due ON word_variants(next_review_at)`)

	// Grammar study tracking: a newly generated grammar point must be taught
	// before it can be asked. Existing learned points are grandfathered by the
	// query (repetitions > 0), so this column starts NULL without a backfill.
	if _, err := d.DB.Exec(`ALTER TABLE grammar_points ADD COLUMN introduced_at TEXT`); err != nil {
		if !strings.Contains(err.Error(), "duplicate column") {
			return fmt.Errorf("add grammar introduced_at column: %w", err)
		}
	}

	// Phase 8: add language column to daily_stats for per-language tracking
	if _, err := d.DB.Exec(`ALTER TABLE daily_stats ADD COLUMN language TEXT NOT NULL DEFAULT ''`); err != nil {
		if !strings.Contains(err.Error(), "duplicate column") {
			return fmt.Errorf("add daily_stats language column: %w", err)
		}
	}
	_, _ = d.DB.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS idx_daily_stats_date_lang ON daily_stats(date, language)`)
	if err := d.ensureDailyStatsCompositePK(); err != nil {
		return err
	}

	// Phase 9: strip trailing pitch-accent digits from readings.
	// Japanese dicts often return "おかね0" — the number is a pitch accent marker.
	rows, err := d.DB.Query(`SELECT id, reading FROM words WHERE reading GLOB '*[0-9]'`)
	if err == nil {
		type fix struct {
			id      int64
			reading string
		}
		var fixes []fix
		for rows.Next() {
			var f fix
			if err := rows.Scan(&f.id, &f.reading); err == nil {
				fixes = append(fixes, f)
			}
		}
		rows.Close()
		for _, f := range fixes {
			clean := strings.TrimRight(f.reading, "0123456789")
			if clean != f.reading {
				d.DB.Exec(`UPDATE words SET reading = ? WHERE id = ?`, clean, f.id)
			}
		}
	}

	return nil
}

// ensureDailyStatsCompositePK rebuilds daily_stats when it still has the old
// single-column date primary key. Phase 8 added a language column but left the
// old primary key in place, so writing a second language for the same day hit
// "UNIQUE constraint failed: daily_stats.date". Fresh databases already use the
// composite primary key and skip the rebuild.
func (d *Database) ensureDailyStatsCompositePK() error {
	rows, err := d.DB.Query(`PRAGMA table_info(daily_stats)`)
	if err != nil {
		return fmt.Errorf("inspect daily_stats: %w", err)
	}
	pkCols := 0
	for rows.Next() {
		var cid, notNull, pk int
		var name, typ string
		var dflt interface{}
		if err := rows.Scan(&cid, &name, &typ, &notNull, &dflt, &pk); err != nil {
			rows.Close()
			return fmt.Errorf("scan daily_stats columns: %w", err)
		}
		if pk > 0 {
			pkCols++
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return fmt.Errorf("iterate daily_stats columns: %w", err)
	}
	rows.Close()
	if pkCols >= 2 {
		return nil
	}

	tx, err := d.DB.Begin()
	if err != nil {
		return fmt.Errorf("begin daily_stats rebuild: %w", err)
	}
	stmts := []string{
		`CREATE TABLE daily_stats_new (
			date TEXT NOT NULL,
			language TEXT NOT NULL DEFAULT '',
			words_reviewed INTEGER NOT NULL DEFAULT 0,
			words_correct INTEGER NOT NULL DEFAULT 0,
			time_spent_sec INTEGER NOT NULL DEFAULT 0,
			PRIMARY KEY (date, language)
		)`,
		`INSERT OR IGNORE INTO daily_stats_new (date, language, words_reviewed, words_correct, time_spent_sec)
		 SELECT date, language, words_reviewed, words_correct, time_spent_sec FROM daily_stats`,
		`DROP TABLE daily_stats`,
		`ALTER TABLE daily_stats_new RENAME TO daily_stats`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_daily_stats_date_lang ON daily_stats(date, language)`,
	}
	for _, stmt := range stmts {
		if _, err := tx.Exec(stmt); err != nil {
			tx.Rollback()
			return fmt.Errorf("rebuild daily_stats: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit daily_stats rebuild: %w", err)
	}
	return nil
}
