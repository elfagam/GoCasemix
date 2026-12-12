package metrics

import (
	"testing"
	"time"
)

func TestIsValidDPJPFormatQuery(t *testing.T) {
	valid := []string{
		DPJPFormatATidakSpesifik,
		DPJPFormatBTemuanTanpaDiagnosis,
		DPJPFormatCBertentangan,
	}
	for _, v := range valid {
		if !IsValidDPJPFormatQuery(v) {
			t.Fatalf("expected %q to be valid", v)
		}
	}
	for _, inv := range []string{"", "FORMAT_D", "format_a_tidak_spesifik", "UNKNOWN"} {
		if IsValidDPJPFormatQuery(inv) {
			t.Fatalf("expected %q to be invalid", inv)
		}
	}
}

func TestEnsureNeutralOpsiJawaban(t *testing.T) {
	if got := EnsureNeutralOpsiJawaban(nil); got != nil {
		t.Fatalf("expected nil for nil input, got %v", got)
	}
	if got := EnsureNeutralOpsiJawaban([]string{"  ", ""}); got != nil {
		t.Fatalf("expected nil for blank-only input, got %v", got)
	}

	got := EnsureNeutralOpsiJawaban([]string{" Sepsis ", "SIRS", "sepsis"})
	if len(got) != 4 {
		t.Fatalf("expected 4 options (2 clinical + 2 neutral), got %v", got)
	}
	if got[0] != "Sepsis" || got[1] != "SIRS" || got[2] != NeutralOptionLainnya || got[3] != NeutralOptionTidakDapatDitentukan {
		t.Fatalf("unexpected normalized options: %v", got)
	}

	// Already includes custom Lainnya and Tidak dapat ditentukan secara klinis -> no duplicates
	already := EnsureNeutralOpsiJawaban([]string{"Pneumonia bakterial", "Lainnya: sebutkan", "Tidak dapat ditentukan secara klinis"})
	if len(already) != 3 {
		t.Fatalf("expected 3 options without duplicating neutral choices, got %v", already)
	}
}

func TestLintQueryNeutrality(t *testing.T) {
	// Completely neutral clinical query (including Indonesian words containing "rp" as substring)
	clean := LintQueryNeutrality(
		"Mohon klarifikasi spesifikasi pneumonia pada resume medis terpisah dari CPPT",
		"Pasien dengan leukosit 18.000, foto toraks infiltrat lobus kanan, terpasang oksigen nasal kanul; terdapat perbedaan penulisan daripada catatan IGD.",
		[]string{"Pneumonia bakterial", "Pneumonia aspirasi", NeutralOptionLainnya, NeutralOptionTidakDapatDitentukan},
	)
	if len(clean) != 0 {
		t.Fatalf("expected zero warnings for neutral clinical query, got %v", clean)
	}

	leadingCases := []struct {
		name        string
		isu         string
		faktaKlinis string
		opsi        []string
	}{
		{"tarif", "Mohon ubah diagnosis agar tarif sesuai", "", nil},
		{"rupiah", "Selisih rupiah cukup besar", "", nil},
		{"rp_currency", "Tambahan Rp 500.000 bila ditambahkan", "", nil},
		{"biaya", "Biaya perawatan meningkat", "", nil},
		{"severity", "Apakah bisa naik severity menjadi III?", "", nil},
		{"naik_kelas", "Mohon pertimbangan agar naik kelas kasus", "", nil},
		{"upgrade", "", "Perlu upgrade kode sekunder", nil},
		{"upcoding", "", "Bukan maksud upcoding", nil},
		{"klaim_lebih_tinggi", "Supaya klaim lebih tinggi", "", nil},
		{"supaya_klaim", "Mohon lengkapi supaya klaim cair optimal", "", nil},
		{"cbg_lebih_tinggi", "", "", []string{"Pilih agar CBG lebih tinggi"}},
		{"cc_mcc", "", "", []string{"Tambahkan kondisi CC/MCC"}},
		{"mcc_standalone", "Apakah termasuk MCC?", "", nil},
	}

	for _, tc := range leadingCases {
		t.Run(tc.name, func(t *testing.T) {
			w := LintQueryNeutrality(tc.isu, tc.faktaKlinis, tc.opsi)
			if len(w) == 0 {
				t.Fatalf("expected ethics warning for case %q, got none", tc.name)
			}
		})
	}
}

func TestComputeD08_ByFormatQueryBreakdown(t *testing.T) {
	now := time.Date(2027, 2, 10, 12, 0, 0, 0, time.UTC)
	ask := now.Add(-10 * time.Hour)

	res := ComputeD08([]D08QueryItem{
		{KodeDPJP: "DPJP-1", SMFCode: "PENYAKIT_DALAM", WaktuQuery: ask, FormatQuery: DPJPFormatATidakSpesifik},
		{KodeDPJP: "DPJP-1", SMFCode: "PENYAKIT_DALAM", WaktuQuery: ask, FormatQuery: DPJPFormatATidakSpesifik},
		{KodeDPJP: "DPJP-2", SMFCode: "BEDAH", WaktuQuery: ask, FormatQuery: DPJPFormatBTemuanTanpaDiagnosis},
		{KodeDPJP: "DPJP-3", SMFCode: "ANAK", WaktuQuery: ask, FormatQuery: DPJPFormatCBertentangan},
		{KodeDPJP: "DPJP-4", SMFCode: "ANAK", WaktuQuery: ask, FormatQuery: ""}, // legacy unstructured
		{KodeDPJP: "DPJP-5", SMFCode: "ANAK", WaktuQuery: ask.Add(-720 * time.Hour), FormatQuery: DPJPFormatCBertentangan, OutsidePeriod: true},
	}, 48, now)

	if len(res.ByFormatQuery) != 3 {
		t.Fatalf("expected 3 format buckets, got %+v", res.ByFormatQuery)
	}
	if res.ByFormatQuery[0].FormatQuery != DPJPFormatATidakSpesifik || res.ByFormatQuery[0].Count != 2 {
		t.Fatalf("expected FORMAT_A first with count 2, got %+v", res.ByFormatQuery[0])
	}
	if res.ByFormatQuery[1].FormatQuery != DPJPFormatBTemuanTanpaDiagnosis || res.ByFormatQuery[1].Count != 1 {
		t.Fatalf("expected FORMAT_B second with count 1, got %+v", res.ByFormatQuery[1])
	}
	if res.ByFormatQuery[2].FormatQuery != DPJPFormatCBertentangan || res.ByFormatQuery[2].Count != 1 {
		t.Fatalf("expected FORMAT_C third with count 1 (excluding outside period), got %+v", res.ByFormatQuery[2])
	}
}
