package eklaim

import (
	"fmt"
	"strconv"
	"strings"
)

const (
	AuditSeverityInfo     = "INFO"
	AuditSeverityWarning  = "WARNING"
	AuditSeverityCritical = "CRITICAL"
)

// ClinicalAuditFlag represents a deterministic, Zero-PII pre-audit signal
// evaluated from an E-Klaim 5.10.x grouping result.
type ClinicalAuditFlag struct {
	Code       string `json:"code"`
	Severity   string `json:"severity"`
	Category   string `json:"category"`
	Message    string `json:"message"`
	ActionHint string `json:"action_hint,omitempty"`
}

// EvaluateClinicalAuditFlags runs all 7 conditional E-Klaim 5.10.x clinical audit rules
// as a pure, deterministic, Zero-PII function.
func EvaluateClinicalAuditFlags(res EKlaimGroupingResult) []ClinicalAuditFlag {
	var flags []ClinicalAuditFlag

	diagnoses := collectCodingTokens(res.Coding.IDRGDiagnoses, res.Coding.INACBGDiagnoses)
	procedures := collectProcedureBaseTokens(res.Coding.IDRGProcedures, res.Coding.INACBGProcedures)
	ci := res.Coding.Clinical

	inaCBGCode := strings.ToUpper(strings.TrimSpace(res.INACBGCode))
	if inaCBGCode == "" && res.Coding.INACBG != nil {
		inaCBGCode = strings.ToUpper(strings.TrimSpace(res.Coding.INACBG.Code))
	}

	// 1. TB / SITB Compliance (AUDIT_TB_SITB)
	if hasDiagnosisPrefixRange(diagnoses, 'A', 15, 19) {
		if ci == nil || !ci.SITBNoRegisterPresent || !ci.SITBValidated {
			flags = append(flags, ClinicalAuditFlag{
				Code:       "AUDIT_TB_SITB",
				Severity:   AuditSeverityWarning,
				Category:   "TB_SITB",
				Message:    "Diagnosis TB (A15–A19) terdeteksi; pastikan nomor register SITB telah tervalidasi di E-Klaim.",
				ActionHint: "Lengkapi dan validasi nomor register SITB pada aplikasi E-Klaim sebelum finalisasi klaim.",
			})
		}
	}

	// 2. Hemodialysis N-3-15-0 (AUDIT_HD_DIALIZER_DARAH)
	isHD := inaCBGCode == "N-3-15-0" || hasToken(procedures, "39.95")
	if isHD {
		hasTransfusion := hasToken(procedures, "99.04")
		dializerMissing := ci == nil || ci.DializerSingleUse == nil
		kantongMismatch := false
		if hasTransfusion {
			kantongMismatch = ci == nil || ci.KantongDarah == nil || *ci.KantongDarah <= 0
		} else if ci != nil && ci.KantongDarah != nil && *ci.KantongDarah > 0 {
			kantongMismatch = true
		}
		if dializerMissing || kantongMismatch {
			hint := "Pastikan indikator dializer_single_use (0/1) diisi."
			if kantongMismatch {
				hint = "Pastikan jumlah kantong_darah selaras dengan kode prosedur transfusi 99.04 serta dializer_single_use terisi."
			}
			flags = append(flags, ClinicalAuditFlag{
				Code:       "AUDIT_HD_DIALIZER_DARAH",
				Severity:   AuditSeverityWarning,
				Category:   "HEMODIALYSIS",
				Message:    "Kasus Hemodialisis (N-3-15-0 / 39.95) memerlukan kelengkapan indikator dializer dan kesesuaian kantong darah.",
				ActionHint: hint,
			})
		}
	}

	// 3. Stroke Alteplase G-4-14-* (AUDIT_STROKE_ALTEPLASE)
	if strings.HasPrefix(inaCBGCode, "G-4-14-") {
		hasThrombolysis := hasToken(procedures, "99.10")
		alteplaseActive := ci != nil && ci.AlteplaseInd != nil && *ci.AlteplaseInd == 1
		if hasThrombolysis != alteplaseActive {
			flags = append(flags, ClinicalAuditFlag{
				Code:       "AUDIT_STROKE_ALTEPLASE",
				Severity:   AuditSeverityWarning,
				Category:   "STROKE",
				Message:    "Ketidaksesuaian antara prosedur trombolisis (99.10) dan indikator alteplase_ind pada kasus stroke (G-4-14-*).",
				ActionHint: "Verifikasi pemberian alteplase pada resume medis: samakan kode prosedur 99.10 dengan alteplase_ind (0/1).",
			})
		}
	}

	// 4. Neonate <= 1 Day APGAR (AUDIT_NEONATE_APGAR)
	isNewbornAge := ci != nil && ci.UmurHari != nil && *ci.UmurHari <= 1
	isPerinatalNewborn := hasDiagnosisPrefixRange(diagnoses, 'P', 0, 96) && (ci == nil || ci.UmurHari == nil || *ci.UmurHari <= 28)
	if isNewbornAge || isPerinatalNewborn {
		if ci == nil || !isAPGARComplete(ci.APGAR) {
			flags = append(flags, ClinicalAuditFlag{
				Code:       "AUDIT_NEONATE_APGAR",
				Severity:   AuditSeverityWarning,
				Category:   "NEONATE",
				Message:    "Kasus neonatus (≤1 hari / diagnosis perinatal P00–P96) belum memiliki skor APGAR menit 1 dan menit 5 lengkap.",
				ActionHint: "Lengkapi seluruh komponen skor APGAR (menit 1 dan menit 5) pada E-Klaim.",
			})
		}
	}

	// 5. Obstetrics / Delivery & SHK (AUDIT_PERSALINAN_SHK)
	if hasDiagnosisPrefixRange(diagnoses, 'O', 80, 84) || hasDiagnosisPrefix(diagnoses, "Z37") {
		if ci == nil || ci.Persalinan == nil {
			flags = append(flags, ClinicalAuditFlag{
				Code:       "AUDIT_PERSALINAN_SHK",
				Severity:   AuditSeverityWarning,
				Category:   "OBSTETRICS",
				Message:    "Diagnosis persalinan (O80–O84 / Z37.*) terdeteksi namun data klinis persalinan belum tercatat di E-Klaim.",
				ActionHint: "Lengkapi data persalinan (usia kehamilan, GPA, onset kontraksi, dan status SHK) pada E-Klaim.",
			})
		} else if strings.TrimSpace(ci.Persalinan.SHKSpesimenAmbil) == "" {
			flags = append(flags, ClinicalAuditFlag{
				Code:       "AUDIT_PERSALINAN_SHK",
				Severity:   AuditSeverityInfo,
				Category:   "OBSTETRICS",
				Message:    "Data persalinan tercatat, namun status pengambilan spesimen SHK (shk_spesimen_ambil) belum terisi.",
				ActionHint: "Lengkapi status skrining hipotiroid kongenital (SHK) pada data persalinan E-Klaim.",
			})
		}
	}

	// 6. Upgrade Class / vvip / Kelas 3 Rule (AUDIT_UPGRADE_CLASS)
	if ci != nil && ci.UpgradeClassInd != nil && *ci.UpgradeClassInd == 1 {
		kelas3Upgrade := strings.TrimSpace(ci.KelasRawat) == "3"
		vvipNoPayor := strings.EqualFold(strings.TrimSpace(ci.UpgradeClassClass), "vvip") && strings.TrimSpace(ci.UpgradeClassPayor) == ""
		if kelas3Upgrade || vvipNoPayor {
			msg := "Anomali naik kelas rawat: peserta Kelas 3 BPJS tidak berhak naik kelas."
			hint := "Verifikasi hak kelas rawat peserta (kelas_rawat) dan nonaktifkan upgrade_class_ind bila tidak berhak."
			if !kelas3Upgrade && vvipNoPayor {
				msg = "Anomali naik kelas rawat ke VVIP tanpa penjamin selisih biaya (upgrade_class_payor) yang valid."
				hint = "Isi upgrade_class_payor (misal: peserta/pemberi_kerja/asuransi_tambahan) untuk naik kelas VVIP."
			}
			flags = append(flags, ClinicalAuditFlag{
				Code:       "AUDIT_UPGRADE_CLASS",
				Severity:   AuditSeverityCritical,
				Category:   "UPGRADE_CLASS",
				Message:    msg,
				ActionHint: hint,
			})
		}
	}

	// 7. iDRG Ungroupable (AUDIT_IDRG_UNGROUPABLE)
	if res.Coding.IDRG != nil && (res.Coding.IDRG.Ungroupable() || InvalidIDRGCode(res.Coding.IDRG.Code)) {
		code := firstNonEmpty(res.Coding.IDRG.UngroupableReasonCode, res.Coding.IDRG.Code)
		msg := fmt.Sprintf("Hasil iDRG ungroupable (%s).", code)
		hint := "Periksa kesesuaian diagnosis utama, usia/jenis kelamin, dan kode prosedur penyerta."
		if info, ok := LookupIDRGUngroupable(code); ok {
			msg = fmt.Sprintf("iDRG Ungroupable (%s — %s): %s.", info.Code, info.Title, info.Cause)
			hint = info.Recommendation
		}
		flags = append(flags, ClinicalAuditFlag{
			Code:       "AUDIT_IDRG_UNGROUPABLE",
			Severity:   AuditSeverityCritical,
			Category:   "IDRG_UNGROUPABLE",
			Message:    msg,
			ActionHint: hint,
		})
	}

	return flags
}

func collectCodingTokens(lists ...*string) []string {
	var out []string
	for _, ptr := range lists {
		if ptr == nil || strings.TrimSpace(*ptr) == "" {
			continue
		}
		for _, tok := range strings.Split(*ptr, "#") {
			if t := strings.ToUpper(strings.TrimSpace(tok)); t != "" {
				out = append(out, t)
			}
		}
	}
	return out
}

func collectProcedureBaseTokens(lists ...*string) []string {
	raw := collectCodingTokens(lists...)
	out := make([]string, 0, len(raw))
	for _, tok := range raw {
		if plus := strings.IndexByte(tok, '+'); plus > 0 {
			tok = tok[:plus]
		}
		if tok != "" {
			out = append(out, tok)
		}
	}
	return out
}

func hasToken(tokens []string, want string) bool {
	target := strings.ToUpper(strings.TrimSpace(want))
	targetNoDot := strings.ReplaceAll(target, ".", "")
	for _, tok := range tokens {
		if tok == target || strings.ReplaceAll(tok, ".", "") == targetNoDot {
			return true
		}
	}
	return false
}

func hasDiagnosisPrefix(tokens []string, prefix string) bool {
	p := strings.ToUpper(strings.TrimSpace(prefix))
	for _, tok := range tokens {
		if strings.HasPrefix(tok, p) {
			return true
		}
	}
	return false
}

func hasDiagnosisPrefixRange(tokens []string, letter byte, minNum, maxNum int) bool {
	for _, tok := range tokens {
		if len(tok) < 3 || tok[0] != letter {
			continue
		}
		n, err := strconv.Atoi(tok[1:3])
		if err == nil && n >= minNum && n <= maxNum {
			return true
		}
	}
	return false
}

func isAPGARComplete(a *APGARSummary) bool {
	if a == nil || a.Menit1 == nil || a.Menit5 == nil {
		return false
	}
	scoreOK := func(s *APGARScore) bool {
		return s.Appearance != nil && s.Pulse != nil && s.Grimace != nil && s.Activity != nil && s.Respiration != nil
	}
	return scoreOK(a.Menit1) && scoreOK(a.Menit5)
}
