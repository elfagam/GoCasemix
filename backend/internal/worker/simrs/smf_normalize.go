package simrs

import "strings"

// CanonicalSMFCodes lists all 23 canonical RSAS SMF codes seeded in master_lists(list_type='SMF').
var CanonicalSMFCodes = map[string]bool{
	"PENYAKIT_DALAM":      true,
	"BEDAH":               true,
	"OBGYN":               true,
	"ANAK":                true,
	"SARAF":               true,
	"JANTUNG":             true,
	"PARU":                true,
	"MATA":                true,
	"THT":                 true,
	"ORTHOPEDI":           true,
	"BEDAH_ONKOLOGI":      true,
	"BEDAH_SARAF":         true,
	"BEDAH_VASKULER":      true,
	"BTKV":                true,
	"GIGI_BEDAH_MULUT":    true,
	"HEMODIALISA":         true,
	"IGD":                 true,
	"JIWA":                true,
	"KULIT_KELAMIN":       true,
	"ONKOLOGI_GINEKOLOGI": true,
	"REHAB_MEDIK":         true,
	"UROLOGI":             true,
	"UMUM":                true,
}

var exactSMFAliases = map[string]string{
	// Canonical pass-through
	"PENYAKIT_DALAM":      "PENYAKIT_DALAM",
	"BEDAH":               "BEDAH",
	"OBGYN":               "OBGYN",
	"ANAK":                "ANAK",
	"SARAF":               "SARAF",
	"JANTUNG":             "JANTUNG",
	"PARU":                "PARU",
	"MATA":                "MATA",
	"THT":                 "THT",
	"ORTHOPEDI":           "ORTHOPEDI",
	"BEDAH_ONKOLOGI":      "BEDAH_ONKOLOGI",
	"BEDAH_SARAF":         "BEDAH_SARAF",
	"BEDAH_VASKULER":      "BEDAH_VASKULER",
	"BTKV":                "BTKV",
	"GIGI_BEDAH_MULUT":    "GIGI_BEDAH_MULUT",
	"HEMODIALISA":         "HEMODIALISA",
	"IGD":                 "IGD",
	"JIWA":                "JIWA",
	"KULIT_KELAMIN":       "KULIT_KELAMIN",
	"ONKOLOGI_GINEKOLOGI": "ONKOLOGI_GINEKOLOGI",
	"REHAB_MEDIK":         "REHAB_MEDIK",
	"UROLOGI":             "UROLOGI",
	"UMUM":                "UMUM",

	// BPJS / Khanza short codes & known raw poli codes
	"INT":   "PENYAKIT_DALAM",
	"PD":    "PENYAKIT_DALAM",
	"BED":   "BEDAH",
	"OBG":   "OBGYN",
	"OBSGYN": "OBGYN",
	"ANA":   "ANAK",
	"IKA":   "ANAK",
	"SAR":   "SARAF",
	"SYARAF": "SARAF",
	"JAN":   "JANTUNG",
	"PAR":   "PARU",
	"MAT":   "MATA",
	"THT-KL": "THT",
	"THTKL": "THT",
	"ORT":   "ORTHOPEDI",
	"ORTOPEDI": "ORTHOPEDI",
	"BSY":   "BEDAH_SARAF",
	"BONK":  "BEDAH_ONKOLOGI",
	"BVS":   "BEDAH_VASKULER",
	"U0037": "BTKV",
	"GIG":   "GIGI_BEDAH_MULUT",
	"BDM":   "GIGI_BEDAH_MULUT",
	"HD":    "HEMODIALISA",
	"HDL":   "HEMODIALISA",
	"IGDK":  "IGD",
	"UGD":   "IGD",
	"JIW":   "JIWA",
	"KUL":   "KULIT_KELAMIN",
	"DV":    "KULIT_KELAMIN",
	"IRM":   "REHAB_MEDIK",
	"KFR":   "REHAB_MEDIK",
	"URO":   "UROLOGI",
	"UMU":   "UMUM",
	"MCU":   "UMUM",
}

// NormalizeSMFCode maps raw SIMRS Khanza `spesialis.nm_sps`, `bridging_sep.nmpolitujuan`,
// or `reg_periksa.kd_poli` values into one of the 23 canonical RSAS `master_lists(list_type='SMF')` codes.
func NormalizeSMFCode(raw string) string {
	cleaned := collapseSpaces(strings.ToUpper(strings.TrimSpace(raw)))
	if cleaned == "" || cleaned == "-" || cleaned == "NULL" {
		return "UMUM"
	}

	if canonical, ok := exactSMFAliases[cleaned]; ok {
		return canonical
	}

	// Strip common prefixes ("SMF ", "POLI ", "KLINIK ", "SPESIALIS ", "INSTALASI ", "INSTALLASI ")
	trimmed := cleaned
	for _, prefix := range []string{
		"INSTALASI ", "INSTALLASI ", "POLIKLINIK ", "POLI ", "KLINIK ", "SMF ", "UNIT ", "SPESIALIS ", "SP. ", "SP ",
	} {
		trimmed = strings.TrimPrefix(trimmed, prefix)
	}
	trimmed = strings.TrimSpace(trimmed)
	if canonical, ok := exactSMFAliases[trimmed]; ok {
		return canonical
	}

	// Substring rules ordered from most specific subspecialties to general specialties.
	switch {
	case strings.Contains(cleaned, "BTKV") ||
		strings.Contains(cleaned, "THORAX") ||
		strings.Contains(cleaned, "THORAKS") ||
		strings.Contains(cleaned, "KARDIOVASKU"):
		return "BTKV"

	case strings.Contains(cleaned, "ONKOLOG") &&
		(strings.Contains(cleaned, "GINEKOLOG") || strings.Contains(cleaned, "OBGYN") || strings.Contains(cleaned, "OBSGYN") || strings.Contains(cleaned, "KANDUNGAN")):
		return "ONKOLOGI_GINEKOLOGI"

	case strings.Contains(cleaned, "ONKOLOG"):
		return "BEDAH_ONKOLOGI"

	case strings.Contains(cleaned, "BEDAH") && (strings.Contains(cleaned, "SARAF") || strings.Contains(cleaned, "SYARAF")):
		return "BEDAH_SARAF"

	case strings.Contains(cleaned, "NEUROSURG"):
		return "BEDAH_SARAF"

	case strings.Contains(cleaned, "VASKUL"):
		return "BEDAH_VASKULER"

	case strings.Contains(cleaned, "GIGI") ||
		strings.Contains(cleaned, "MULUT") ||
		strings.Contains(cleaned, "ORTHODONT") ||
		strings.Contains(cleaned, "PERIODONT") ||
		strings.Contains(cleaned, "PROSTHODONT") ||
		strings.Contains(cleaned, "ENDODONT") ||
		strings.Contains(cleaned, "PEDODONT"):
		return "GIGI_BEDAH_MULUT"

	case strings.Contains(cleaned, "ORTHOPED") ||
		strings.Contains(cleaned, "ORTOPED") ||
		strings.Contains(cleaned, "TRAUMATOLOG"):
		return "ORTHOPEDI"

	case strings.Contains(cleaned, "NEUROLOG"):
		return "SARAF"

	case strings.Contains(cleaned, "UROLOG"):
		return "UROLOGI"

	case strings.Contains(cleaned, "REHAB") || strings.Contains(cleaned, "FISIOTERAP"):
		return "REHAB_MEDIK"

	case strings.Contains(cleaned, "HEMODIALIS") || strings.Contains(cleaned, "DIALIS"):
		return "HEMODIALISA"

	case strings.Contains(cleaned, "GAWAT DARURAT") || strings.Contains(cleaned, "IGD") || strings.Contains(cleaned, "UGD"):
		return "IGD"

	case strings.Contains(cleaned, "JANTUNG") || strings.Contains(cleaned, "KARDIOLOG") || strings.Contains(cleaned, "PJB"):
		return "JANTUNG"

	case strings.Contains(cleaned, "PENYAKIT DALAM") || strings.Contains(cleaned, "INTERNA") || strings.Contains(cleaned, "INTERNIST"):
		return "PENYAKIT_DALAM"

	case strings.Contains(cleaned, "OBGYN") ||
		strings.Contains(cleaned, "OBSGYN") ||
		strings.Contains(cleaned, "OBSTETR") ||
		strings.Contains(cleaned, "GINEKOLOG") ||
		strings.Contains(cleaned, "KEBIDANAN") ||
		strings.Contains(cleaned, "KANDUNGAN"):
		return "OBGYN"

	case strings.Contains(cleaned, "SARAF") || strings.Contains(cleaned, "SYARAF") || strings.Contains(cleaned, "NEUROLOG"):
		return "SARAF"

	case strings.Contains(cleaned, "PARU") || strings.Contains(cleaned, "PULMONOLOG"):
		return "PARU"

	case strings.Contains(cleaned, "MATA") || strings.Contains(cleaned, "OFTALMOLOG"):
		return "MATA"

	case strings.Contains(cleaned, "THT") || strings.Contains(cleaned, "TELINGA"):
		return "THT"

	case strings.Contains(cleaned, "KULIT") || strings.Contains(cleaned, "KELAMIN") || strings.Contains(cleaned, "DERMATO"):
		return "KULIT_KELAMIN"

	case strings.Contains(cleaned, "JIWA") || strings.Contains(cleaned, "PSIKIATR") || strings.Contains(cleaned, "PSIKOLOG"):
		return "JIWA"

	case strings.Contains(cleaned, "BEDAH"):
		return "BEDAH"

	case strings.Contains(cleaned, "ANAK") || strings.Contains(cleaned, "PEDIATR"):
		return "ANAK"

	default:
		return "UMUM"
	}
}

func collapseSpaces(s string) string {
	return strings.Join(strings.Fields(s), " ")
}
