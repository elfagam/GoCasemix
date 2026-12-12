package handler

import (
	"bytes"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rsas/gocasemix/backend/internal/auth"
	"github.com/xuri/excelize/v2"
)

func multipartUploadReq(t *testing.T, path, fieldName, filename string, fileBytes []byte, cookies []*http.Cookie) *http.Request {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	part, err := mw.CreateFormFile(fieldName, filename)
	if err != nil {
		t.Fatalf("CreateFormFile: %v", err)
	}
	if _, err := part.Write(fileBytes); err != nil {
		t.Fatalf("part.Write: %v", err)
	}
	if err := mw.Close(); err != nil {
		t.Fatalf("mw.Close: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, path, &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	if ac := findCookie(cookies, auth.AccessTokenCookieName); ac != nil {
		req.AddCookie(ac)
	}
	if csrf := findCookie(cookies, auth.CSRFCookieName); csrf != nil {
		req.AddCookie(csrf)
		req.Header.Set(auth.CSRFHeaderName, csrf.Value)
	}
	return req
}

func TestPendingModulB_CreatePatchAndD03Aggregation(t *testing.T) {
	router, _ := setupTestRouterWithIDRG(t, false)
	koderCookies := loginAs(t, router, "koder_01", "CasemixRSAS2027!")

	// 1. Reject invalid enum on CreatePending
	badPayload := `{
		"no_sep": "1801R0010127V000003",
		"tgl_umpan_balik": "2026-03-02",
		"kategori": "KODING",
		"penyebab": "Kode prosedur belum spesifik",
		"unit_asal": "CASEMIX",
		"pic_name": "Koder 01",
		"sumber_penyebab": "INVALID_SRC"
	}`
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, authedReq(http.MethodPost, "/api/v1/pendings", badPayload, koderCookies))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid sumber_penyebab, got %d %s", rec.Code, rec.Body.String())
	}

	// 2. Create pending with Modul B fields
	createPayload := `{
		"no_sep": "1801R0010127V000003",
		"tgl_umpan_balik": "2026-03-02",
		"kategori": "KODING",
		"penyebab": "Kode prosedur belum spesifik",
		"unit_asal": "CASEMIX",
		"nilai_klaim": 4800000,
		"pic_name": "Koder 01",
		"jenis_pending": "PROSEDUR",
		"sumber_penyebab": "INTERNAL",
		"titik_pencegahan": "INPUT_SISTEM",
		"pelajaran_untuk_tim": "Cocokkan kode ICD-9-CM dengan laporan tindakan."
	}`
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, authedReq(http.MethodPost, "/api/v1/pendings", createPayload, koderCookies))
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /api/v1/pendings failed: %d %s", rec.Code, rec.Body.String())
	}
	var createdResp struct {
		Data struct {
			ID                   int64   `json:"id"`
			JenisPending         *string `json:"jenis_pending"`
			SumberPenyebab       *string `json:"sumber_penyebab"`
			TitikPencegahan      *string `json:"titik_pencegahan"`
			PelajaranUntukTim    string  `json:"pelajaran_untuk_tim"`
			LamaPenyelesaianHari *int    `json:"lama_penyelesaian_hari"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &createdResp); err != nil {
		t.Fatalf("unmarshal created pending: %v", err)
	}
	if createdResp.Data.JenisPending == nil || *createdResp.Data.JenisPending != "PROSEDUR" {
		t.Fatalf("expected jenis_pending=PROSEDUR, got %v", createdResp.Data.JenisPending)
	}
	if createdResp.Data.TitikPencegahan == nil || *createdResp.Data.TitikPencegahan != "INPUT_SISTEM" {
		t.Fatalf("expected titik_pencegahan=INPUT_SISTEM, got %v", createdResp.Data.TitikPencegahan)
	}
	if createdResp.Data.LamaPenyelesaianHari != nil {
		t.Fatalf("expected lama_penyelesaian_hari=nil when open, got %v", *createdResp.Data.LamaPenyelesaianHari)
	}

	// 3. Patch pending with tgl_selesai & updated prevention point -> computes lama_penyelesaian_hari = 5
	patchPayload := `{
		"tgl_selesai": "2026-03-07",
		"hasil": "LAYAK_PENUH",
		"titik_pencegahan": "CEK_KELENGKAPAN_BERKAS",
		"sumber_penyebab": "EKSTERNAL",
		"pelajaran_untuk_tim": "Verifikasi laporan tindakan sebelum klaim dikirim."
	}`
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, authedReq(http.MethodPatch, fmt.Sprintf("/api/v1/pendings/%d", createdResp.Data.ID), patchPayload, koderCookies))
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH /api/v1/pendings/%d failed: %d %s", createdResp.Data.ID, rec.Code, rec.Body.String())
	}
	var patchedResp struct {
		Data struct {
			SumberPenyebab       *string `json:"sumber_penyebab"`
			TitikPencegahan      *string `json:"titik_pencegahan"`
			LamaPenyelesaianHari *int    `json:"lama_penyelesaian_hari"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &patchedResp); err != nil {
		t.Fatalf("unmarshal patched pending: %v", err)
	}
	if patchedResp.Data.LamaPenyelesaianHari == nil || *patchedResp.Data.LamaPenyelesaianHari != 5 {
		t.Fatalf("expected lama_penyelesaian_hari=5, got %v", patchedResp.Data.LamaPenyelesaianHari)
	}
	if patchedResp.Data.TitikPencegahan == nil || *patchedResp.Data.TitikPencegahan != "CEK_KELENGKAPAN_BERKAS" {
		t.Fatalf("expected updated titik_pencegahan, got %v", patchedResp.Data.TitikPencegahan)
	}

	// 4. Verify D03 dashboard returns Modul B aggregates
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, authedReq(http.MethodGet, "/api/v1/dashboard/pending-aging?tahun=2026&bulan=3", "", koderCookies))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /dashboard/pending-aging failed: %d %s", rec.Code, rec.Body.String())
	}
	var dashResp struct {
		Data struct {
			D03 struct {
				ByTitikPencegahan       []map[string]any `json:"by_titik_pencegahan"`
				BySumberPenyebab        []map[string]any `json:"by_sumber_penyebab"`
				ByJenisPending          []map[string]any `json:"by_jenis_pending"`
				AvgLamaPenyelesaianHari *float64         `json:"avg_lama_penyelesaian_hari"`
			} `json:"d03"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &dashResp); err != nil {
		t.Fatalf("unmarshal dashboard pending-aging: %v", err)
	}
	if dashResp.Data.D03.AvgLamaPenyelesaianHari == nil || *dashResp.Data.D03.AvgLamaPenyelesaianHari != 5.0 {
		t.Fatalf("expected avg_lama_penyelesaian_hari=5.0, got %v", dashResp.Data.D03.AvgLamaPenyelesaianHari)
	}
	if len(dashResp.Data.D03.ByTitikPencegahan) != 1 || len(dashResp.Data.D03.BySumberPenyebab) != 1 || len(dashResp.Data.D03.ByJenisPending) != 1 {
		t.Fatalf("expected Modul B D03 aggregates populated, got %+v", dashResp.Data.D03)
	}
}

func TestPendingXLSX_TemplateDownloadAndRBAC(t *testing.T) {
	router, _ := setupTestRouterWithIDRG(t, false)
	koderCookies := loginAs(t, router, "koder_01", "CasemixRSAS2027!")
	dirCookies := loginAs(t, router, "direksi", "CasemixRSAS2027!")

	// DIREKSI cannot download operational import template (only KEPALA_PENJAMINAN, VERIFIKATOR, KODER)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, authedReq(http.MethodGet, "/api/v1/pendings/template.xlsx", "", dirCookies))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for direksi on template.xlsx, got %d", rec.Code)
	}

	// KODER downloads template.xlsx
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, authedReq(http.MethodGet, "/api/v1/pendings/template.xlsx", "", koderCookies))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET template.xlsx failed: %d %s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "spreadsheetml.sheet") {
		t.Fatalf("unexpected Content-Type: %s", ct)
	}

	f, err := excelize.OpenReader(bytes.NewReader(rec.Body.Bytes()))
	if err != nil {
		t.Fatalf("excelize.OpenReader: %v", err)
	}
	defer func() { _ = f.Close() }()

	sheets := f.GetSheetList()
	if len(sheets) != 3 || sheets[0] != "Petunjuk" || sheets[1] != "Tracker" || sheets[2] != "Rekap" {
		t.Fatalf("expected sheets [Petunjuk Tracker Rekap], got %v", sheets)
	}
	rows, err := f.GetRows("Tracker")
	if err != nil || len(rows) == 0 {
		t.Fatalf("expected Tracker header row, err=%v", err)
	}
	if rows[0][0] != "No. SEP" {
		t.Fatalf("expected first column 'No. SEP', got %q", rows[0][0])
	}
	for _, h := range rows[0] {
		if strings.Contains(strings.ToLower(h), "rm") || strings.Contains(strings.ToLower(h), "nama pasien") {
			t.Fatalf("PII header detected in template: %q", h)
		}
	}
	dvs, err := f.GetDataValidations("Tracker")
	if err != nil || len(dvs) < 4 {
		t.Fatalf("expected dropdown data validations on Tracker, got len=%d err=%v", len(dvs), err)
	}
}

func TestPendingXLSX_ExportFormulaNeutralization(t *testing.T) {
	router, _ := setupTestRouterWithIDRG(t, false)
	koderCookies := loginAs(t, router, "koder_01", "CasemixRSAS2027!")
	dirCookies := loginAs(t, router, "direksi", "CasemixRSAS2027!")

	// Seed a pending with OWASP formula injection payloads
	payload := `{
		"no_sep": "1801R0010127V000003",
		"tgl_umpan_balik": "2026-04-01",
		"kategori": "KODING",
		"penyebab": "=HYPERLINK(\"http://evil.test\",\"click\")",
		"unit_asal": "CASEMIX",
		"pic_name": "Koder 01",
		"jenis_pending": "DIAGNOSIS",
		"sumber_penyebab": "INTERNAL",
		"titik_pencegahan": "PEMILIHAN_DIAGNOSIS",
		"pelajaran_untuk_tim": "+1+1 formula",
		"catatan": "@SUM(A1:A10)"
	}`
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, authedReq(http.MethodPost, "/api/v1/pendings", payload, koderCookies))
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /api/v1/pendings failed: %d %s", rec.Code, rec.Body.String())
	}

	// DIREKSI can export
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, authedReq(http.MethodGet, "/api/v1/pendings/export.xlsx?no_sep=1801R0010127V000003", "", dirCookies))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET export.xlsx failed: %d %s", rec.Code, rec.Body.String())
	}

	f, err := excelize.OpenReader(bytes.NewReader(rec.Body.Bytes()))
	if err != nil {
		t.Fatalf("excelize.OpenReader: %v", err)
	}
	defer func() { _ = f.Close() }()

	rows, err := f.GetRows("Tracker")
	if err != nil || len(rows) != 2 {
		t.Fatalf("expected 2 rows (header + 1 data), got %d err=%v", len(rows), err)
	}
	dataRow := rows[1]
	// Penyebab is col index 5, Pelajaran untuk Tim is col index 16, Catatan is col index 17
	if !strings.HasPrefix(dataRow[5], "'=") {
		t.Fatalf("expected formula-neutralized penyebab, got %q", dataRow[5])
	}
	if !strings.HasPrefix(dataRow[16], "'+") {
		t.Fatalf("expected formula-neutralized pelajaran_untuk_tim, got %q", dataRow[16])
	}
	if !strings.HasPrefix(dataRow[17], "'@") {
		t.Fatalf("expected formula-neutralized catatan, got %q", dataRow[17])
	}
}

func TestPendingXLSX_ImportZeroPIIStripAndUpsert(t *testing.T) {
	router, repo := setupTestRouterWithIDRG(t, false)
	koderCookies := loginAs(t, router, "koder_01", "CasemixRSAS2027!")

	// Build an Excel file containing injected PII columns ("No. RM", "Nama Pasien")
	f := excelize.NewFile()
	_ = f.SetSheetName("Sheet1", "Tracker")
	headers := []any{
		"No. RM", "Nama Pasien", "No. SEP", "Tgl Umpan Balik", "Kategori",
		"Jenis Pending", "Penyebab", "Sumber Penyebab", "Unit Asal", "Nilai Klaim",
		"PIC", "Titik Pencegahan", "Tgl Selesai", "Hasil", "Pelajaran untuk Tim", "Catatan",
	}
	for i, h := range headers {
		cell, _ := excelize.CoordinatesToCellName(i+1, 1)
		_ = f.SetCellValue("Tracker", cell, h)
	}
	dataRows := [][]any{
		// Row 2: Valid new pending for SEP ...000003
		{"RM-999888", "Budi Rahasia", "1801R0010127V000003", "2026-05-01", "KODING",
			"DIAGNOSIS", "Diagnosis sekunder belum terbaca", "INTERNAL", "CASEMIX", "4800000",
			"Koder 01", "PEMILIHAN_DIAGNOSIS", "2026-05-04", "LAYAK_PENUH", "Cek lab sebelum finalisasi.", "Selesai cepat"},
		// Row 3: Invalid SEP (not in claims) — PII must NEVER leak into row_errors
		{"RM-777666", "Siti Rahasia", "SEP-TIDAK-ADA-999", "2026-05-02", "MEDIS",
			"BEDA_TAFSIR", "Indikasi ranap", "EKSTERNAL", "RAWAT_INAP", "5000000",
			"dr. PIC", "QUERY_DPJP", "", "TERBUKA", "", ""},
	}
	for rIdx, row := range dataRows {
		for cIdx, v := range row {
			cell, _ := excelize.CoordinatesToCellName(cIdx+1, rIdx+2)
			_ = f.SetCellValue("Tracker", cell, v)
		}
	}
	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		t.Fatalf("f.Write: %v", err)
	}
	_ = f.Close()

	// 1. First import
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, multipartUploadReq(t, "/api/v1/pendings/import.xlsx", "file", "bonus2-with-pii.xlsx", buf.Bytes(), koderCookies))
	if rec.Code != http.StatusOK {
		t.Fatalf("POST import.xlsx failed: %d %s", rec.Code, rec.Body.String())
	}

	rawResp := rec.Body.String()
	// Zero-PII check: PII cell values must NEVER appear in response
	for _, secret := range []string{"RM-999888", "Budi Rahasia", "RM-777666", "Siti Rahasia"} {
		if strings.Contains(rawResp, secret) {
			t.Fatalf("PII value %q leaked into import response: %s", secret, rawResp)
		}
	}

	var importResp struct {
		Data xlsxImportResult `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &importResp); err != nil {
		t.Fatalf("unmarshal import response: %v", err)
	}
	if importResp.Data.Imported != 1 || importResp.Data.Skipped != 1 {
		t.Fatalf("expected imported=1 skipped=1, got %+v", importResp.Data)
	}
	if len(importResp.Data.PIIColumnsStripped) != 2 || importResp.Data.PIIColumnsStripped[0] != "No. RM" || importResp.Data.PIIColumnsStripped[1] != "Nama Pasien" {
		t.Fatalf("expected stripped PII columns [No. RM, Nama Pasien], got %v", importResp.Data.PIIColumnsStripped)
	}
	if len(importResp.Data.RowErrors) != 1 || importResp.Data.RowErrors[0].Row != 3 {
		t.Fatalf("expected 1 row error on row 3, got %+v", importResp.Data.RowErrors)
	}

	// Verify persisted record has Modul B fields + lama_penyelesaian_hari = 3
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, authedReq(http.MethodGet, "/api/v1/pendings?no_sep=1801R0010127V000003", "", koderCookies))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/v1/pendings failed: %d %s", rec.Code, rec.Body.String())
	}
	var listResp struct {
		Data struct {
			Items []struct {
				ID                   int64   `json:"id"`
				JenisPending         *string `json:"jenis_pending"`
				SumberPenyebab       *string `json:"sumber_penyebab"`
				TitikPencegahan      *string `json:"titik_pencegahan"`
				LamaPenyelesaianHari *int    `json:"lama_penyelesaian_hari"`
				Hasil                string  `json:"hasil"`
			} `json:"items"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &listResp); err != nil {
		t.Fatalf("unmarshal list pendings: %v", err)
	}
	if len(listResp.Data.Items) != 1 {
		t.Fatalf("expected 1 persisted pending for SEP ...000003, got %d", len(listResp.Data.Items))
	}
	got := listResp.Data.Items[0]
	if got.LamaPenyelesaianHari == nil || *got.LamaPenyelesaianHari != 3 {
		t.Fatalf("expected lama_penyelesaian_hari=3, got %v", got.LamaPenyelesaianHari)
	}
	if got.TitikPencegahan == nil || *got.TitikPencegahan != "PEMILIHAN_DIAGNOSIS" {
		t.Fatalf("expected titik_pencegahan=PEMILIHAN_DIAGNOSIS, got %v", got.TitikPencegahan)
	}

	// 2. Round-trip re-import (export -> import) should upsert idempotently without duplicating rows
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, authedReq(http.MethodGet, "/api/v1/pendings/export.xlsx?no_sep=1801R0010127V000003", "", koderCookies))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET export.xlsx failed: %d", rec.Code)
	}
	exportedBytes := rec.Body.Bytes()

	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, multipartUploadReq(t, "/api/v1/pendings/import.xlsx", "file", "roundtrip.xlsx", exportedBytes, koderCookies))
	if rec.Code != http.StatusOK {
		t.Fatalf("round-trip POST import.xlsx failed: %d %s", rec.Code, rec.Body.String())
	}
	var rtResp struct {
		Data xlsxImportResult `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &rtResp); err != nil {
		t.Fatalf("unmarshal round-trip response: %v", err)
	}
	if rtResp.Data.Imported != 1 || rtResp.Data.Skipped != 0 {
		t.Fatalf("expected round-trip imported=1 skipped=0, got %+v", rtResp.Data)
	}

	// Confirm still only 1 pending record for SEP ...000003 (upserted, not duplicated)
	_ = repo
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, authedReq(http.MethodGet, "/api/v1/pendings?no_sep=1801R0010127V000003", "", koderCookies))
	if err := json.Unmarshal(rec.Body.Bytes(), &listResp); err != nil {
		t.Fatalf("unmarshal list pendings after roundtrip: %v", err)
	}
	if len(listResp.Data.Items) != 1 {
		t.Fatalf("expected upsert to keep 1 pending for SEP ...000003, got %d", len(listResp.Data.Items))
	}
}
