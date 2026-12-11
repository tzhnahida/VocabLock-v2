package api

import "testing"

func TestConciseGrammarTitle(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"plain", "ます形", "ます形"},
		{"english gloss and examples", "ます形 (polite present/future): 食べます、飲みます、行きます", "ます形"},
		{"fullwidth gloss", "ます形（polite present/future）", "ます形"},
		{"example list only", "～ている: 食べている、飲んでいる", "～ている"},
		{"short numbered label", "N5: ます形", "N5: ます形"},
		{"empty", "   ", ""},
		{"chinese parenthetical is content", "ます形（礼貌体）", "ます形（礼貌体）"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := conciseGrammarTitle(tt.in); got != tt.want {
				t.Fatalf("conciseGrammarTitle(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}
