package engine

import "testing"

func TestPlanSessionFitsBudget(t *testing.T) {
	// 20 questions, half choice (1 unit) half grammar (5 units):
	// average = 3 units → 10 minutes = 60 units fits 20 questions.
	plan := PlanSession(20, 10, map[string]int{"choice": 50, "grammar": 50}, []QuestionType{TypeChoice, TypeGrammar})
	if plan.Total != 20 {
		t.Fatalf("total = %d, want 20", plan.Total)
	}
	if plan.Quotas[TypeChoice]+plan.Quotas[TypeGrammar] != 20 {
		t.Errorf("quotas = %v", plan.Quotas)
	}
}

func TestPlanSessionCutsQuestionsWhenOverBudget(t *testing.T) {
	// 20 questions averaging 3 units = 60 units; a 5-minute budget is 30
	// units, so only 10 questions fit.
	plan := PlanSession(20, 5, map[string]int{"choice": 50, "grammar": 50}, []QuestionType{TypeChoice, TypeGrammar})
	if plan.Total != 10 {
		t.Fatalf("total = %d, want 10", plan.Total)
	}
}

func TestPlanSessionKeepsTargetWhenTimeIsShort(t *testing.T) {
	// 8 choice questions cost 8 units; a 60-minute budget does not inflate.
	plan := PlanSession(8, 60, map[string]int{"choice": 1}, []QuestionType{TypeChoice})
	if plan.Total != 8 {
		t.Fatalf("total = %d, want 8", plan.Total)
	}
}

func TestPlanSessionGivesUnlistedTypesAQuota(t *testing.T) {
	// The daily plan names no read_word ratio, but the only early-stage cards
	// available are choice and read_word. read_word must not be starved.
	plan := PlanSession(12, 0, map[string]int{"choice": 30, "fill": 20}, []QuestionType{TypeChoice, TypeReadWord})
	if plan.Total != 12 {
		t.Fatalf("total = %d, want 12", plan.Total)
	}
	if plan.Quotas[TypeReadWord] == 0 {
		t.Fatalf("read_word quota = 0 in %v", plan.Quotas)
	}
	if plan.Quotas[TypeChoice]+plan.Quotas[TypeReadWord] != 12 {
		t.Fatalf("quotas = %v", plan.Quotas)
	}
}

func TestPlanSessionRespectsExplicitZero(t *testing.T) {
	plan := PlanSession(10, 0, map[string]int{"choice": 1, "fill": 0}, []QuestionType{TypeChoice, TypeFill})
	if plan.Quotas[TypeFill] != 0 {
		t.Fatalf("explicit zero ignored: %v", plan.Quotas)
	}
}

func TestPlanSessionEqualSharesWithoutWeights(t *testing.T) {
	plan := PlanSession(9, 0, nil, []QuestionType{TypeChoice, TypeFill, TypeSpelling})
	if plan.Total != 9 {
		t.Fatalf("total = %d", plan.Total)
	}
	sum := 0
	for _, q := range plan.Quotas {
		sum += q
	}
	if sum != 9 {
		t.Errorf("quota sum = %d, want 9", sum)
	}
	if plan.Quotas[TypeChoice] == 0 || plan.Quotas[TypeFill] == 0 {
		t.Errorf("equal shares got zero quota: %v", plan.Quotas)
	}
}
