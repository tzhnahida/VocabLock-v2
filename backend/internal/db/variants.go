package db

import (
	"database/sql"
	"fmt"

	"github.com/tzhnahida/VocabLock/internal/clock"
)

const variantColumns = `id, word_id, language, form_key, form, reading, easiness_factor, interval, repetitions, next_review_at, last_review_at, total_attempts, total_correct, introduced_at, created_at, updated_at`

type variantScanner struct {
	ID             int64
	WordID         int64
	Language       string
	FormKey        string
	Form           string
	Reading        string
	EasinessFactor float64
	Interval       int
	Repetitions    int
	NextReviewAt   sql.NullString
	LastReviewAt   sql.NullString
	TotalAttempts  int
	TotalCorrect   int
	IntroducedAt   sql.NullString
	CreatedAt      string
	UpdatedAt      string
}

func (s *variantScanner) toVariant() *WordVariant {
	return &WordVariant{
		ID:             s.ID,
		WordID:         s.WordID,
		Language:       s.Language,
		FormKey:        s.FormKey,
		Form:           s.Form,
		Reading:        s.Reading,
		EasinessFactor: s.EasinessFactor,
		Interval:       s.Interval,
		Repetitions:    s.Repetitions,
		NextReviewAt:   NullTime(s.NextReviewAt),
		LastReviewAt:   NullTime(s.LastReviewAt),
		TotalAttempts:  s.TotalAttempts,
		TotalCorrect:   s.TotalCorrect,
		IntroducedAt:   NullTime(s.IntroducedAt),
		CreatedAt:      TimeStr(s.CreatedAt),
		UpdatedAt:      TimeStr(s.UpdatedAt),
	}
}

func scanVariantRow(row interface{ Scan(...interface{}) error }) (*WordVariant, error) {
	var s variantScanner
	err := row.Scan(
		&s.ID, &s.WordID, &s.Language, &s.FormKey, &s.Form, &s.Reading,
		&s.EasinessFactor, &s.Interval, &s.Repetitions,
		&s.NextReviewAt, &s.LastReviewAt,
		&s.TotalAttempts, &s.TotalCorrect, &s.IntroducedAt,
		&s.CreatedAt, &s.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return s.toVariant(), nil
}

// UpsertWordVariant writes one derived form. The form text is refreshed from
// the local conjugator on every startup, but SM-2 and introduced_at are never
// reset by that refresh.
func (d *Database) UpsertWordVariant(v *WordVariant) (int64, error) {
	if v.FormKey == "" || v.WordID <= 0 {
		return 0, fmt.Errorf("variant needs word_id and form_key")
	}
	if v.EasinessFactor == 0 {
		v.EasinessFactor = 2.5
	}
	_, err := d.DB.Exec(`
		INSERT INTO word_variants (word_id, language, form_key, form, reading, easiness_factor)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(word_id, form_key) DO UPDATE SET
			form = excluded.form,
			reading = excluded.reading,
			language = excluded.language,
			updated_at = datetime('now','localtime')
	`, v.WordID, v.Language, v.FormKey, v.Form, v.Reading, v.EasinessFactor)
	if err != nil {
		return 0, fmt.Errorf("upsert word variant: %w", err)
	}
	var id int64
	if err := d.DB.QueryRow(`SELECT id FROM word_variants WHERE word_id = ? AND form_key = ?`, v.WordID, v.FormKey).Scan(&id); err != nil {
		return 0, fmt.Errorf("read word variant id: %w", err)
	}
	return id, nil
}

func (d *Database) GetWordVariant(id int64) (*WordVariant, error) {
	row := d.DB.QueryRow(`SELECT `+variantColumns+` FROM word_variants WHERE id = ?`, id)
	v, err := scanVariantRow(row)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get word variant: %w", err)
	}
	return v, nil
}

func (d *Database) GetVariantsForWord(wordID int64) ([]*WordVariant, error) {
	rows, err := d.DB.Query(`SELECT `+variantColumns+` FROM word_variants WHERE word_id = ? ORDER BY id ASC`, wordID)
	if err != nil {
		return nil, fmt.Errorf("get variants for word: %w", err)
	}
	defer rows.Close()
	var out []*WordVariant
	for rows.Next() {
		v, err := scanVariantRow(rows)
		if err != nil {
			return nil, fmt.Errorf("scan word variant: %w", err)
		}
		out = append(out, v)
	}
	return out, nil
}

// GetIntroducedVariants returns forms the learner has seen in a study card or
// already answered. Only these may be quizzed.
func (d *Database) GetIntroducedVariants(wordID int64) ([]*WordVariant, error) {
	rows, err := d.DB.Query(`
		SELECT `+variantColumns+`
		FROM word_variants
		WHERE word_id = ? AND (introduced_at IS NOT NULL OR repetitions > 0 OR last_review_at IS NOT NULL)
		ORDER BY id ASC
	`, wordID)
	if err != nil {
		return nil, fmt.Errorf("get introduced variants: %w", err)
	}
	defer rows.Close()
	var out []*WordVariant
	for rows.Next() {
		v, err := scanVariantRow(rows)
		if err != nil {
			return nil, fmt.Errorf("scan introduced variant: %w", err)
		}
		out = append(out, v)
	}
	return out, nil
}

// MarkVariantsIntroduced marks every form of one word as taught. The study
// card shows all forms together, so they share one introduction event.
func (d *Database) MarkVariantsIntroduced(wordID int64, at string) error {
	_, err := d.DB.Exec(`
		UPDATE word_variants
		SET introduced_at = ?, updated_at = datetime('now','localtime')
		WHERE word_id = ? AND introduced_at IS NULL
	`, at, wordID)
	if err != nil {
		return fmt.Errorf("mark variants introduced: %w", err)
	}
	return nil
}

func (d *Database) CountIntroducedVariants(language string) (int, error) {
	var n int
	err := d.DB.QueryRow(`
		SELECT COUNT(*) FROM word_variants
		WHERE language = ? AND (introduced_at IS NOT NULL OR repetitions > 0 OR last_review_at IS NOT NULL)
	`, language).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("count introduced variants: %w", err)
	}
	return n, nil
}

// GetVariantStudyWords returns words that still need a form lesson. A word
// with no variant rows yet is included so an existing vault is backfilled the
// first time it is studied; a word whose forms were all introduced is not.
func (d *Database) GetVariantStudyWords(language string, limit int) ([]*Word, error) {
	rows, err := d.DB.Query(`
		SELECT `+wordColumns+`
		FROM words w
		WHERE w.language = ? AND w.status = 'active'
		  AND w.next_review_at IS NOT NULL AND w.repetitions >= 1
		  AND (w.pos LIKE '%v1%' OR w.pos LIKE '%v5%'
		       OR w.pos LIKE '%一段%' OR w.pos LIKE '%五段%'
		       OR w.pos LIKE '%サ変%' OR w.pos LIKE '%カ変%'
		       OR w.word LIKE '%する' OR w.word LIKE '%来る')
		  AND NOT EXISTS (
			SELECT 1 FROM word_variants v
			WHERE v.word_id = w.id AND v.introduced_at IS NOT NULL
		  )
		ORDER BY w.next_review_at ASC, w.id ASC
		LIMIT ?
	`, language, limit)
	if err != nil {
		return nil, fmt.Errorf("get variant study words: %w", err)
	}
	defer rows.Close()
	var out []*Word
	for rows.Next() {
		w, err := scanWordRow(rows)
		if err != nil {
			return nil, fmt.Errorf("scan variant study word: %w", err)
		}
		out = append(out, w)
	}
	return out, nil
}

// GetQuizVariants returns taught forms that have not been answered today.
// Re-asking a form already counted toward the daily target would inflate the
// effort without moving the target.
func (d *Database) GetQuizVariants(wordID int64) ([]*WordVariant, error) {
	rows, err := d.DB.Query(`
		SELECT v.*
		FROM word_variants v
		WHERE v.word_id = ?
		  AND (v.introduced_at IS NOT NULL OR v.repetitions > 0 OR v.last_review_at IS NOT NULL)
		  AND (v.next_review_at IS NULL OR v.next_review_at <= ?)
		  AND NOT EXISTS (
			SELECT 1 FROM review_log r
			WHERE r.subject_type = 'variant' AND r.subject_id = v.id
			  AND date(r.created_at) = ?
		  )
		ORDER BY v.id ASC
	`, wordID, clock.TodayTS(), clock.Today())
	if err != nil {
		return nil, fmt.Errorf("get quiz variants: %w", err)
	}
	defer rows.Close()
	var out []*WordVariant
	for rows.Next() {
		v, err := scanVariantRow(rows)
		if err != nil {
			return nil, fmt.Errorf("scan quiz variant: %w", err)
		}
		out = append(out, v)
	}
	return out, nil
}

// CountQuizVariants reports how many taught forms are still unasked today.
func (d *Database) CountQuizVariants(wordID int64) (int, error) {
	variants, err := d.GetQuizVariants(wordID)
	if err != nil {
		return 0, err
	}
	return len(variants), nil
}

// GetDueVariants returns taught forms whose own review is due across a
// language. Their base word may not be due, so quiz selection has to treat
// these rows as subjects in their own right.
func (d *Database) GetDueVariants(language string, limit int) ([]*WordVariant, error) {
	if limit <= 0 {
		limit = 20
	}
	rows, err := d.DB.Query(`
		SELECT v.*
		FROM word_variants v
		JOIN words w ON w.id = v.word_id
		WHERE v.language = ? AND w.language = ? AND w.status = 'active'
		  AND (v.introduced_at IS NOT NULL OR v.repetitions > 0 OR v.last_review_at IS NOT NULL)
		  AND (v.next_review_at IS NULL OR v.next_review_at <= ?)
		  AND NOT EXISTS (
			SELECT 1 FROM review_log r
			WHERE r.subject_type = 'variant' AND r.subject_id = v.id
			  AND date(r.created_at) = ?
		  )
		ORDER BY (v.next_review_at IS NOT NULL) ASC, v.next_review_at ASC, v.id ASC
		LIMIT ?
	`, language, language, clock.TodayTS(), clock.Today(), limit)
	if err != nil {
		return nil, fmt.Errorf("get due variants: %w", err)
	}
	defer rows.Close()
	var out []*WordVariant
	for rows.Next() {
		v, err := scanVariantRow(rows)
		if err != nil {
			return nil, fmt.Errorf("scan due variant: %w", err)
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// CountDueVariants reports how many taught forms are still due today.
func (d *Database) CountDueVariants(language string) (int, error) {
	var n int
	err := d.DB.QueryRow(`
		SELECT COUNT(*)
		FROM word_variants v
		JOIN words w ON w.id = v.word_id
		WHERE v.language = ? AND w.language = ? AND w.status = 'active'
		  AND (v.introduced_at IS NOT NULL OR v.repetitions > 0 OR v.last_review_at IS NOT NULL)
		  AND (v.next_review_at IS NULL OR v.next_review_at <= ?)
		  AND NOT EXISTS (
			SELECT 1 FROM review_log r
			WHERE r.subject_type = 'variant' AND r.subject_id = v.id
			  AND date(r.created_at) = ?
		  )
	`, language, language, clock.TodayTS(), clock.Today()).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("count due variants: %w", err)
	}
	return n, nil
}

func (d *Database) UpdateWordVariant(v *WordVariant) error {
	nextRev := sql.NullString{}
	if v.NextReviewAt != nil {
		nextRev.String = v.NextReviewAt.Format("2006-01-02 15:04:05")
		nextRev.Valid = true
	}
	lastRev := sql.NullString{}
	if v.LastReviewAt != nil {
		lastRev.String = v.LastReviewAt.Format("2006-01-02 15:04:05")
		lastRev.Valid = true
	}
	intro := sql.NullString{}
	if v.IntroducedAt != nil {
		intro.String = v.IntroducedAt.Format("2006-01-02 15:04:05")
		intro.Valid = true
	}
	_, err := d.DB.Exec(`
		UPDATE word_variants SET
			easiness_factor=?, interval=?, repetitions=?,
			next_review_at=?, last_review_at=?,
			total_attempts=?, total_correct=?, introduced_at=?,
			updated_at=datetime('now','localtime')
		WHERE id=?
	`, v.EasinessFactor, v.Interval, v.Repetitions,
		nextRev, lastRev, v.TotalAttempts, v.TotalCorrect, intro, v.ID)
	if err != nil {
		return fmt.Errorf("update word variant: %w", err)
	}
	return nil
}
