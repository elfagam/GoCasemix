package coding

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// Severity levels for Real-Time Coding Assistant (Co-Pilot) suggestions.
const (
	AssistSeverityBlocker = "BLOCKER"
	AssistSeverityReview  = "REVIEW"
	AssistSeverityInfo    = "INFO"
)

// Action types for 1-click Co-Pilot UI actions.
const (
	AssistActionAddCode             = "ADD_CODE"
	AssistActionConvertMultiplicity = "CONVERT_MULTIPLICITY"
	AssistActionOpenQuickRef        = "OPEN_QUICK_REF"
	AssistActionCreateDPJPQuery     = "CREATE_DPJP_QUERY"
	AssistActionNone                = "NONE"
)

// CheckContext carries strictly Zero-PII optional clinical context for real-time evaluation.
type CheckContext struct {
	JenisRawat string `json:"jenis_rawat,omitempty"` // "RI" | "RJ"
	UmurHari   *int   `json:"umur_hari,omitempty"`   // >= 0
	Gender     string `json:"gender,omitempty"`      // "L" | "P"
}

// AssistSuggestion represents a deterministic, Zero-PII, Anti-Fraud-neutral Co-Pilot suggestion.
type AssistSuggestion struct {
	ID            string         `json:"id"`
	Severity      string         `json:"severity"`
	RuleCode      string         `json:"rule_code"`
	Title         string         `json:"title"`
	Message       string         `json:"message"`
	ActionType    string         `json:"action_type,omitempty"`
	ActionPayload map[string]any `json:"action_payload,omitempty"`
}

// EvaluateAssistRules executes all 4 deterministic E-Klaim 5.10.x rule groups in-memory (< 1ms).
// Guaranteed Zero-PII and strictly neutral (never references tariff, rupiah, upcoding, or severity gain).
func EvaluateAssistRules(master string, findings []Finding, checkCtx *CheckContext) []AssistSuggestion {
	out := make([]AssistSuggestion, 0)
	if len(findings) == 0 {
		return out
	}

	diagCodes := make([]string, 0, len(findings))
	procCodes := make([]string, 0, len(findings))
	procCounts := make(map[string]int)

	for _, f := range findings {
		switch f.Input.Kind {
		case Diagnosis:
			code := canonicalFindingCode(f, master)
			if code != "" {
				diagCodes = append(diagCodes, code)
			}
		case Procedure:
			base, _ := ParseProcedureToken(f.Input.Code)
			if base != "" {
				procCodes = append(procCodes, base)
				procCounts[base]++
			}
		}
	}

	// --- Group 1: Pre-Grouping Ungroupable Shield (17 official 36xxxxx rules) ---

	// 1a. Stent insertion (00.55, 39.90) <-> Number of stents (00.45-00.48)
	hasStentInsert := hasAnyExactCode(procCodes, "00.55", "39.90")
	hasStentCount := hasCodeInDecimalRange(procCodes, "00.45", "00.48")
	if hasStentInsert && !hasStentCount {
		out = append(out, AssistSuggestion{
			ID:         "shield-3615229",
			Severity:   AssistSeverityBlocker,
			RuleCode:   "SHIELD_3615229",
			Title:      "Prosedur insersi stent memerlukan kode jumlah stent (cegah 3615229)",
			Message:    "Kode insersi stent (00.55 / 39.90) terdeteksi tanpa kode jumlah stent atau pembuluh darah (00.45–00.48). Tambahkan sesuai laporan tindakan.",
			ActionType: AssistActionAddCode,
			ActionPayload: map[string]any{
				"kind":  Procedure,
				"codes": []string{"00.45", "00.46", "00.47", "00.48"},
			},
		})
	}
	if hasStentCount && !hasStentInsert {
		out = append(out, AssistSuggestion{
			ID:         "shield-3615329",
			Severity:   AssistSeverityBlocker,
			RuleCode:   "SHIELD_3615329",
			Title:      "Kode jumlah stent memerlukan prosedur insersi stent (cegah 3615329)",
			Message:    "Kode jumlah stent (00.45–00.48) diinput tanpa prosedur insersi stent (00.55 / 39.90). Lengkapi kode prosedur insersi sesuai dokumentasi.",
			ActionType: AssistActionAddCode,
			ActionPayload: map[string]any{
				"kind":  Procedure,
				"codes": []string{"00.55", "39.90"},
			},
		})
	}

	// 1b. Angioplasty (00.66, 36.06, 36.07, 39.50) <-> Number of vessels (00.40-00.43)
	if hasAnyExactCode(procCodes, "00.66", "36.06", "36.07", "39.50") && !hasCodeInDecimalRange(procCodes, "00.40", "00.43") {
		out = append(out, AssistSuggestion{
			ID:         "shield-3615429",
			Severity:   AssistSeverityBlocker,
			RuleCode:   "SHIELD_3615429",
			Title:      "Prosedur angioplasti memerlukan kode jumlah pembuluh darah (cegah 3615429)",
			Message:    "Prosedur angioplasti terdeteksi tanpa kode jumlah pembuluh darah yang ditangani (00.40–00.43).",
			ActionType: AssistActionAddCode,
			ActionPayload: map[string]any{
				"kind":  Procedure,
				"codes": []string{"00.40", "00.41", "00.42", "00.43"},
			},
		})
	}

	// 1c. Radiotherapy (92.20-92.27) <-> Diagnosis Z51.0
	hasRadioDiag := hasAnyExactCode(diagCodes, "Z51.0")
	hasRadioProc := hasCodeInDecimalRange(procCodes, "92.20", "92.27")
	if hasRadioDiag && !hasRadioProc {
		out = append(out, AssistSuggestion{
			ID:         "shield-36001x9",
			Severity:   AssistSeverityBlocker,
			RuleCode:   "SHIELD_36001X9",
			Title:      "Sesi radioterapi (Z51.0) memerlukan kode prosedur radioterapi (cegah 36001x9)",
			Message:    "Diagnosis Z51.0 terdeteksi tanpa kode prosedur radioterapi (92.20–92.27). Tambahkan kode prosedur radioterapi sesuai catatan layanan.",
			ActionType: AssistActionAddCode,
			ActionPayload: map[string]any{
				"kind":  Procedure,
				"codes": []string{"92.20", "92.21", "92.22", "92.23", "92.24", "92.25", "92.26", "92.27"},
			},
		})
	}
	if hasRadioProc && !hasRadioDiag {
		out = append(out, AssistSuggestion{
			ID:         "shield-36002x9",
			Severity:   AssistSeverityBlocker,
			RuleCode:   "SHIELD_36002X9",
			Title:      "Prosedur radioterapi memerlukan diagnosis sesi Z51.0 (cegah 36002x9)",
			Message:    "Kode prosedur radioterapi (92.20–92.27) terdeteksi tanpa diagnosis sesi radioterapi Z51.0.",
			ActionType: AssistActionAddCode,
			ActionPayload: map[string]any{
				"kind":  Diagnosis,
				"codes": []string{"Z51.0"},
			},
		})
	}

	// 1d. Chemotherapy (99.25) <-> Diagnosis Z51.1
	if hasAnyExactCode(procCodes, "99.25") && !hasAnyExactCode(diagCodes, "Z51.1") {
		out = append(out, AssistSuggestion{
			ID:         "shield-36003x9",
			Severity:   AssistSeverityBlocker,
			RuleCode:   "SHIELD_36003X9",
			Title:      "Prosedur kemoterapi (99.25) memerlukan diagnosis sesi Z51.1 (cegah 36003x9)",
			Message:    "Prosedur kemoterapi 99.25 diinput tanpa diagnosis sesi kemoterapi Z51.1.",
			ActionType: AssistActionAddCode,
			ActionPayload: map[string]any{
				"kind":  Diagnosis,
				"codes": []string{"Z51.1"},
			},
		})
	}

	// 1e. Rehabilitation (Z50.*) <-> Consultation (89.01-89.09) & Rehab Procedures (93.01-93.89)
	if hasPrefixCode(diagCodes, "Z50") {
		if !hasCodeInDecimalRange(procCodes, "89.01", "89.09") {
			out = append(out, AssistSuggestion{
				ID:         "shield-3635929",
				Severity:   AssistSeverityBlocker,
				RuleCode:   "SHIELD_3635929",
				Title:      "Rehabilitasi medik (Z50.*) memerlukan konsultasi rehabilitasi (cegah 3635929)",
				Message:    "Diagnosis rehabilitasi medik Z50.* terdeteksi tanpa kode konsultasi rehabilitasi (89.01–89.09).",
				ActionType: AssistActionAddCode,
				ActionPayload: map[string]any{
					"kind":  Procedure,
					"codes": []string{"89.01", "89.02", "89.03", "89.04", "89.05", "89.06", "89.07", "89.08", "89.09"},
				},
			})
		}
		if !hasCodeInDecimalRange(procCodes, "93.01", "93.89") {
			out = append(out, AssistSuggestion{
				ID:         "shield-3635129",
				Severity:   AssistSeverityBlocker,
				RuleCode:   "SHIELD_3635129",
				Title:      "Rehabilitasi medik (Z50.*) memerlukan tindakan rehabilitasi spesifik (cegah 3635129)",
				Message:    "Diagnosis rehabilitasi medik Z50.* terdeteksi tanpa kode tindakan rehabilitasi (93.01–93.89).",
				ActionType: AssistActionAddCode,
				ActionPayload: map[string]any{
					"kind":  Procedure,
					"codes": []string{"93.11", "93.22", "93.39"},
				},
			})
		}
	}

	// 1f. Respiratory Drug-Resistant TB (A15/A16 + U82-U85 / U84.31-U84.35)
	if hasDiagRange(diagCodes, 'A', 15, 16) {
		hasEpisodeTB := hasCodeInDecimalRange(diagCodes, "U84.31", "U84.35")
		hasDrugResist := hasDrugResistanceCode(diagCodes)
		if hasEpisodeTB && !hasDrugResist {
			out = append(out, AssistSuggestion{
				ID:         "shield-3614129",
				Severity:   AssistSeverityReview,
				RuleCode:   "SHIELD_3614129",
				Title:      "TB resisten obat memerlukan kode jenis resistensi (cegah 3614129)",
				Message:    "Tipe episode TB resisten obat (U84.31–U84.35) terdeteksi tanpa kode jenis resistensi obat (U82.20–U85.0).",
				ActionType: AssistActionAddCode,
				ActionPayload: map[string]any{
					"kind":  Diagnosis,
					"codes": []string{"U82.20", "U82.21", "U83.0", "U84.0", "U85.0"},
				},
			})
		}
		if hasDrugResist && !hasEpisodeTB {
			out = append(out, AssistSuggestion{
				ID:         "shield-3614229",
				Severity:   AssistSeverityReview,
				RuleCode:   "SHIELD_3614229",
				Title:      "TB resisten obat memerlukan kode tipe episode TB (cegah 3614229)",
				Message:    "Kode resistensi obat TB (U82.20–U85.0) terdeteksi tanpa kode tipe episode TB (U84.31–U84.35).",
				ActionType: AssistActionAddCode,
				ActionPayload: map[string]any{
					"kind":  Diagnosis,
					"codes": []string{"U84.31", "U84.32", "U84.33", "U84.34", "U84.35"},
				},
			})
		}
	}

	// 1g. Cataract extraction (13.11-13.69) <-> Lens insertion (13.70-13.72)
	if hasCodeInDecimalRange(procCodes, "13.11", "13.69") && !hasCodeInDecimalRange(procCodes, "13.70", "13.72") {
		out = append(out, AssistSuggestion{
			ID:         "shield-36120x1",
			Severity:   AssistSeverityReview,
			RuleCode:   "SHIELD_36120X1",
			Title:      "Tindakan katarak/lensa perlu pengecekan insersi lensa (cegah 3612011/3612031)",
			Message:    "Prosedur ekstraksi lensa/katarak (13.11–13.69) terdeteksi tanpa kode insersi lensa intraokular (13.70–13.72). Tambahkan bila dilakukan insersi lensa.",
			ActionType: AssistActionAddCode,
			ActionPayload: map[string]any{
				"kind":  Procedure,
				"codes": []string{"13.70", "13.71", "13.72"},
			},
		})
	}

	// 1h. Major cardiovascular procedures <-> Angiocardiography / Catheterization / Defibrillator
	if (hasPrefixCode(procCodes, "36.0") || hasPrefixCode(procCodes, "36.1")) &&
		!hasCodeInDecimalRange(procCodes, "88.51", "88.58") &&
		!hasCodeInDecimalRange(procCodes, "37.21", "37.23") {
		out = append(out, AssistSuggestion{
			ID:         "shield-3615029-3615129",
			Severity:   AssistSeverityReview,
			RuleCode:   "SHIELD_3615029_3615129",
			Title:      "Periksa kode penyerta angiokardiografi / kateterisasi (cegah 3615029/3615129)",
			Message:    "Tindakan kardiovaskular terdeteksi tanpa kode angiokardiografi (88.51–88.58) atau kateterisasi jantung (37.21–37.23). Tinjau referensi cepat bila tindakan penyerta dilakukan.",
			ActionType: AssistActionOpenQuickRef,
			ActionPayload: map[string]any{
				"codes": []string{"3615029", "3615129"},
			},
		})
	}
	if hasCodeInDecimalRange(procCodes, "37.94", "37.98") && !hasCodeInDecimalRange(procCodes, "00.56", "00.57") {
		out = append(out, AssistSuggestion{
			ID:         "shield-3615529",
			Severity:   AssistSeverityReview,
			RuleCode:   "SHIELD_3615529",
			Title:      "Implantasi defibrilator perlu pengecekan kode penyerta 00.56/00.57 (cegah 3615529)",
			Message:    "Prosedur implantasi defibrilator (37.94–37.98) terdeteksi tanpa kode penyerta 00.56 atau 00.57.",
			ActionType: AssistActionAddCode,
			ActionPayload: map[string]any{
				"kind":  Procedure,
				"codes": []string{"00.56", "00.57"},
			},
		})
	}

	// --- Group 2: Primary Diagnosis (DU) Validation ---
	for _, f := range findings {
		if f.Input.Kind != Diagnosis || !f.Input.Primary {
			continue
		}
		entry := selectedEntry(master, f)
		code := canonicalFindingCode(f, master)
		if entry != nil && (entry.Asterisk || (entry.Primary != nil && !*entry.Primary)) {
			out = append(out, AssistSuggestion{
				ID:         "du-invalid-primary-" + code,
				Severity:   AssistSeverityBlocker,
				RuleCode:   "DU_INVALID_PRIMARY",
				Title:      fmt.Sprintf("Diagnosis utama %s tidak diperbolehkan sebagai kode utama", code),
				Message:    fmt.Sprintf("Master menandai %s sebagai kode manifestasi (asterisk) atau tidak diizinkan menjadi diagnosis utama. Pindahkan ke diagnosis sekunder dan tetapkan etiologi utama sesuai resume medis.", code),
				ActionType: AssistActionOpenQuickRef,
				ActionPayload: map[string]any{
					"code": code,
				},
			})
		} else if strings.HasSuffix(code, ".9") {
			out = append(out, AssistSuggestion{
				ID:         "du-unspecified-dot9-" + code,
				Severity:   AssistSeverityInfo,
				RuleCode:   "DU_UNSPECIFIED_DOT9",
				Title:      fmt.Sprintf("Diagnosis utama %s masih bersifat tidak spesifik (.9)", code),
				Message:    "Periksa kembali hasil penunjang dan resume medis apakah spesifikasi klinis lebih rinci tersedia untuk dokumentasi yang lengkap.",
				ActionType: AssistActionCreateDPJPQuery,
				ActionPayload: map[string]any{
					"format": "B",
					"fakta":  fmt.Sprintf("Diagnosis utama tercatat sebagai %s (tidak spesifik). Mohon klarifikasi spesifikasi klinis sesuai hasil pemeriksaan pada resume medis.", code),
				},
			})
		}
	}

	// --- Group 3: Drift iDRG -> INA-CBG (im=1) & Multiplicity (+N) vs Setting (#) ---
	if master == IDRG {
		var driftCodes []string
		for _, f := range findings {
			if f.Input.Kind == Morphology {
				continue
			}
			if f.IDRG != nil && f.IDRG.Valid && f.IDRG.IM && (f.INACBG == nil || !f.INACBG.Valid) {
				driftCodes = append(driftCodes, f.IDRG.Code)
			}
		}
		if len(driftCodes) > 0 {
			sort.Strings(driftCodes)
			out = append(out, AssistSuggestion{
				ID:         "drift-idrg-im-e2101",
				Severity:   AssistSeverityReview,
				RuleCode:   "DRIFT_IDRG_IM_E2101",
				Title:      "Kode khusus Indonesia Modification (IM) berpotensi drift saat impor INA-CBG (E2101)",
				Message:    fmt.Sprintf("Kode %s hanya aktif di kamus iDRG (im=1) dan tidak tersedia di INA-CBG. Siapkan padanan kode INA-CBG yang setara sesuai dokumentasi klinis.", strings.Join(driftCodes, ", ")),
				ActionType: AssistActionOpenQuickRef,
				ActionPayload: map[string]any{
					"codes": driftCodes,
				},
			})
		}
	}

	if master == IDRG {
		dupBases := make([]string, 0)
		for base, cnt := range procCounts {
			if cnt > 1 {
				dupBases = append(dupBases, base)
			}
		}
		sort.Strings(dupBases)
		for _, base := range dupBases {
			cnt := procCounts[base]
			out = append(out, AssistSuggestion{
				ID:         "proc-convert-mult-" + base,
				Severity:   AssistSeverityReview,
				RuleCode:   "PROC_CONVERT_MULTIPLICITY",
				Title:      fmt.Sprintf("Prosedur %s tercatat duplikat %d× lewat # — pertimbangkan +%d", base, cnt, cnt),
				Message:    fmt.Sprintf("Kode %s muncul %d kali sebagai entri terpisah (#). Jika tindakan dilakukan pada satu sesi yang sama, ubah menjadi %s+%d.", base, cnt, base, cnt),
				ActionType: AssistActionConvertMultiplicity,
				ActionPayload: map[string]any{
					"base_code":    base,
					"count":        cnt,
					"target_token": fmt.Sprintf("%s+%d", base, cnt),
				},
			})
		}
	}

	// --- Group 4: Conditional 5.10.x Clinical Parameter Reminders ---
	if hasDiagRange(diagCodes, 'A', 15, 19) {
		out = append(out, AssistSuggestion{
			ID:         "cond-tb-sitb-e2066",
			Severity:   AssistSeverityReview,
			RuleCode:   "COND_TB_SITB_E2066",
			Title:      "Diagnosis TB (A15–A19) memerlukan validasi register SITB (cegah E2066)",
			Message:    "Pastikan nomor register SITB telah diinput dan tervalidasi pada E-Klaim sebelum finalisasi.",
			ActionType: AssistActionNone,
		})
	}

	if hasAnyExactCode(procCodes, "39.95") {
		out = append(out, AssistSuggestion{
			ID:         "cond-hd-dializer-darah",
			Severity:   AssistSeverityInfo,
			RuleCode:   "COND_HD_DIALIZER_DARAH",
			Title:      "Pengingat parameter Hemodialisis (39.95)",
			Message:    "Pastikan indikator dializer_single_use (0/1) dan jumlah kantong_darah (bila disertai transfusi 99.04) terisi di E-Klaim.",
			ActionType: AssistActionNone,
		})
	}

	if hasPrefixCode(diagCodes, "I63") {
		out = append(out, AssistSuggestion{
			ID:         "cond-stroke-alteplase",
			Severity:   AssistSeverityInfo,
			RuleCode:   "COND_STROKE_ALTEPLASE",
			Title:      "Pengingat parameter Stroke Infark (I63.*)",
			Message:    "Bila diberikan terapi trombolisis (99.10), pastikan indikator alteplase_ind sesuai dengan dokumentasi klinis di E-Klaim.",
			ActionType: AssistActionNone,
		})
	}

	if hasDiagRange(diagCodes, 'O', 80, 84) || hasPrefixCode(diagCodes, "Z37") {
		out = append(out, AssistSuggestion{
			ID:         "cond-persalinan-shk",
			Severity:   AssistSeverityInfo,
			RuleCode:   "COND_PERSALINAN_SHK",
			Title:      "Pengingat parameter Persalinan & Skrining SHK (O80–O84 / Z37.*)",
			Message:    "Pastikan objek persalinan, data delivery, serta status skrining hipotiroid kongenital (shk_spesimen_ambil) lengkap di E-Klaim.",
			ActionType: AssistActionNone,
		})
	}

	isNewborn := checkCtx != nil && checkCtx.UmurHari != nil && *checkCtx.UmurHari <= 1
	if hasDiagRange(diagCodes, 'P', 0, 96) || isNewborn {
		out = append(out, AssistSuggestion{
			ID:         "cond-perinatal-apgar",
			Severity:   AssistSeverityInfo,
			RuleCode:   "COND_PERINATAL_APGAR",
			Title:      "Pengingat parameter Perinatal / Neonatus (P00–P96 / ≤1 hari)",
			Message:    "Pastikan berat lahir (gram) serta skor APGAR menit 1 dan menit 5 tercatat lengkap di E-Klaim.",
			ActionType: AssistActionNone,
		})
	}

	return out
}

func selectedEntry(master string, f Finding) *Entry {
	if master == INACBG {
		return f.INACBG
	}
	return f.IDRG
}

func canonicalFindingCode(f Finding, master string) string {
	if entry := selectedEntry(master, f); entry != nil && entry.Code != "" {
		return strings.ToUpper(strings.TrimSpace(entry.Code))
	}
	return strings.ToUpper(strings.TrimSpace(f.Input.Code))
}

func hasAnyExactCode(codes []string, targets ...string) bool {
	for _, c := range codes {
		cNoDot := strings.ReplaceAll(c, ".", "")
		for _, t := range targets {
			tu := strings.ToUpper(t)
			if c == tu || cNoDot == strings.ReplaceAll(tu, ".", "") {
				return true
			}
		}
	}
	return false
}

func hasPrefixCode(codes []string, prefix string) bool {
	p := strings.ToUpper(prefix)
	for _, c := range codes {
		if strings.HasPrefix(c, p) {
			return true
		}
	}
	return false
}

func hasDiagRange(codes []string, letter byte, minNum, maxNum int) bool {
	for _, c := range codes {
		if len(c) < 3 || c[0] != letter {
			continue
		}
		n, err := strconv.Atoi(c[1:3])
		if err == nil && n >= minNum && n <= maxNum {
			return true
		}
	}
	return false
}

func hasCodeInDecimalRange(codes []string, minCode, maxCode string) bool {
	minNorm := strings.ToUpper(minCode)
	maxNorm := strings.ToUpper(maxCode)
	maxLen := len(minNorm)
	if len(maxNorm) > maxLen {
		maxLen = len(maxNorm)
	}
	for _, c := range codes {
		if len(c) < 3 || c[0] != minNorm[0] {
			continue
		}
		cmp := c
		if len(cmp) > maxLen {
			cmp = cmp[:maxLen]
		}
		if cmp >= minNorm && cmp <= maxNorm {
			return true
		}
	}
	return false
}

func hasDrugResistanceCode(diagCodes []string) bool {
	for _, c := range diagCodes {
		if hasCodeInDecimalRange([]string{c}, "U84.31", "U84.35") {
			continue
		}
		if hasCodeInDecimalRange([]string{c}, "U82.20", "U85.0") {
			return true
		}
	}
	return false
}
