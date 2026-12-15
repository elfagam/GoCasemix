package coding

import (
	"encoding/json"
	"strings"
	"testing"
)

func boolPtr(b bool) *bool { return &b }
func intPtr(i int) *int    { return &i }

func findRule(suggestions []AssistSuggestion, ruleCode string) (AssistSuggestion, bool) {
	for _, s := range suggestions {
		if s.RuleCode == ruleCode {
			return s, true
		}
	}
	return AssistSuggestion{}, false
}

func TestEvaluateAssistRules_Group1_UngroupableShield(t *testing.T) {
	t.Run("stent insertion without count -> BLOCKER SHIELD_3615229", func(t *testing.T) {
		findings := []Finding{{Input: CodeInput{Code: "39.90", Kind: Procedure}}}
		got := EvaluateAssistRules(IDRG, findings, nil)
		s, ok := findRule(got, "SHIELD_3615229")
		if !ok || s.Severity != AssistSeverityBlocker || s.ActionType != AssistActionAddCode {
			t.Fatalf("expected BLOCKER SHIELD_3615229, got %+v", got)
		}

		// Negative: with stent count 00.45
		findings = append(findings, Finding{Input: CodeInput{Code: "00.45", Kind: Procedure}})
		if _, ok := findRule(EvaluateAssistRules(IDRG, findings, nil), "SHIELD_3615229"); ok {
			t.Fatal("expected no SHIELD_3615229 when 00.45 is present")
		}
	})

	t.Run("stent count without insertion -> BLOCKER SHIELD_3615329", func(t *testing.T) {
		findings := []Finding{{Input: CodeInput{Code: "00.46", Kind: Procedure}}}
		if s, ok := findRule(EvaluateAssistRules(IDRG, findings, nil), "SHIELD_3615329"); !ok || s.Severity != AssistSeverityBlocker {
			t.Fatalf("expected BLOCKER SHIELD_3615329, got %+v", EvaluateAssistRules(IDRG, findings, nil))
		}
	})

	t.Run("angioplasty without vessel count -> BLOCKER SHIELD_3615429", func(t *testing.T) {
		findings := []Finding{{Input: CodeInput{Code: "00.66", Kind: Procedure}}}
		if s, ok := findRule(EvaluateAssistRules(IDRG, findings, nil), "SHIELD_3615429"); !ok || s.Severity != AssistSeverityBlocker {
			t.Fatalf("expected BLOCKER SHIELD_3615429, got %+v", EvaluateAssistRules(IDRG, findings, nil))
		}
		findings = append(findings, Finding{Input: CodeInput{Code: "00.41", Kind: Procedure}})
		if _, ok := findRule(EvaluateAssistRules(IDRG, findings, nil), "SHIELD_3615429"); ok {
			t.Fatal("expected no SHIELD_3615429 when 00.41 is present")
		}
	})

	t.Run("radiotherapy Z51.0 <-> 92.20-92.27", func(t *testing.T) {
		f1 := []Finding{{Input: CodeInput{Code: "Z51.0", Kind: Diagnosis, Primary: true}}}
		if _, ok := findRule(EvaluateAssistRules(IDRG, f1, nil), "SHIELD_36001X9"); !ok {
			t.Fatal("expected SHIELD_36001X9 for Z51.0 without radiotherapy proc")
		}
		f2 := []Finding{{Input: CodeInput{Code: "92.24", Kind: Procedure}}}
		if _, ok := findRule(EvaluateAssistRules(IDRG, f2, nil), "SHIELD_36002X9"); !ok {
			t.Fatal("expected SHIELD_36002X9 for 92.24 without Z51.0")
		}
		fBoth := append(f1, f2...)
		got := EvaluateAssistRules(IDRG, fBoth, nil)
		if _, ok := findRule(got, "SHIELD_36001X9"); ok {
			t.Fatal("unexpected SHIELD_36001X9 when both present")
		}
		if _, ok := findRule(got, "SHIELD_36002X9"); ok {
			t.Fatal("unexpected SHIELD_36002X9 when both present")
		}
	})

	t.Run("chemotherapy 99.25 without Z51.1 -> BLOCKER SHIELD_36003X9", func(t *testing.T) {
		findings := []Finding{{Input: CodeInput{Code: "99.25", Kind: Procedure}}}
		if _, ok := findRule(EvaluateAssistRules(IDRG, findings, nil), "SHIELD_36003X9"); !ok {
			t.Fatal("expected SHIELD_36003X9")
		}
	})

	t.Run("rehab Z50.* without consult & proc -> SHIELD_3635929 & SHIELD_3635129", func(t *testing.T) {
		findings := []Finding{{Input: CodeInput{Code: "Z50.1", Kind: Diagnosis, Primary: true}}}
		got := EvaluateAssistRules(IDRG, findings, nil)
		if _, ok := findRule(got, "SHIELD_3635929"); !ok {
			t.Fatal("expected SHIELD_3635929")
		}
		if _, ok := findRule(got, "SHIELD_3635129"); !ok {
			t.Fatal("expected SHIELD_3635129")
		}
	})

	t.Run("TB drug resistance U82-U85 <-> episode U84.31-U84.35", func(t *testing.T) {
		f1 := []Finding{
			{Input: CodeInput{Code: "A15.0", Kind: Diagnosis, Primary: true}},
			{Input: CodeInput{Code: "U84.31", Kind: Diagnosis}},
		}
		if _, ok := findRule(EvaluateAssistRules(IDRG, f1, nil), "SHIELD_3614129"); !ok {
			t.Fatal("expected SHIELD_3614129")
		}
		f2 := []Finding{
			{Input: CodeInput{Code: "A16.2", Kind: Diagnosis, Primary: true}},
			{Input: CodeInput{Code: "U82.20", Kind: Diagnosis}},
		}
		if _, ok := findRule(EvaluateAssistRules(IDRG, f2, nil), "SHIELD_3614229"); !ok {
			t.Fatal("expected SHIELD_3614229")
		}
	})

	t.Run("cataract extraction without lens insertion -> REVIEW SHIELD_36120X1", func(t *testing.T) {
		findings := []Finding{{Input: CodeInput{Code: "13.41", Kind: Procedure}}}
		if _, ok := findRule(EvaluateAssistRules(IDRG, findings, nil), "SHIELD_36120X1"); !ok {
			t.Fatal("expected SHIELD_36120X1")
		}
	})

	t.Run("cardiovascular major & defibrillator shields", func(t *testing.T) {
		f1 := []Finding{{Input: CodeInput{Code: "36.11", Kind: Procedure}}}
		if _, ok := findRule(EvaluateAssistRules(IDRG, f1, nil), "SHIELD_3615029_3615129"); !ok {
			t.Fatal("expected SHIELD_3615029_3615129")
		}
		f2 := []Finding{{Input: CodeInput{Code: "37.94", Kind: Procedure}}}
		if _, ok := findRule(EvaluateAssistRules(IDRG, f2, nil), "SHIELD_3615529"); !ok {
			t.Fatal("expected SHIELD_3615529")
		}
	})
}

func TestEvaluateAssistRules_Groups2To4(t *testing.T) {
	t.Run("Group 2: DU asterisk / primary_allowed=false & .9 unspecified", func(t *testing.T) {
		fAsterisk := []Finding{{
			Input: CodeInput{Code: "D63.8", Kind: Diagnosis, Primary: true},
			IDRG:  &Entry{Code: "D63.8", Kind: Diagnosis, Valid: true, Asterisk: true, Primary: boolPtr(false)},
		}}
		if s, ok := findRule(EvaluateAssistRules(IDRG, fAsterisk, nil), "DU_INVALID_PRIMARY"); !ok || s.Severity != AssistSeverityBlocker {
			t.Fatalf("expected BLOCKER DU_INVALID_PRIMARY, got %+v", EvaluateAssistRules(IDRG, fAsterisk, nil))
		}

		fDot9 := []Finding{{
			Input: CodeInput{Code: "J18.9", Kind: Diagnosis, Primary: true},
			IDRG:  &Entry{Code: "J18.9", Kind: Diagnosis, Valid: true, Primary: boolPtr(true)},
		}}
		if s, ok := findRule(EvaluateAssistRules(IDRG, fDot9, nil), "DU_UNSPECIFIED_DOT9"); !ok || s.ActionType != AssistActionCreateDPJPQuery {
			t.Fatalf("expected INFO DU_UNSPECIFIED_DOT9 with CREATE_DPJP_QUERY, got %+v", EvaluateAssistRules(IDRG, fDot9, nil))
		}
	})

	t.Run("Group 3: iDRG IM drift & # to +N multiplicity conversion", func(t *testing.T) {
		findings := []Finding{
			{
				Input:  CodeInput{Code: "90.090", Kind: Procedure},
				IDRG:   &Entry{Code: "90.090", Kind: Procedure, Valid: true, IM: true},
				INACBG: nil,
			},
			{Input: CodeInput{Code: "86.22", Kind: Procedure}},
			{Input: CodeInput{Code: "86.22", Kind: Procedure}},
		}
		got := EvaluateAssistRules(IDRG, findings, nil)
		if _, ok := findRule(got, "DRIFT_IDRG_IM_E2101"); !ok {
			t.Fatalf("expected DRIFT_IDRG_IM_E2101, got %+v", got)
		}
		sMult, ok := findRule(got, "PROC_CONVERT_MULTIPLICITY")
		if !ok || sMult.ActionType != AssistActionConvertMultiplicity || sMult.ActionPayload["target_token"] != "86.22+2" {
			t.Fatalf("expected PROC_CONVERT_MULTIPLICITY -> 86.22+2, got %+v", sMult)
		}
	})

	t.Run("Group 4: Conditional 5.10.x clinical reminders", func(t *testing.T) {
		findings := []Finding{
			{Input: CodeInput{Code: "A16.2", Kind: Diagnosis, Primary: true}},
			{Input: CodeInput{Code: "I63.9", Kind: Diagnosis}},
			{Input: CodeInput{Code: "O80.0", Kind: Diagnosis}},
			{Input: CodeInput{Code: "39.95", Kind: Procedure}},
		}
		ctx := &CheckContext{JenisRawat: "RI", UmurHari: intPtr(1), Gender: "P"}
		got := EvaluateAssistRules(IDRG, findings, ctx)
		for _, want := range []string{
			"COND_TB_SITB_E2066",
			"COND_HD_DIALIZER_DARAH",
			"COND_STROKE_ALTEPLASE",
			"COND_PERSALINAN_SHK",
			"COND_PERINATAL_APGAR",
		} {
			if _, ok := findRule(got, want); !ok {
				t.Errorf("expected conditional reminder %s in %+v", want, got)
			}
		}
	})
}

func TestEvaluateAssistRules_AntiFraudNeutralityGuard(t *testing.T) {
	// Trigger every rule family simultaneously and verify ZERO forbidden anti-fraud terms appear.
	findings := []Finding{
		{Input: CodeInput{Code: "D63.8", Kind: Diagnosis, Primary: true}, IDRG: &Entry{Code: "D63.8", Valid: true, Asterisk: true, Primary: boolPtr(false)}},
		{Input: CodeInput{Code: "J18.9", Kind: Diagnosis, Primary: true}, IDRG: &Entry{Code: "J18.9", Valid: true, Primary: boolPtr(true)}},
		{Input: CodeInput{Code: "A15.0", Kind: Diagnosis}},
		{Input: CodeInput{Code: "U84.31", Kind: Diagnosis}},
		{Input: CodeInput{Code: "Z50.1", Kind: Diagnosis}},
		{Input: CodeInput{Code: "Z51.0", Kind: Diagnosis}},
		{Input: CodeInput{Code: "I63.4", Kind: Diagnosis}},
		{Input: CodeInput{Code: "O80.0", Kind: Diagnosis}},
		{Input: CodeInput{Code: "P22.0", Kind: Diagnosis}},
		{Input: CodeInput{Code: "39.90", Kind: Procedure}},
		{Input: CodeInput{Code: "00.66", Kind: Procedure}},
		{Input: CodeInput{Code: "99.25", Kind: Procedure}},
		{Input: CodeInput{Code: "13.41", Kind: Procedure}},
		{Input: CodeInput{Code: "36.11", Kind: Procedure}},
		{Input: CodeInput{Code: "37.94", Kind: Procedure}},
		{Input: CodeInput{Code: "39.95", Kind: Procedure}},
		{Input: CodeInput{Code: "86.22", Kind: Procedure}},
		{Input: CodeInput{Code: "86.22", Kind: Procedure}},
		{Input: CodeInput{Code: "90.090", Kind: Procedure}, IDRG: &Entry{Code: "90.090", Valid: true, IM: true}},
	}
	suggestions := EvaluateAssistRules(IDRG, findings, &CheckContext{JenisRawat: "RI", UmurHari: intPtr(0), Gender: "L"})
	if len(suggestions) < 10 {
		t.Fatalf("expected comprehensive rule firing, got only %d suggestions", len(suggestions))
	}

	raw, err := json.Marshal(suggestions)
	if err != nil {
		t.Fatalf("marshal suggestions: %v", err)
	}
	lower := strings.ToLower(string(raw))
	forbidden := []string{
		"tarif", "rupiah", "upcoding", "naik kelas", "severity lebih tinggi",
		"severity naik", "lebih mahal", "keuntungan", "klaim lebih besar",
	}
	for _, word := range forbidden {
		if strings.Contains(lower, word) {
			t.Errorf("Anti-Fraud Neutrality violation: suggestions contain forbidden term %q", word)
		}
	}
}

func BenchmarkEvaluateAssistRules(b *testing.B) {
	findings := []Finding{
		{Input: CodeInput{Code: "I63.9", Kind: Diagnosis, Primary: true}, IDRG: &Entry{Code: "I63.9", Valid: true, Primary: boolPtr(true)}},
		{Input: CodeInput{Code: "A16.2", Kind: Diagnosis}, IDRG: &Entry{Code: "A16.2", Valid: true}},
		{Input: CodeInput{Code: "39.90", Kind: Procedure}, IDRG: &Entry{Code: "39.90", Valid: true}},
		{Input: CodeInput{Code: "86.22", Kind: Procedure}, IDRG: &Entry{Code: "86.22", Valid: true}},
		{Input: CodeInput{Code: "86.22", Kind: Procedure}, IDRG: &Entry{Code: "86.22", Valid: true}},
		{Input: CodeInput{Code: "90.090", Kind: Procedure}, IDRG: &Entry{Code: "90.090", Valid: true, IM: true}},
	}
	ctx := &CheckContext{JenisRawat: "RI", UmurHari: intPtr(45), Gender: "L"}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = EvaluateAssistRules(IDRG, findings, ctx)
	}
}
