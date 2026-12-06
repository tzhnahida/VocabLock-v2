package ai

import (
	"strings"
	"testing"
)

func TestPlanPromptNeverAsksDirectionQuestion(t *testing.T) {
	pt, err := LoadPrompt("plan")
	if err != nil {
		t.Fatalf("load plan prompt: %v", err)
	}
	msgs, err := pt.BuildMessages(&PromptVars{
		TeacherRole:     "teacher",
		ExplanationLang: "zh-CN",
		Language:        "ja",
		Level:           "N5",
		SessionStats:    "{}",
		WeakPoints:      "",
		TrendData:       "stable",
	})
	if err != nil {
		t.Fatalf("build messages: %v", err)
	}
	for _, m := range msgs {
		if strings.Contains(strings.ToLower(m.Content), "direction_question") {
			t.Fatalf("daily plan prompt still asks direction_question: %s", m.Content)
		}
	}
}
