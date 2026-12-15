package eklaim

import (
	"testing"
)

func intPtr(v int) *int       { return &v }
func strPtr(v string) *string { return &v }

func hasFlag(flags []ClinicalAuditFlag, code string) (ClinicalAuditFlag, bool) {
	for _, f := range flags {
		if f.Code == code {
			return f, true
		}
	}
	return ClinicalAuditFlag{}, false
}

func TestEvaluateClinicalAuditFlags_All7Rules(t *testing.T) {
	t.Run("1. AUDIT_TB_SITB triggers when TB A15-A19 lacks validated SITB", func(t *testing.T) {
		res := EKlaimGroupingResult{
			Coding: ClaimCoding{
				IDRGDiagnoses: strPtr("A16.2#J18.9"),
				Clinical:      &ClinicalIndicators{SITBNoRegisterPresent: false},
			},
		}
		flags := EvaluateClinicalAuditFlags(res)
		f, ok := hasFlag(flags, "AUDIT_TB_SITB")
		if !ok || f.Severity != AuditSeverityWarning {
			t.Fatalf("expected WARNING AUDIT_TB_SITB, got %+v", flags)
		}

		// Negative case: SITB present & validated
		res.Coding.Clinical = &ClinicalIndicators{SITBNoRegisterPresent: true, SITBValidated: true}
		if _, ok := hasFlag(EvaluateClinicalAuditFlags(res), "AUDIT_TB_SITB"); ok {
			t.Fatal("expected no AUDIT_TB_SITB when SITB is present and validated")
		}
	})

	t.Run("2. AUDIT_HD_DIALIZER_DARAH triggers on N-3-15-0 missing dializer or mismatched kantong_darah", func(t *testing.T) {
		// Missing dializer_single_use
		res := EKlaimGroupingResult{
			INACBGCode: "N-3-15-0",
			Coding:     ClaimCoding{IDRGProcedures: strPtr("39.95")},
		}
		if f, ok := hasFlag(EvaluateClinicalAuditFlags(res), "AUDIT_HD_DIALIZER_DARAH"); !ok || f.Severity != AuditSeverityWarning {
			t.Fatalf("expected WARNING AUDIT_HD_DIALIZER_DARAH, got %+v", EvaluateClinicalAuditFlags(res))
		}

		// Dializer present, transfusion 99.04 present but kantong_darah=0
		res.Coding.IDRGProcedures = strPtr("39.95#99.04+2")
		res.Coding.Clinical = &ClinicalIndicators{DializerSingleUse: intPtr(1), KantongDarah: intPtr(0)}
		if _, ok := hasFlag(EvaluateClinicalAuditFlags(res), "AUDIT_HD_DIALIZER_DARAH"); !ok {
			t.Fatal("expected AUDIT_HD_DIALIZER_DARAH when 99.04 present but kantong_darah=0")
		}

		// Negative case: compliant HD + transfusion
		res.Coding.Clinical = &ClinicalIndicators{DializerSingleUse: intPtr(1), KantongDarah: intPtr(2)}
		if _, ok := hasFlag(EvaluateClinicalAuditFlags(res), "AUDIT_HD_DIALIZER_DARAH"); ok {
			t.Fatal("expected no AUDIT_HD_DIALIZER_DARAH for compliant HD claim")
		}
	})

	t.Run("3. AUDIT_STROKE_ALTEPLASE triggers on mismatch between 99.10 and alteplase_ind", func(t *testing.T) {
		res := EKlaimGroupingResult{
			INACBGCode: "G-4-14-II",
			Coding: ClaimCoding{
				IDRGProcedures: strPtr("99.10"),
				Clinical:       &ClinicalIndicators{AlteplaseInd: intPtr(0)},
			},
		}
		if f, ok := hasFlag(EvaluateClinicalAuditFlags(res), "AUDIT_STROKE_ALTEPLASE"); !ok || f.Severity != AuditSeverityWarning {
			t.Fatalf("expected WARNING AUDIT_STROKE_ALTEPLASE, got %+v", EvaluateClinicalAuditFlags(res))
		}

		// Vice versa: alteplase_ind=1 without 99.10
		res.Coding.IDRGProcedures = strPtr("87.03")
		res.Coding.Clinical.AlteplaseInd = intPtr(1)
		if _, ok := hasFlag(EvaluateClinicalAuditFlags(res), "AUDIT_STROKE_ALTEPLASE"); !ok {
			t.Fatal("expected AUDIT_STROKE_ALTEPLASE when alteplase_ind=1 without 99.10")
		}

		// Negative case: both present
		res.Coding.IDRGProcedures = strPtr("99.10#87.03")
		if _, ok := hasFlag(EvaluateClinicalAuditFlags(res), "AUDIT_STROKE_ALTEPLASE"); ok {
			t.Fatal("expected no AUDIT_STROKE_ALTEPLASE when 99.10 and alteplase_ind=1 align")
		}
	})

	t.Run("4. AUDIT_NEONATE_APGAR triggers for neonate <=1 day or P00-P96 without complete APGAR", func(t *testing.T) {
		res := EKlaimGroupingResult{
			Coding: ClaimCoding{
				IDRGDiagnoses: strPtr("P22.0"),
				Clinical:      &ClinicalIndicators{UmurHari: intPtr(0)},
			},
		}
		if f, ok := hasFlag(EvaluateClinicalAuditFlags(res), "AUDIT_NEONATE_APGAR"); !ok || f.Severity != AuditSeverityWarning {
			t.Fatalf("expected WARNING AUDIT_NEONATE_APGAR, got %+v", EvaluateClinicalAuditFlags(res))
		}

		// Negative case: complete APGAR
		fullScore := &APGARScore{
			Appearance: intPtr(2), Pulse: intPtr(2), Grimace: intPtr(2), Activity: intPtr(2), Respiration: intPtr(2),
		}
		res.Coding.Clinical.APGAR = &APGARSummary{Menit1: fullScore, Menit5: fullScore}
		if _, ok := hasFlag(EvaluateClinicalAuditFlags(res), "AUDIT_NEONATE_APGAR"); ok {
			t.Fatal("expected no AUDIT_NEONATE_APGAR when APGAR menit 1 & 5 are complete")
		}
	})

	t.Run("5. AUDIT_PERSALINAN_SHK triggers for O80-O84 / Z37.* missing persalinan or shk", func(t *testing.T) {
		// Missing persalinan -> WARNING
		res := EKlaimGroupingResult{
			Coding: ClaimCoding{IDRGDiagnoses: strPtr("O80.0#Z37.0")},
		}
		if f, ok := hasFlag(EvaluateClinicalAuditFlags(res), "AUDIT_PERSALINAN_SHK"); !ok || f.Severity != AuditSeverityWarning {
			t.Fatalf("expected WARNING AUDIT_PERSALINAN_SHK, got %+v", EvaluateClinicalAuditFlags(res))
		}

		// Persalinan present but SHK empty -> INFO
		res.Coding.Clinical = &ClinicalIndicators{
			Persalinan: &PersalinanSummary{DeliveryCount: 1},
		}
		if f, ok := hasFlag(EvaluateClinicalAuditFlags(res), "AUDIT_PERSALINAN_SHK"); !ok || f.Severity != AuditSeverityInfo {
			t.Fatalf("expected INFO AUDIT_PERSALINAN_SHK when SHK empty, got %+v", EvaluateClinicalAuditFlags(res))
		}

		// Negative case: Persalinan & SHK populated
		res.Coding.Clinical.Persalinan.SHKSpesimenAmbil = "ya"
		if _, ok := hasFlag(EvaluateClinicalAuditFlags(res), "AUDIT_PERSALINAN_SHK"); ok {
			t.Fatal("expected no AUDIT_PERSALINAN_SHK when persalinan & SHK present")
		}
	})

	t.Run("6. AUDIT_UPGRADE_CLASS triggers CRITICAL for Kelas 3 upgrade or VVIP without payor", func(t *testing.T) {
		res := EKlaimGroupingResult{
			Coding: ClaimCoding{
				Clinical: &ClinicalIndicators{
					UpgradeClassInd:   intPtr(1),
					KelasRawat:        "3",
					UpgradeClassClass: "kelas_1",
				},
			},
		}
		if f, ok := hasFlag(EvaluateClinicalAuditFlags(res), "AUDIT_UPGRADE_CLASS"); !ok || f.Severity != AuditSeverityCritical {
			t.Fatalf("expected CRITICAL AUDIT_UPGRADE_CLASS for Kelas 3 upgrade, got %+v", EvaluateClinicalAuditFlags(res))
		}

		// VVIP without payor
		res.Coding.Clinical = &ClinicalIndicators{
			UpgradeClassInd:   intPtr(1),
			KelasRawat:        "1",
			UpgradeClassClass: "vvip",
			UpgradeClassPayor: "",
		}
		if f, ok := hasFlag(EvaluateClinicalAuditFlags(res), "AUDIT_UPGRADE_CLASS"); !ok || f.Severity != AuditSeverityCritical {
			t.Fatalf("expected CRITICAL AUDIT_UPGRADE_CLASS for VVIP without payor, got %+v", EvaluateClinicalAuditFlags(res))
		}

		// Negative case: Kelas 1 -> VVIP with valid payor
		res.Coding.Clinical.UpgradeClassPayor = "peserta"
		if _, ok := hasFlag(EvaluateClinicalAuditFlags(res), "AUDIT_UPGRADE_CLASS"); ok {
			t.Fatal("expected no AUDIT_UPGRADE_CLASS for valid Kelas 1 -> VVIP with payor")
		}
	})

	t.Run("7. AUDIT_IDRG_UNGROUPABLE triggers CRITICAL with 17-code catalog hint", func(t *testing.T) {
		res := EKlaimGroupingResult{
			Coding: ClaimCoding{
				IDRG: &GroupingSummary{
					Code:                  "3615229",
					State:                 GroupingUngroupable,
					UngroupableReasonCode: "3615229",
				},
			},
		}
		f, ok := hasFlag(EvaluateClinicalAuditFlags(res), "AUDIT_IDRG_UNGROUPABLE")
		if !ok || f.Severity != AuditSeverityCritical {
			t.Fatalf("expected CRITICAL AUDIT_IDRG_UNGROUPABLE, got %+v", EvaluateClinicalAuditFlags(res))
		}
		if f.ActionHint == "" {
			t.Error("expected non-empty ActionHint from 17-code catalog")
		}

		// Negative case: valid AVAILABLE iDRG
		res.Coding.IDRG = &GroupingSummary{Code: "04102", State: GroupingAvailable}
		if _, ok := hasFlag(EvaluateClinicalAuditFlags(res), "AUDIT_IDRG_UNGROUPABLE"); ok {
			t.Fatal("expected no AUDIT_IDRG_UNGROUPABLE for AVAILABLE iDRG")
		}
	})
}
