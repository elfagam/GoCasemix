package eklaim

import "strings"

// UngroupableInfo describes one of the 17 official Kemenkes E-Klaim 5.10.x
// iDRG ungroupable / unrelated codes (36xxxxx) with root cause and corrective hints.
type UngroupableInfo struct {
	Code                    string   `json:"code"`
	Family                  string   `json:"family,omitempty"`
	Title                   string   `json:"title"`
	Cause                   string   `json:"cause"`
	Recommendation          string   `json:"recommendation"`
	SuggestedCompanionCodes []string `json:"suggested_companion_codes,omitempty"`
}

var idrgUngroupableCatalog = []UngroupableInfo{
	{
		Code:           "3611199",
		Title:          "Primary Diagnosis code is not valid for Female or Male",
		Cause:          "Ketidaksesuaian jenis kelamin pasien dengan diagnosis utama",
		Recommendation: "Verifikasi jenis kelamin pasien pada resume/SEP dan sesuaikan kode ICD-10 diagnosis utama",
	},
	{
		Code:           "3611299",
		Title:          "Diagnosis code is not valid for patient's age",
		Cause:          "Ketidaksesuaian usia pasien dengan diagnosis",
		Recommendation: "Verifikasi usia pasien dan batasan umur kode ICD-10 yang digunakan",
	},
	{
		Code:           "36000x9",
		Family:         "36000.9",
		Title:          "Unrelated OR Procedure",
		Cause:          "Ketidaksesuaian antara diagnosis utama dan tindakan operasi (OR)",
		Recommendation: "Tinjau kesesuaian diagnosis utama dengan indikasi tindakan operasi atau periksa kode ICD-9-CM",
	},
	{
		Code:                    "3635929",
		Title:                   "Ungroupable: Missing Rehab. Consultation Proc",
		Cause:                   "Kasus rehabilitasi medis tanpa kode tindakan konsultasi rehabilitasi",
		Recommendation:          "Tambahkan kode konsultasi rehabilitasi medis: 89.01–89.09",
		SuggestedCompanionCodes: []string{"89.01–89.09"},
	},
	{
		Code:                    "3612011 / 3612031",
		Family:                  "36120x1",
		Title:                   "Missing code also for lens insertion proc",
		Cause:                   "Tindakan katarak/lensa tanpa kode penyerta insersi lensa intraokular",
		Recommendation:          "Tambahkan kode: 13.70–13.72 (Insertion of pseudophakos)",
		SuggestedCompanionCodes: []string{"13.70", "13.71", "13.72"},
	},
	{
		Code:                    "3614129",
		Title:                   "Respiratory Drug Resistance TB w/o Drug Type",
		Cause:                   "TB saluran napas resisten obat tanpa kode jenis resistensi obat",
		Recommendation:          "Tambahkan kode resistensi obat: U82.20–U85.0",
		SuggestedCompanionCodes: []string{"U82.20–U85.0"},
	},
	{
		Code:                    "3614229",
		Title:                   "Respiratory Drug Resistance TB w/o Episode Type",
		Cause:                   "TB saluran napas resisten obat tanpa kode tipe episode TB",
		Recommendation:          "Tambahkan kode episode TB: U84.31–U84.35",
		SuggestedCompanionCodes: []string{"U84.31–U84.35"},
	},
	{
		Code:                    "3615029",
		Title:                   "Missing Code Also: Angiocardiography Proc",
		Cause:                   "Tindakan kardiovaskular memerlukan kode penyerta angiokardiografi",
		Recommendation:          "Tambahkan kode angiokardiografi: 88.51–88.58",
		SuggestedCompanionCodes: []string{"88.51–88.58"},
	},
	{
		Code:                    "3615129",
		Title:                   "Missing Code Also: Catheterization Proc",
		Cause:                   "Tindakan kardiovaskular memerlukan kode penyerta kateterisasi jantung",
		Recommendation:          "Tambahkan kode kateterisasi: 37.21–37.23",
		SuggestedCompanionCodes: []string{"37.21–37.23"},
	},
	{
		Code:                    "3615229",
		Title:                   "Stent Insertion w/o Number of Stent or Vessels",
		Cause:                   "Insersi stent tanpa kode jumlah stent atau pembuluh darah",
		Recommendation:          "Tambahkan kode jumlah stent: 00.45–00.48",
		SuggestedCompanionCodes: []string{"00.45–00.48"},
	},
	{
		Code:                    "3615329",
		Title:                   "Number of Stent w/o Insertion Proc",
		Cause:                   "Kode jumlah stent diinput tanpa kode prosedur insersi stent",
		Recommendation:          "Tambahkan kode: 00.55, 39.90 (Stent insertion)",
		SuggestedCompanionCodes: []string{"00.55", "39.90"},
	},
	{
		Code:                    "3615429",
		Title:                   "Angioplasty w/o Number of Vessels",
		Cause:                   "Prosedur angioplasti tanpa kode jumlah pembuluh darah yang ditangani",
		Recommendation:          "Tambahkan kode jumlah pembuluh darah: 00.40–00.43",
		SuggestedCompanionCodes: []string{"00.40–00.43"},
	},
	{
		Code:                    "3615529",
		Title:                   "Missing code also (00.56 or 00.57)",
		Cause:                   "Prosedur implantasi defibrilator tanpa kode penyerta 00.56 / 00.57",
		Recommendation:          "Tambahkan kode: 00.56–00.57 (Defibrillator implantation)",
		SuggestedCompanionCodes: []string{"00.56", "00.57"},
	},
	{
		Code:                    "36001x9",
		Family:                  "36001.9",
		Title:                   "Ungroupable: Radiotherapy Session w/o Radiotherapy Proc",
		Cause:                   "Sesi radioterapi (Z51.0) diinput tanpa kode prosedur radioterapi",
		Recommendation:          "Tambahkan kode radioterapi: 92.20–92.27",
		SuggestedCompanionCodes: []string{"92.20–92.27"},
	},
	{
		Code:                    "36002x9",
		Family:                  "36002.9",
		Title:                   "Ungroupable: Radiotherapy w/o Z51.0",
		Cause:                   "Prosedur radioterapi diinput tanpa diagnosis sesi radioterapi Z51.0",
		Recommendation:          "Tambahkan diagnosis Z51.0 (Radiotherapy session)",
		SuggestedCompanionCodes: []string{"Z51.0"},
	},
	{
		Code:                    "36003x9",
		Family:                  "36003.9",
		Title:                   "Ungroupable: Chemotherapy Proc w/o Z51.1",
		Cause:                   "Prosedur kemoterapi diinput tanpa diagnosis sesi kemoterapi Z51.1",
		Recommendation:          "Tambahkan diagnosis Z51.1 (Chemotherapy session)",
		SuggestedCompanionCodes: []string{"Z51.1"},
	},
	{
		Code:           "3635129",
		Title:          "Ungroupable: Rehabilitation without Procedures",
		Cause:          "Diagnosis rehabilitasi medis tanpa kode tindakan rehabilitasi spesifik",
		Recommendation: "Tambahkan kode tindakan rehabilitasi medis yang spesifik sesuai layanan",
	},
}

var (
	idrgUngroupableExact   map[string]UngroupableInfo
	idrgUngroupablePattern map[string]UngroupableInfo
)

func init() {
	idrgUngroupableExact = make(map[string]UngroupableInfo, 16)
	idrgUngroupablePattern = make(map[string]UngroupableInfo, 4)

	for _, entry := range idrgUngroupableCatalog {
		switch entry.Code {
		case "3612011 / 3612031":
			e1 := cloneUngroupableInfo(entry)
			e1.Code = "3612011"
			idrgUngroupableExact["3612011"] = e1
			e2 := cloneUngroupableInfo(entry)
			e2.Code = "3612031"
			idrgUngroupableExact["3612031"] = e2
		case "36000x9":
			idrgUngroupablePattern["36000"] = cloneUngroupableInfo(entry)
		case "36001x9":
			idrgUngroupablePattern["36001"] = cloneUngroupableInfo(entry)
		case "36002x9":
			idrgUngroupablePattern["36002"] = cloneUngroupableInfo(entry)
		case "36003x9":
			idrgUngroupablePattern["36003"] = cloneUngroupableInfo(entry)
		default:
			idrgUngroupableExact[entry.Code] = cloneUngroupableInfo(entry)
		}
	}
}

func cloneUngroupableInfo(in UngroupableInfo) UngroupableInfo {
	out := in
	if len(in.SuggestedCompanionCodes) > 0 {
		out.SuggestedCompanionCodes = append([]string(nil), in.SuggestedCompanionCodes...)
	}
	return out
}

// AllIDRGUngroupables returns a defensive copy of all 17 official E-Klaim 5.10.x
// iDRG ungroupable / unrelated catalog entries.
func AllIDRGUngroupables() []UngroupableInfo {
	out := make([]UngroupableInfo, len(idrgUngroupableCatalog))
	for i, entry := range idrgUngroupableCatalog {
		out[i] = cloneUngroupableInfo(entry)
	}
	return out
}

// LookupIDRGUngroupable resolves an iDRG 36xxxxx code against the 17-entry official catalog.
// Exact codes are matched first (including both 3612011 and 3612031), followed by the
// 4 family patterns (36000.9, 36001.9, 36002.9, 36003.9).
func LookupIDRGUngroupable(code string) (UngroupableInfo, bool) {
	trimmed := strings.TrimSpace(code)
	if !InvalidIDRGCode(trimmed) {
		return UngroupableInfo{}, false
	}
	if info, ok := idrgUngroupableExact[trimmed]; ok {
		return cloneUngroupableInfo(info), true
	}
	if trimmed[6] == '9' {
		if info, ok := idrgUngroupablePattern[trimmed[:5]]; ok {
			resolved := cloneUngroupableInfo(info)
			resolved.Code = trimmed
			return resolved, true
		}
	}
	return UngroupableInfo{}, false
}
