package engine

import "testing"

func formsByKey(forms []Inflection) map[string]Inflection {
	out := make(map[string]Inflection, len(forms))
	for _, f := range forms {
		out[f.Key] = f
	}
	return out
}

func TestJapaneseInflectionsRegularClasses(t *testing.T) {
	cases := []struct {
		name                      string
		word, reading, pos        string
		wantMasu, wantTe, wantNai string
	}{
		{"ichidan", "食べる", "たべる", "v1", "食べます", "食べて", "食べない"},
		{"godan", "待つ", "まつ", "v5t", "待ちます", "待って", "待たない"},
		{"godan-u", "買う", "かう", "v5u", "買います", "買って", "買わない"},
		{"godan-iku", "行く", "いく", "v5k-s", "行きます", "行って", "行かない"},
		{"suru-compound", "勉強する", "べんきょうする", "サ変", "勉強します", "勉強して", "勉強しない"},
		{"kuru", "来る", "くる", "カ変", "来ます", "来て", "来ない"},
		{"aru-negative", "ある", "ある", "v5r", "あります", "あって", "ない"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			forms := formsByKey(JapaneseInflections(tc.word, tc.reading, tc.pos))
			if got := forms["masu"].Form; got != tc.wantMasu {
				t.Errorf("masu = %q, want %q", got, tc.wantMasu)
			}
			if got := forms["te"].Form; got != tc.wantTe {
				t.Errorf("te = %q, want %q", got, tc.wantTe)
			}
			if got := forms["nai"].Form; got != tc.wantNai {
				t.Errorf("nai = %q, want %q", got, tc.wantNai)
			}
		})
	}
}

func TestJapaneseInflectionsRejectsNonVerb(t *testing.T) {
	if got := JapaneseInflections("猫", "ねこ", "n"); got != nil {
		t.Fatalf("non-verb produced forms: %#v", got)
	}
}

func TestGenerateInflectionUsesTaughtFormSet(t *testing.T) {
	info := &WordInfo{ID: 7, Word: "待つ", Reading: "まつ", Meaning: "等待"}
	target := Inflection{Key: "te", Form: "待って", Reading: "まって"}
	others := []Inflection{
		{Key: "masu", Form: "待ちます", Reading: "まちます"},
		{Key: "ta", Form: "待った", Reading: "まった"},
		{Key: "nai", Form: "待たない", Reading: "またない"},
	}
	q := GenerateInflection(info, target, 99, others, "zh")
	if q.Type != TypeInflection || q.SubjectType != "variant" || q.SubjectID != 99 {
		t.Fatalf("question identity = %s/%s/%d", q.Type, q.SubjectType, q.SubjectID)
	}
	if q.Answer != "待って" || len(q.Options) != 4 {
		t.Fatalf("answer=%q options=%v", q.Answer, q.Options)
	}
	if q.SubjectWord != "待つ" || q.FormLabel != "て形" {
		t.Fatalf("payload word=%q label=%q", q.SubjectWord, q.FormLabel)
	}
	seen := map[string]bool{}
	for _, opt := range q.Options {
		if seen[opt] {
			t.Fatalf("duplicate option %q", opt)
		}
		seen[opt] = true
	}
	if !seen[q.Answer] {
		t.Fatalf("answer %q missing from options %v", q.Answer, q.Options)
	}
}
