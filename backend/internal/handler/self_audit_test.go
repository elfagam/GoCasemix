package handler

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
)

func TestSelfAudit_CRUD_RBAC_And_AutoTemuan(t *testing.T) {
	router, _ := setupTestRouterWithIDRG(t, true)
	koderCookies := loginAs(t, router, "koder_01", "CasemixRSAS2027!")
	ketuaPDCookies := loginAs(t, router, "ketua_pd", "CasemixRSAS2027!")

	// 1. Verify official FRM-020 POST /api/v1/coding-audits remains locked (403) for KODER
	frm020Payload := `{
		"tahun": 2026,
		"bulan": 3,
		"kode_koder": "KODER-01",
		"smf_code": "PENYAKIT_DALAM",
		"sampel": 10,
		"benar": 10,
		"salah_berdampak_tarif": 0
	}`
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, authedReq(http.MethodPost, "/api/v1/coding-audits", frm020Payload, koderCookies))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for KODER on POST /api/v1/coding-audits, got %d %s", rec.Code, rec.Body.String())
	}

	// 2. KODER creates self-audit on PENYAKIT_DALAM SEP with 2 TIDAK and 1 NA -> jumlah_temuan=2, status defaults PERLU_REVISI
	createPayload := `{
		"no_sep": "1801R0010127V000001",
		"tgl_audit": "2026-03-10",
		"kode_koder": "KDR-01",
		"cek_du_konsisten": "YA",
		"cek_ds_berbukti": "TIDAK",
		"cek_ds_tidak_terlewat": "YA",
		"cek_spesifik_query": "TIDAK",
		"cek_kamus_im_benar": "YA",
		"cek_prosedur_sesuai": "NA",
		"cek_berkas_lengkap": "YA",
		"cek_grouper_wajar": "YA",
		"catatan_pembelajaran": "Perlu bukti lab untuk DS anemia & query DPJP spesifikasi."
	}`
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, authedReq(http.MethodPost, "/api/v1/self-audits", createPayload, koderCookies))
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /api/v1/self-audits failed: %d %s", rec.Code, rec.Body.String())
	}
	var createdResp struct {
		Data struct {
			ID              int64  `json:"id"`
			NoSEP           string `json:"no_sep"`
			SMFCode         string `json:"smf_code"`
			JumlahTemuan    int    `json:"jumlah_temuan"`
			StatusPreSubmit string `json:"status_pre_submit"`
			Tahun           int    `json:"tahun"`
			Bulan           int    `json:"bulan"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &createdResp); err != nil {
		t.Fatalf("unmarshal created self-audit: %v", err)
	}
	if createdResp.Data.SMFCode != "PENYAKIT_DALAM" {
		t.Fatalf("expected auto-resolved smf_code=PENYAKIT_DALAM, got %q", createdResp.Data.SMFCode)
	}
	if createdResp.Data.JumlahTemuan != 2 {
		t.Fatalf("expected jumlah_temuan=2, got %d", createdResp.Data.JumlahTemuan)
	}
	if createdResp.Data.StatusPreSubmit != "PERLU_REVISI" {
		t.Fatalf("expected default status_pre_submit=PERLU_REVISI, got %q", createdResp.Data.StatusPreSubmit)
	}
	if createdResp.Data.Tahun != 2026 || createdResp.Data.Bulan != 3 {
		t.Fatalf("expected tahun=2026 bulan=3, got %d/%d", createdResp.Data.Tahun, createdResp.Data.Bulan)
	}

	// 3. Create second self-audit on BEDAH SEP via canonical /api/v1/coding-self-audits path (0 findings -> SIAP_KIRIM)
	createPayload2 := `{
		"no_sep": "1801R0010127V000002",
		"tgl_audit": "2026-03-11",
		"kode_koder": "KDR-02",
		"cek_du_konsisten": "YA",
		"cek_ds_berbukti": "YA",
		"cek_ds_tidak_terlewat": "YA",
		"cek_spesifik_query": "YA",
		"cek_kamus_im_benar": "YA",
		"cek_prosedur_sesuai": "YA",
		"cek_berkas_lengkap": "YA",
		"cek_grouper_wajar": "YA",
		"catatan_pembelajaran": "=CMD('calc')"
	}`
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, authedReq(http.MethodPost, "/api/v1/coding-self-audits", createPayload2, koderCookies))
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /api/v1/coding-self-audits failed: %d %s", rec.Code, rec.Body.String())
	}

	// 4. Verify GET /api/v1/self-audits/summary aggregates 8 categories & by_koder accurately
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, authedReq(http.MethodGet, "/api/v1/self-audits/summary?tahun=2026&bulan=3", "", koderCookies))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/v1/self-audits/summary failed: %d %s", rec.Code, rec.Body.String())
	}
	var sumResp struct {
		Data struct {
			TotalBerkas        int     `json:"total_berkas"`
			ZeroFindingCount   int     `json:"zero_finding_count"`
			ZeroFindingPct     float64 `json:"zero_finding_pct"`
			TotalTemuan        int     `json:"total_temuan"`
			AvgTemuanPerBerkas float64 `json:"avg_temuan_per_berkas"`
			ByKategori         []struct {
				Key            string  `json:"key"`
				TidakCount     int     `json:"tidak_count"`
				NACount        int     `json:"na_count"`
				DiperiksaCount int     `json:"diperiksa_count"`
				TemuanPct      float64 `json:"temuan_pct"`
			} `json:"by_kategori"`
			ByKoder []struct {
				KodeKoder     string  `json:"kode_koder"`
				BerkasDiaudit int     `json:"berkas_diaudit"`
				TotalTemuan   int     `json:"total_temuan"`
				AvgTemuan     float64 `json:"avg_temuan"`
			} `json:"by_koder"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &sumResp); err != nil {
		t.Fatalf("unmarshal summary: %v", err)
	}
	if sumResp.Data.TotalBerkas != 2 || sumResp.Data.TotalTemuan != 2 || sumResp.Data.AvgTemuanPerBerkas != 1.0 {
		t.Fatalf("unexpected summary totals: %+v", sumResp.Data)
	}
	if len(sumResp.Data.ByKategori) != 8 {
		t.Fatalf("expected 8 categories, got %d", len(sumResp.Data.ByKategori))
	}
	// cek_ds_berbukti (index 1): 1 TIDAK out of 2 examined -> 50%
	if sumResp.Data.ByKategori[1].Key != "cek_ds_berbukti" || sumResp.Data.ByKategori[1].TidakCount != 1 || sumResp.Data.ByKategori[1].TemuanPct != 50.0 {
		t.Fatalf("unexpected cek_ds_berbukti metric: %+v", sumResp.Data.ByKategori[1])
	}
	// cek_prosedur_sesuai (index 5): 1 NA, 1 YA -> diperiksa=1, temuan_pct=0
	if sumResp.Data.ByKategori[5].NACount != 1 || sumResp.Data.ByKategori[5].DiperiksaCount != 1 || sumResp.Data.ByKategori[5].TemuanPct != 0 {
		t.Fatalf("unexpected cek_prosedur_sesuai metric: %+v", sumResp.Data.ByKategori[5])
	}
	if len(sumResp.Data.ByKoder) != 2 {
		t.Fatalf("expected 2 coders in by_koder, got %d", len(sumResp.Data.ByKoder))
	}

	// 5. Verify KETUA_SMF isolation: ketua_pd only sees PENYAKIT_DALAM (1 item)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, authedReq(http.MethodGet, "/api/v1/self-audits?tahun=2026&bulan=3", "", ketuaPDCookies))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/v1/self-audits as ketua_pd failed: %d %s", rec.Code, rec.Body.String())
	}
	var listPD struct {
		Data struct {
			Items []struct {
				SMFCode string `json:"smf_code"`
			} `json:"items"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &listPD); err != nil {
		t.Fatalf("unmarshal ketua_pd list: %v", err)
	}
	if len(listPD.Data.Items) != 1 || listPD.Data.Items[0].SMFCode != "PENYAKIT_DALAM" {
		t.Fatalf("expected only 1 PENYAKIT_DALAM item for ketua_pd, got %+v", listPD.Data.Items)
	}

	// 6. PATCH /api/v1/self-audits/{id} resolves findings -> jumlah_temuan=0, status=SELESAI_REVISI
	patchPayload := `{
		"cek_ds_berbukti": "YA",
		"cek_spesifik_query": "YA",
		"status_pre_submit": "SELESAI_REVISI",
		"catatan_pembelajaran": "Sudah diperbaiki setelah konfirmasi DPJP."
	}`
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, authedReq(http.MethodPatch, fmt.Sprintf("/api/v1/self-audits/%d", createdResp.Data.ID), patchPayload, koderCookies))
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH /api/v1/self-audits/%d failed: %d %s", createdResp.Data.ID, rec.Code, rec.Body.String())
	}
	var patchedResp struct {
		Data struct {
			JumlahTemuan    int    `json:"jumlah_temuan"`
			StatusPreSubmit string `json:"status_pre_submit"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &patchedResp); err != nil {
		t.Fatalf("unmarshal patched self-audit: %v", err)
	}
	if patchedResp.Data.JumlahTemuan != 0 || patchedResp.Data.StatusPreSubmit != "SELESAI_REVISI" {
		t.Fatalf("expected jumlah_temuan=0 & SELESAI_REVISI after patch, got %+v", patchedResp.Data)
	}

	// 7. Export .xlsx neutralizes formula injection (=CMD('calc') -> '=CMD('calc'))
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, authedReq(http.MethodGet, "/api/v1/self-audits/export.xlsx?tahun=2026&bulan=3", "", koderCookies))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/v1/self-audits/export.xlsx failed: %d %s", rec.Code, rec.Body.String())
	}
	expFile, err := excelize.OpenReader(bytes.NewReader(rec.Body.Bytes()))
	if err != nil {
		t.Fatalf("open exported xlsx: %v", err)
	}
	defer func() { _ = expFile.Close() }()

	expRows, err := expFile.GetRows("Self-Audit")
	if err != nil {
		t.Fatalf("get Self-Audit rows: %v", err)
	}
	foundNeutralized := false
	for _, row := range expRows[1:] {
		for _, cell := range row {
			if strings.HasPrefix(cell, "'=CMD") {
				foundNeutralized = true
			}
			if strings.HasPrefix(cell, "=CMD") {
				t.Fatalf("OWASP formula injection NOT neutralized in export: %q", cell)
			}
		}
	}
	if !foundNeutralized {
		t.Fatalf("expected neutralized formula cell '=CMD(...) in export rows: %+v", expRows)
	}

	// 8. DELETE /api/v1/self-audits/{id} removes record cleanly
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, authedReq(http.MethodDelete, fmt.Sprintf("/api/v1/self-audits/%d", createdResp.Data.ID), "", koderCookies))
	if rec.Code != http.StatusOK {
		t.Fatalf("DELETE /api/v1/self-audits/%d failed: %d %s", createdResp.Data.ID, rec.Code, rec.Body.String())
	}
}

func TestSelfAudit_TemplateAndImportXLSX_ZeroPII(t *testing.T) {
	router, _ := setupTestRouterWithIDRG(t, true)
	koderCookies := loginAs(t, router, "koder_01", "CasemixRSAS2027!")

	// 1. Download template.xlsx and verify 4 sheets + Zero-PII headers
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, authedReq(http.MethodGet, "/api/v1/self-audits/template.xlsx", "", koderCookies))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/v1/self-audits/template.xlsx failed: %d %s", rec.Code, rec.Body.String())
	}
	tplFile, err := excelize.OpenReader(bytes.NewReader(rec.Body.Bytes()))
	if err != nil {
		t.Fatalf("open template xlsx: %v", err)
	}
	defer func() { _ = tplFile.Close() }()

	sheets := tplFile.GetSheetList()
	if len(sheets) != 4 {
		t.Fatalf("expected 4 sheets in self-audit template, got %v", sheets)
	}
	rows, err := tplFile.GetRows("Self-Audit")
	if err != nil || len(rows) == 0 {
		t.Fatalf("failed reading Self-Audit header row: %v", err)
	}
	joinedHeader := strings.ToLower(strings.Join(rows[0], "|"))
	if !strings.Contains(joinedHeader, "no. sep") {
		t.Fatalf("expected No. SEP header in template, got %v", rows[0])
	}
	if strings.Contains(joinedHeader, "no. rm") || strings.Contains(joinedHeader, "nama pasien") {
		t.Fatalf("template MUST NOT contain PII headers, got %v", rows[0])
	}

	// 2. Build upload workbook WITH injected PII columns (No. RM, Nama Pasien) + 1 valid row + 1 unknown SEP row
	wb := excelize.NewFile()
	_ = wb.SetSheetName("Sheet1", "Self-Audit")
	uploadRows := [][]any{
		{
			"No. RM", "Nama Pasien", "No. SEP", "Tgl Audit", "Kode Koder",
			"1. DU Konsisten", "2. DS Berbukti", "3. Tidak Ada DS Terlewat",
			"4. Spesifik / Query DPJP", "5. Kamus IM Benar", "6. Prosedur Sesuai Laporan",
			"7. Berkas Lengkap", "8. Hasil Grouper Wajar", "Status Pre-Submit", "Catatan Pembelajaran",
		},
		{
			"RM-998877", "Pasien Rahasia A", "1801R0010127V000003", "2026-03-14", "KDR-03",
			"YA", "TIDAK", "YA", "YA", "YA", "N/A", "YA", "YA", "", "Cek kembali bukti penunjang DS.",
		},
		{
			"RM-112233", "Pasien Rahasia B", "SEP-TIDAK-ADA-999", "2026-03-14", "KDR-03",
			"YA", "YA", "YA", "YA", "YA", "YA", "YA", "YA", "SIAP_KIRIM", "Harus ditolak karena SEP tidak ada.",
		},
	}
	for rIdx, row := range uploadRows {
		for cIdx, val := range row {
			cell, _ := excelize.CoordinatesToCellName(cIdx+1, rIdx+1)
			_ = wb.SetCellValue("Self-Audit", cell, val)
		}
	}
	var buf bytes.Buffer
	if err := wb.Write(&buf); err != nil {
		t.Fatalf("write upload xlsx: %v", err)
	}
	_ = wb.Close()

	// 3. Import first time
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, multipartUploadReq(t, "/api/v1/self-audits/import.xlsx", "file", "self-audit-with-pii.xlsx", buf.Bytes(), koderCookies))
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/v1/self-audits/import.xlsx failed: %d %s", rec.Code, rec.Body.String())
	}
	bodyStr := rec.Body.String()
	// Zero-PII assertion: neither RM value nor patient name may appear in response body
	if strings.Contains(bodyStr, "RM-998877") || strings.Contains(bodyStr, "Pasien Rahasia") {
		t.Fatalf("Zero-PII violation: PII leaked in import response: %s", bodyStr)
	}

	var impResp struct {
		Data xlsxImportResult `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &impResp); err != nil {
		t.Fatalf("unmarshal import result: %v", err)
	}
	if impResp.Data.Imported != 1 || impResp.Data.Skipped != 1 {
		t.Fatalf("expected imported=1 skipped=1, got %+v", impResp.Data)
	}
	if len(impResp.Data.PIIColumnsStripped) != 2 {
		t.Fatalf("expected 2 stripped PII columns (No. RM, Nama Pasien), got %v", impResp.Data.PIIColumnsStripped)
	}
	if len(impResp.Data.RowErrors) != 1 || impResp.Data.RowErrors[0].Row != 3 {
		t.Fatalf("expected 1 row error on Excel row 3, got %+v", impResp.Data.RowErrors)
	}

	// 4. Re-import same file -> idempotent upsert (still 1 record in list, N/A normalized to NA, jumlah_temuan=1)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, multipartUploadReq(t, "/api/v1/self-audits/import.xlsx", "file", "self-audit-with-pii.xlsx", buf.Bytes(), koderCookies))
	if rec.Code != http.StatusOK {
		t.Fatalf("second import failed: %d %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, authedReq(http.MethodGet, "/api/v1/self-audits?no_sep=1801R0010127V000003", "", koderCookies))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/v1/self-audits?no_sep failed: %d %s", rec.Code, rec.Body.String())
	}
	var verifyList struct {
		Data struct {
			Items []struct {
				NoSEP             string `json:"no_sep"`
				CekProsedurSesuai string `json:"cek_prosedur_sesuai"`
				JumlahTemuan      int    `json:"jumlah_temuan"`
				StatusPreSubmit   string `json:"status_pre_submit"`
			} `json:"items"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &verifyList); err != nil {
		t.Fatalf("unmarshal verify list: %v", err)
	}
	if len(verifyList.Data.Items) != 1 {
		t.Fatalf("expected idempotent upsert to keep 1 record, got %d", len(verifyList.Data.Items))
	}
	got := verifyList.Data.Items[0]
	if got.CekProsedurSesuai != "NA" || got.JumlahTemuan != 1 || got.StatusPreSubmit != "PERLU_REVISI" {
		t.Fatalf("unexpected imported record: %+v", got)
	}
}
