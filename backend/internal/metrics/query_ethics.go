package metrics

import (
	"regexp"
	"strings"
)

const (
	DPJPFormatATidakSpesifik        = "FORMAT_A_TIDAK_SPESIFIK"
	DPJPFormatBTemuanTanpaDiagnosis = "FORMAT_B_TEMUAN_TANPA_DIAGNOSIS"
	DPJPFormatCBertentangan         = "FORMAT_C_BERTENTANGAN"

	NeutralOptionLainnya              = "Lainnya (mohon sebutkan)"
	NeutralOptionTidakDapatDitentukan = "Tidak dapat ditentukan secara klinis"
)

// IsValidDPJPFormatQuery checks whether v is one of the structured Bonus 1 query formats (A/B/C).
func IsValidDPJPFormatQuery(v string) bool {
	switch v {
	case DPJPFormatATidakSpesifik, DPJPFormatBTemuanTanpaDiagnosis, DPJPFormatCBertentangan:
		return true
	default:
		return false
	}
}

// EnsureNeutralOpsiJawaban cleans, deduplicates, and guarantees that structured clinical options
// always include the open-ended neutral choices ("Lainnya (mohon sebutkan)" and
// "Tidak dapat ditentukan secara klinis") per Bonus 1 neutral query ethics.
func EnsureNeutralOpsiJawaban(opsi []string) []string {
	if len(opsi) == 0 {
		return nil
	}

	out := make([]string, 0, len(opsi)+2)
	seen := make(map[string]struct{}, len(opsi)+2)
	hasLainnya := false
	hasTidakDapat := false

	for _, raw := range opsi {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		lower := strings.ToLower(trimmed)
		if _, dup := seen[lower]; dup {
			continue
		}
		seen[lower] = struct{}{}
		out = append(out, trimmed)

		if strings.HasPrefix(lower, "lainnya") {
			hasLainnya = true
		}
		if strings.Contains(lower, "tidak dapat ditentukan secara klinis") {
			hasTidakDapat = true
		}
	}

	if len(out) == 0 {
		return nil
	}
	if !hasLainnya {
		out = append(out, NeutralOptionLainnya)
	}
	if !hasTidakDapat {
		out = append(out, NeutralOptionTidakDapatDitentukan)
	}
	return out
}

type ethicsRule struct {
	pattern *regexp.Regexp
	warning string
}

var queryEthicsRules = []ethicsRule{
	{
		pattern: regexp.MustCompile(`(?i)\btarif\b`),
		warning: "Hindari menyebut kata 'tarif'; fokuskan query semata pada akurasi dokumentasi klinis.",
	},
	{
		pattern: regexp.MustCompile(`(?i)\brupiah\b|\brp\.?(?:\s*\d|\b)`),
		warning: "Hindari menyebut nominal atau mata uang ('rupiah'/'Rp'); query DPJP tidak boleh dikaitkan dengan nilai finansial.",
	},
	{
		pattern: regexp.MustCompile(`(?i)\bbiaya(?:\s+naik)?\b`),
		warning: "Hindari menyebut 'biaya'; fokuskan pertanyaan pada fakta dan kondisi klinis pasien.",
	},
	{
		pattern: regexp.MustCompile(`(?i)\b(?:naik\s+)?severity\b`),
		warning: "Hindari mengarahkan ke 'severity'; biarkan DPJP menilai derajat klinis secara independen.",
	},
	{
		pattern: regexp.MustCompile(`(?i)\bnaik\s+kelas\b`),
		warning: "Hindari frasa 'naik kelas'; query harus netral tanpa mengarahkan hasil pengelompokan.",
	},
	{
		pattern: regexp.MustCompile(`(?i)\bupgrade\b`),
		warning: "Hindari kata 'upgrade'; gunakan pertanyaan terbuka berbasis fakta klinis objektif.",
	},
	{
		pattern: regexp.MustCompile(`(?i)\bupcoding\b`),
		warning: "Hindari istilah 'upcoding'; fokus pada klarifikasi kelengkapan dokumentasi klinis.",
	},
	{
		pattern: regexp.MustCompile(`(?i)\b(?:klaim\s+lebih\s+tinggi|supaya\s+klaim|agar\s+klaim)\b`),
		warning: "Hindari mengaitkan klarifikasi klinis dengan peningkatan nilai klaim.",
	},
	{
		pattern: regexp.MustCompile(`(?i)\bcbg\s+lebih\s+tinggi\b`),
		warning: "Hindari menyebut 'CBG lebih tinggi'; query tidak boleh mengarahkan hasil grouper.",
	},
	{
		pattern: regexp.MustCompile(`(?i)\bcc\s*/\s*mcc\b|\bmcc\b`),
		warning: "Hindari menyebut 'CC/MCC'; tanyakan spesifikasi kondisi klinis secara netral.",
	},
}

// LintQueryNeutrality deterministically inspects isu, faktaKlinis, and opsiJawaban for
// non-neutral or leading financial/severity/upcoding phrases and returns educational warnings.
func LintQueryNeutrality(isu, faktaKlinis string, opsi []string) []string {
	parts := make([]string, 0, 2+len(opsi))
	if s := strings.TrimSpace(isu); s != "" {
		parts = append(parts, s)
	}
	if s := strings.TrimSpace(faktaKlinis); s != "" {
		parts = append(parts, s)
	}
	for _, o := range opsi {
		if s := strings.TrimSpace(o); s != "" {
			parts = append(parts, s)
		}
	}
	if len(parts) == 0 {
		return nil
	}
	combined := strings.Join(parts, "\n")

	var warnings []string
	for _, rule := range queryEthicsRules {
		if rule.pattern.MatchString(combined) {
			warnings = append(warnings, rule.warning)
		}
	}
	return warnings
}
