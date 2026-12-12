package simrs

import "testing"

func TestNormalizeSMFCode(t *testing.T) {
	cases := []struct {
		raw  string
		want string
	}{
		// Canonical codes
		{"PENYAKIT_DALAM", "PENYAKIT_DALAM"},
		{"BEDAH", "BEDAH"},
		{"OBGYN", "OBGYN"},
		{"ANAK", "ANAK"},
		{"SARAF", "SARAF"},
		{"JANTUNG", "JANTUNG"},
		{"PARU", "PARU"},
		{"MATA", "MATA"},
		{"THT", "THT"},
		{"ORTHOPEDI", "ORTHOPEDI"},
		{"BEDAH_ONKOLOGI", "BEDAH_ONKOLOGI"},
		{"BEDAH_SARAF", "BEDAH_SARAF"},
		{"BEDAH_VASKULER", "BEDAH_VASKULER"},
		{"BTKV", "BTKV"},
		{"GIGI_BEDAH_MULUT", "GIGI_BEDAH_MULUT"},
		{"HEMODIALISA", "HEMODIALISA"},
		{"IGD", "IGD"},
		{"JIWA", "JIWA"},
		{"KULIT_KELAMIN", "KULIT_KELAMIN"},
		{"ONKOLOGI_GINEKOLOGI", "ONKOLOGI_GINEKOLOGI"},
		{"REHAB_MEDIK", "REHAB_MEDIK"},
		{"UROLOGI", "UROLOGI"},
		{"UMUM", "UMUM"},

		// Observed RSAS Khanza RI/RJ variants, mixed case, typos, truncations, raw poli codes
		{"PENYAKIT DALAM", "PENYAKIT_DALAM"},
		{"Penyakit Dalam", "PENYAKIT_DALAM"},
		{"Poli Penyakit Dalam", "PENYAKIT_DALAM"},
		{"Spesialis Penyakit Dalam", "PENYAKIT_DALAM"},
		{"INT", "PENYAKIT_DALAM"},
		{"Bedah Umum", "BEDAH"},
		{"BEDAH DIGESTIF", "BEDAH"},
		{"Obsgyn", "OBGYN"},
		{"OBSTETRI DAN GINEKOLOGI", "OBGYN"},
		{"Kebidanan dan Kandungan", "OBGYN"},
		{"onkologi ginekologi", "ONKOLOGI_GINEKOLOGI"},
		{"Ginekologi Onkologi", "ONKOLOGI_GINEKOLOGI"},
		{"Ilmu Kesehatan Anak", "ANAK"},
		{"Anak", "ANAK"},
		{"Syaraf", "SARAF"},
		{"SYARAF", "SARAF"},
		{"Neurologi", "SARAF"},
		{"Jantung dan Pembulu Darah", "JANTUNG"},
		{"JANTUNG DAN PEMBULUH DARAH", "JANTUNG"},
		{"Pelayanan jantung anak dan PJB", "JANTUNG"},
		{"Paru", "PARU"},
		{"Pulmonologi", "PARU"},
		{"Mata", "MATA"},
		{"THT-KL", "THT"},
		{"THT KL", "THT"},
		{"ORTOPEDI", "ORTHOPEDI"},
		{"Orthopedi & Traumatologi", "ORTHOPEDI"},
		{"Bedah Orthopedi", "ORTHOPEDI"},
		{"Bedah Onkologi", "BEDAH_ONKOLOGI"},
		{"BEDAH ONKOLOGI", "BEDAH_ONKOLOGI"},
		{"Subspesialis Onkologi", "BEDAH_ONKOLOGI"},
		{"Bedah Syaraf", "BEDAH_SARAF"},
		{"BEDAH SARAF", "BEDAH_SARAF"},
		{"Bedah Vaskuler", "BEDAH_VASKULER"},
		{"BTKV (BEDAH THORAX KARDIOVASKU", "BTKV"},
		{"U0037", "BTKV"},
		{"GIGI BEDAH MULUT", "GIGI_BEDAH_MULUT"},
		{"Bedah Mulut", "GIGI_BEDAH_MULUT"},
		{"Konservasi Gigi", "GIGI_BEDAH_MULUT"},
		{"Hemodialisa", "HEMODIALISA"},
		{"HD", "HEMODIALISA"},
		{"IGDK", "IGD"},
		{"INSTALASI GAWAT DARURAT", "IGD"},
		{"Jiwa", "JIWA"},
		{"Psikiatri", "JIWA"},
		{"KULIT KELAMIN", "KULIT_KELAMIN"},
		{"Kulit dan Kelamin", "KULIT_KELAMIN"},
		{"Installasi Rehabilitasi Medik", "REHAB_MEDIK"},
		{"REHABILITASI MEDIK", "REHAB_MEDIK"},
		{"Fisioterapi", "REHAB_MEDIK"},
		{"Urologi", "UROLOGI"},
		{"Bedah Urologi", "UROLOGI"},

		// Unknown / raw unmapped Khanza codes & empty values -> UMUM
		{"", "UMUM"},
		{"   ", "UMUM"},
		{"-", "UMUM"},
		{"LY131", "UMUM"},
		{"U0044", "UMUM"},
		{"Dokter Umum", "UMUM"},
	}

	for _, tc := range cases {
		got := NormalizeSMFCode(tc.raw)
		if got != tc.want {
			t.Errorf("NormalizeSMFCode(%q) = %q, want %q", tc.raw, got, tc.want)
		}
		if !CanonicalSMFCodes[got] {
			t.Errorf("NormalizeSMFCode(%q) returned non-canonical code %q", tc.raw, got)
		}
	}
}
