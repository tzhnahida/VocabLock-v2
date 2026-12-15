package engine

import (
	"math/rand"
	"strings"
)

// Inflection is one derived form of a word. Key is stable across sessions and
// is what the per-form SM-2 row is stored under (te, ta, nai, ...).
type Inflection struct {
	Key     string
	Form    string
	Reading string
}

// InflectionLabels maps a form key to its explanation-language label. The
// label is shown on study cards and in the question prompt, never stored, so
// switching explanation language does not rewrite the vocabulary bank.
var InflectionLabels = map[string]map[string]string{
	"masu": {
		"zh": "ます形", "en": "masu form", "ja": "ます形", "ko": "ます형",
	},
	"te": {
		"zh": "て形", "en": "te-form", "ja": "て形", "ko": "て형",
	},
	"ta": {
		"zh": "た形", "en": "ta-form", "ja": "た形", "ko": "た형",
	},
	"nai": {
		"zh": "ない形", "en": "nai-form", "ja": "ない形", "ko": "ない형",
	},
	"potential": {
		"zh": "可能形", "en": "potential form", "ja": "可能形", "ko": "가능형",
	},
}

// InflectionLabel returns the localized label for a form key.
func InflectionLabel(key, explLang string) string {
	lang := explLang
	if idx := strings.Index(lang, "-"); idx > 0 {
		lang = lang[:idx]
	}
	if labels, ok := InflectionLabels[key]; ok {
		if s, ok := labels[lang]; ok {
			return s
		}
		if s, ok := labels["en"]; ok {
			return s
		}
	}
	return key
}

// JapaneseInflections derives the common verb forms for a Japanese word. It
// returns nil for non-verbs and for words whose conjugation class is unknown.
// The derivation is local on purpose: generating forms with an LLM is slower
// and less reliable than the regular Japanese rules, and every form must stay
// stable so its SM-2 row can survive restarts.
func JapaneseInflections(word, reading, pos string) []Inflection {
	word = strings.TrimSpace(word)
	reading = strings.TrimSpace(reading)
	if word == "" {
		return nil
	}
	if reading == "" {
		reading = word
	}
	class := japaneseVerbClass(word, reading, pos)
	if class == "" {
		return nil
	}
	switch class {
	case "ichidan":
		return conjugateIchidan(word, reading)
	case "suru":
		return conjugateSuru(word, reading)
	case "kuru":
		return conjugateKuru(word, reading)
	default:
		return conjugateGodan(word, reading)
	}
}

func japaneseVerbClass(word, reading, pos string) string {
	p := strings.ToLower(strings.TrimSpace(pos))
	switch {
	case strings.Contains(p, "一段"), strings.Contains(p, "v1"):
		return "ichidan"
	case strings.Contains(p, "カ変"), strings.Contains(p, "kuru"):
		return "kuru"
	case strings.Contains(p, "サ変"), strings.Contains(p, "suru"):
		return "suru"
	case strings.Contains(p, "五段"), strings.Contains(p, "v5"):
		if strings.HasSuffix(reading, "する") {
			return "suru"
		}
		if strings.HasSuffix(reading, "くる") && strings.HasSuffix(word, "来る") {
			return "kuru"
		}
		return "godan"
	}
	// POS is often a bare "v1"/"v5k" code or missing. The reading ending is a
	// safe fallback for the two irregular verbs; everything else is ambiguous.
	if strings.HasSuffix(reading, "する") {
		return "suru"
	}
	if strings.HasSuffix(word, "来る") || strings.HasSuffix(reading, "くる") {
		return "kuru"
	}
	return ""
}

func stripLastRune(s string) (string, bool) {
	r := []rune(s)
	if len(r) == 0 {
		return "", false
	}
	return string(r[:len(r)-1]), true
}

func lastRune(s string) string {
	r := []rune(s)
	if len(r) == 0 {
		return ""
	}
	return string(r[len(r)-1])
}

func conjugateIchidan(word, reading string) []Inflection {
	ws, ok1 := stripLastRune(word)
	rs, ok2 := stripLastRune(reading)
	if !ok1 || !ok2 {
		return nil
	}
	return []Inflection{
		{Key: "masu", Form: ws + "ます", Reading: rs + "ます"},
		{Key: "te", Form: ws + "て", Reading: rs + "て"},
		{Key: "ta", Form: ws + "た", Reading: rs + "た"},
		{Key: "nai", Form: ws + "ない", Reading: rs + "ない"},
		{Key: "potential", Form: ws + "られる", Reading: rs + "られる"},
	}
}

func conjugateSuru(word, reading string) []Inflection {
	// する is a suffix in compounds (勉強する → 勉強します), so keep the stem.
	ws := strings.TrimSuffix(word, "する")
	rs := strings.TrimSuffix(reading, "する")
	// する is also the potential of every suru verb (勉強できる).
	return []Inflection{
		{Key: "masu", Form: ws + "します", Reading: rs + "します"},
		{Key: "te", Form: ws + "して", Reading: rs + "して"},
		{Key: "ta", Form: ws + "した", Reading: rs + "した"},
		{Key: "nai", Form: ws + "しない", Reading: rs + "しない"},
		{Key: "potential", Form: ws + "できる", Reading: rs + "できる"},
	}
}

func conjugateKuru(_, _ string) []Inflection {
	// 来る changes stem by form (来ます/来ない), and its reading is irregular
	// (きます/こない). Build both independently rather than sharing a stem.
	return []Inflection{
		{Key: "masu", Form: "来ます", Reading: "きます"},
		{Key: "te", Form: "来て", Reading: "きて"},
		{Key: "ta", Form: "来た", Reading: "きた"},
		{Key: "nai", Form: "来ない", Reading: "こない"},
		{Key: "potential", Form: "来られる", Reading: "こられる"},
	}
}

type godanSuffix struct {
	masu, te, ta, nai, potential string
}

var godanSuffixes = map[string]godanSuffix{
	"う": {"い", "って", "った", "わ", "える"},
	"く": {"き", "いて", "いた", "か", "ける"},
	"ぐ": {"ぎ", "いで", "いだ", "が", "げる"},
	"す": {"し", "して", "した", "さ", "せる"},
	"つ": {"ち", "って", "った", "た", "てる"},
	"ぬ": {"に", "んで", "んだ", "な", "ねる"},
	"ぶ": {"び", "んで", "んだ", "ば", "べる"},
	"む": {"み", "んで", "んだ", "ま", "める"},
	"る": {"り", "って", "った", "ら", "れる"},
}

func conjugateGodan(word, reading string) []Inflection {
	ws, ok1 := stripLastRune(word)
	rs, ok2 := stripLastRune(reading)
	if !ok1 || !ok2 {
		return nil
	}
	ending := lastRune(reading)
	suf, ok := godanSuffixes[ending]
	if !ok {
		return nil
	}
	// 行く is the one common godan verb whose te/ta forms are って/った rather
	// than いて/いた.
	if reading == "いく" || word == "行く" {
		suf.te, suf.ta = "って", "った"
	}
	// ある is negative-suppletive: ない, not あらない.
	naiForm := ws + suf.nai + "ない"
	naiReading := rs + suf.nai + "ない"
	if reading == "ある" {
		naiForm = "ない"
		naiReading = "ない"
	}
	return []Inflection{
		{Key: "masu", Form: ws + suf.masu + "ます", Reading: rs + suf.masu + "ます"},
		{Key: "te", Form: ws + suf.te, Reading: rs + suf.te},
		{Key: "ta", Form: ws + suf.ta, Reading: rs + suf.ta},
		{Key: "nai", Form: naiForm, Reading: naiReading},
		{Key: "potential", Form: ws + suf.potential, Reading: rs + suf.potential},
	}
}

// GenerateInflection creates a multiple-choice question that shows the base
// word and asks for one derived form. target is the correct form; others are
// distractors from the same word (other forms), which keeps the question about
// morphology rather than about guessing an unrelated verb.
func GenerateInflection(word *WordInfo, target Inflection, targetID int64, others []Inflection, explLang string) *Question {
	options := make([]string, 0, 4)
	options = append(options, target.Form)
	seen := map[string]bool{target.Form: true}
	for _, other := range others {
		if len(options) >= 4 {
			break
		}
		if other.Form == "" || seen[other.Form] {
			continue
		}
		seen[other.Form] = true
		options = append(options, other.Form)
	}
	rand.Shuffle(len(options), func(i, j int) { options[i], options[j] = options[j], options[i] })

	label := InflectionLabel(target.Key, explLang)
	return &Question{
		ID:             genID("variant", "inflection", targetID),
		Type:           TypeInflection,
		SubjectType:    "variant",
		SubjectID:      targetID,
		Prompt:         promptPrefix("inflection", explLang) + label,
		Options:        options,
		Answer:         target.Form,
		SubjectWord:    word.Word,
		SubjectReading: word.Reading,
		SubjectMeaning: word.Meaning,
		FormLabel:      label,
	}
}
