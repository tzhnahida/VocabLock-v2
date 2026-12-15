package api

import "testing"

func TestNormalizeAIAnswer(t *testing.T) {
	options := []string{
		"南口で曲がりたいです。",
		"南口で曲がるたいです。",
		"南口で曲がりますたいです。",
	}
	got := normalizeAIAnswer("南口で曲がりたいです。 — 「〜たい」必须接在ます形词干后。", options)
	if got != options[0] {
		t.Fatalf("answer = %q, want %q", got, options[0])
	}
	if got := normalizeAIAnswer("南口で曲がるたいです。", options); got != options[1] {
		t.Fatalf("exact answer = %q, want %q", got, options[1])
	}
	longest := []string{"行きました", "行きました。"}
	if got := normalizeAIAnswer("行きました。 — 过去式", longest); got != "行きました。" {
		t.Fatalf("longest prefix = %q, want 行きました。", got)
	}
	if got := normalizeAIAnswer("not an option", options); got != "not an option" {
		t.Fatalf("unmatched answer = %q", got)
	}
}
