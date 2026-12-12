package handler

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/rsas/gocasemix/backend/internal/metrics"
	"github.com/rsas/gocasemix/backend/internal/repository"
)

func TestDPJPQuery_StructuredFormatAndEthicsGuardrail(t *testing.T) {
	router, _ := setupTestRouterWithIDRG(t, true)
	koderCookies := loginAs(t, router, "koder_01", "CasemixRSAS2027!")

	askTime := time.Date(2027, 1, 15, 8, 0, 0, 0, time.UTC)

	// 1. Invalid format_query rejected
	badFmt := `{"no_sep":"1801R0010127V000001","isu":"Klarifikasi diagnosis","format_query":"FORMAT_INVALID","etika_netral_confirmed":true}`
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, authedReq(http.MethodPost, "/api/v1/dpjp-queries", badFmt, koderCookies))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid format_query, got %d %s", rec.Code, rec.Body.String())
	}

	// 2. Structured format without etika_netral_confirmed rejected
	unconfirmed := `{"no_sep":"1801R0010127V000001","isu":"Klarifikasi jenis pneumonia","format_query":"FORMAT_A_TIDAK_SPESIFIK","etika_netral_confirmed":false}`
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, authedReq(http.MethodPost, "/api/v1/dpjp-queries", unconfirmed, koderCookies))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 when etika_netral_confirmed=false on structured format, got %d %s", rec.Code, rec.Body.String())
	}

	// 3. Leading/financial phrase rejected with LEADING_QUERY_DETECTED + ethics_warnings
	leading := `{
		"no_sep":"1801R0010127V000001",
		"isu":"Mohon tambahkan sepsis supaya klaim lebih tinggi dan naik severity",
		"format_query":"FORMAT_B_TEMUAN_TANPA_DIAGNOSIS",
		"fakta_klinis":"Leukosit 19.000, agar tarif rupiah meningkat",
		"opsi_jawaban":["Sepsis"],
		"etika_netral_confirmed":true
	}`
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, authedReq(http.MethodPost, "/api/v1/dpjp-queries", leading, koderCookies))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 LEADING_QUERY_DETECTED, got %d %s", rec.Code, rec.Body.String())
	}
	var errResp struct {
		Error struct {
			Code    string `json:"code"`
			Details struct {
				EthicsWarnings []string `json:"ethics_warnings"`
			} `json:"details"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &errResp); err != nil {
		t.Fatalf("unmarshal error response: %v", err)
	}
	if errResp.Error.Code != "LEADING_QUERY_DETECTED" {
		t.Fatalf("expected error code LEADING_QUERY_DETECTED, got %q", errResp.Error.Code)
	}
	if len(errResp.Error.Details.EthicsWarnings) < 3 {
		t.Fatalf("expected multiple ethics_warnings, got %v", errResp.Error.Details.EthicsWarnings)
	}

	// 4. Valid Format A creation auto-enforces neutral open options
	formatA := fmt.Sprintf(`{
		"no_sep":"1801R0010127V000001",
		"waktu_query":"%s",
		"isu":"Mohon klarifikasi spesifikasi etiologi pneumonia",
		"format_query":"FORMAT_A_TIDAK_SPESIFIK",
		"fakta_klinis":"Foto toraks menunjukkan infiltrat lobus kanan bawah, kultur sputum tumbuh Klebsiella pneumoniae.",
		"opsi_jawaban":["Pneumonia bakterial (Klebsiella)","Pneumonia aspirasi"],
		"etika_netral_confirmed":true
	}`, askTime.Format(time.RFC3339))
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, authedReq(http.MethodPost, "/api/v1/dpjp-queries", formatA, koderCookies))
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 for valid Format A query, got %d %s", rec.Code, rec.Body.String())
	}
	var createdA struct {
		Data repository.DPJPQueryRecord `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &createdA); err != nil {
		t.Fatalf("unmarshal created Format A: %v", err)
	}
	if createdA.Data.FormatQuery == nil || *createdA.Data.FormatQuery != metrics.DPJPFormatATidakSpesifik {
		t.Fatalf("expected FormatQuery=%s, got %v", metrics.DPJPFormatATidakSpesifik, createdA.Data.FormatQuery)
	}
	if !createdA.Data.EtikaNetralConfirmed {
		t.Fatalf("expected etika_netral_confirmed=true")
	}
	if len(createdA.Data.OpsiJawaban) != 4 ||
		createdA.Data.OpsiJawaban[2] != metrics.NeutralOptionLainnya ||
		createdA.Data.OpsiJawaban[3] != metrics.NeutralOptionTidakDapatDitentukan {
		t.Fatalf("expected auto-enforced neutral options, got %v", createdA.Data.OpsiJawaban)
	}

	// 5. Valid Format B and Format C creation
	for _, fq := range []string{metrics.DPJPFormatBTemuanTanpaDiagnosis, metrics.DPJPFormatCBertentangan} {
		payload := fmt.Sprintf(`{
			"no_sep":"1801R0010127V000002",
			"waktu_query":"%s",
			"isu":"Klarifikasi klinis objektif",
			"format_query":"%s",
			"fakta_klinis":"Hasil lab Hb 7.8 g/dL dan pasien mendapat transfusi PRC 2 kolf.",
			"opsi_jawaban":["Anemia defisiensi besi"],
			"etika_netral_confirmed":true
		}`, askTime.Format(time.RFC3339), fq)
		rec = httptest.NewRecorder()
		router.ServeHTTP(rec, authedReq(http.MethodPost, "/api/v1/dpjp-queries", payload, koderCookies))
		if rec.Code != http.StatusCreated {
			t.Fatalf("expected 201 for %s, got %d %s", fq, rec.Code, rec.Body.String())
		}
	}

	// 6. PATCH jawaban_dpjp + waktu_jawab + kode_berubah
	ansTime := askTime.Add(12 * time.Hour)
	patchResp := fmt.Sprintf(`{
		"waktu_jawab":"%s",
		"kode_berubah":true,
		"jawaban_dpjp":"Terkonfirmasi pneumonia bakterial akibat Klebsiella pneumoniae sesuai kultur sputum."
	}`, ansTime.Format(time.RFC3339))
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, authedReq(http.MethodPatch, fmt.Sprintf("/api/v1/dpjp-queries/%d", createdA.Data.ID), patchResp, koderCookies))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on PATCH jawaban_dpjp, got %d %s", rec.Code, rec.Body.String())
	}
	var patched struct {
		Data repository.DPJPQueryRecord `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &patched)
	if patched.Data.JawabanDPJP == nil || *patched.Data.JawabanDPJP == "" {
		t.Fatalf("expected jawaban_dpjp persisted, got %+v", patched.Data)
	}
	if patched.Data.DurasiJam == nil || *patched.Data.DurasiJam != 12.0 {
		t.Fatalf("expected durasi_jam=12.0, got %v", patched.Data.DurasiJam)
	}

	// 7. PATCH with leading phrase rejected
	badPatch := `{"fakta_klinis":"Mohon ubah agar naik kelas CBG lebih tinggi"}`
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, authedReq(http.MethodPatch, fmt.Sprintf("/api/v1/dpjp-queries/%d", createdA.Data.ID), badPatch, koderCookies))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on PATCH with leading phrase, got %d %s", rec.Code, rec.Body.String())
	}

	// 8. Legacy backward-compatible creation (no format_query, no etika_netral_confirmed)
	legacy := fmt.Sprintf(`{"no_sep":"1801R0010127V000001","waktu_query":"%s","isu":"Klarifikasi penulisan kode tindakan"}`, askTime.Format(time.RFC3339))
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, authedReq(http.MethodPost, "/api/v1/dpjp-queries", legacy, koderCookies))
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 for legacy unstructured query, got %d %s", rec.Code, rec.Body.String())
	}

	// 9. Verify D08 dashboard returns by_format_query breakdown
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, authedReq(http.MethodGet, "/api/v1/dashboard/dpjp-queries?tahun=2027&bulan=1", "", koderCookies))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on GET /api/v1/dashboard/dpjp-queries, got %d %s", rec.Code, rec.Body.String())
	}
	var dashResp struct {
		Data struct {
			D08 metrics.D08Result `json:"d08"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &dashResp); err != nil {
		t.Fatalf("unmarshal dashboard d08: %v", err)
	}
	if len(dashResp.Data.D08.ByFormatQuery) != 3 {
		t.Fatalf("expected 3 format buckets in D08 by_format_query, got %+v", dashResp.Data.D08.ByFormatQuery)
	}
}
