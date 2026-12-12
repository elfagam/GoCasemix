package handler

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestHandler_Wave3Dashboards(t *testing.T) {
	router, _ := setupTestRouterWithIDRG(t, false)
	dirCookies := loginAs(t, router, "direksi", "CasemixRSAS2027!")
	spiCookies := loginAs(t, router, "spi", "CasemixRSAS2027!")

	// 1. GET /api/v1/dashboard/reconciliation
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, authedReq(http.MethodGet, "/api/v1/dashboard/reconciliation", "", dirCookies))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /dashboard/reconciliation failed: %d %s", rec.Code, rec.Body.String())
	}
	var reconResp struct {
		Data struct {
			D10 struct {
				TotalDiajukan          int64    `json:"total_diajukan"`
				TotalDisetujuiBA       int64    `json:"total_disetujui_ba"`
				TotalDibayar           int64    `json:"total_dibayar"`
				TotalSelisihBA         int64    `json:"total_selisih_ba"`
				TotalPiutang           int64    `json:"total_piutang"`
				OverduePiutangCount    int64    `json:"overdue_piutang_count"`
				OverduePiutangNominal  int64    `json:"overdue_piutang_nominal"`
				RasioRealisasiBayarPct *float64 `json:"rasio_realisasi_bayar_pct"`
				Periods                []struct {
					ID               int64  `json:"id"`
					Status           string `json:"status"`
					SelisihBA        int64  `json:"selisih_ba"`
					Piutang          int64  `json:"piutang"`
					IsOverdue        bool   `json:"is_overdue"`
					StatusJatuhTempo string `json:"status_jatuh_tempo"`
				} `json:"periods"`
			} `json:"d10"`
			Narrative struct {
				Headline string   `json:"headline"`
				Bullets  []string `json:"bullets"`
				Severity string   `json:"severity"`
			} `json:"narrative"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &reconResp); err != nil {
		t.Fatalf("unmarshal reconciliation dashboard: %v", err)
	}
	if len(reconResp.Data.D10.Periods) < 2 {
		t.Fatalf("expected >= 2 seeded periods, got %d", len(reconResp.Data.D10.Periods))
	}
	if reconResp.Data.D10.TotalPiutang <= 0 || reconResp.Data.D10.OverduePiutangCount < 1 {
		t.Fatalf("expected overdue piutang in seeded data, got %+v", reconResp.Data.D10)
	}
	if reconResp.Data.Narrative.Headline == "" || reconResp.Data.Narrative.Severity != "CRITICAL" {
		t.Fatalf("unexpected narrative: %+v", reconResp.Data.Narrative)
	}

	// 2. GET /api/v1/dashboard/audit-hr (also verify SPI access)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, authedReq(http.MethodGet, "/api/v1/dashboard/audit-hr", "", spiCookies))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /dashboard/audit-hr failed: %d %s", rec.Code, rec.Body.String())
	}
	var auditResp struct {
		Data struct {
			D13 struct {
				TotalTemuan             int64 `json:"total_temuan"`
				TerbukaCount            int64 `json:"terbuka_count"`
				SelesaiCount            int64 `json:"selesai_count"`
				LewatTenggatCount       int64 `json:"lewat_tenggat_count"`
				PeringatanDiniCount     int64 `json:"peringatan_dini_count"`
				TotalNilaiDampakTerbuka int64 `json:"total_nilai_dampak_terbuka"`
				BySumber                []struct {
					Sumber string `json:"sumber"`
					Total  int64  `json:"total"`
				} `json:"by_sumber"`
			} `json:"d13"`
			D14 struct {
				TotalKoder           int64    `json:"total_koder"`
				TotalBerkas          int64    `json:"total_berkas"`
				TotalJamLembur       float64  `json:"total_jam_lembur"`
				RataBerkasPerHariTim *float64 `json:"rata_berkas_per_hari_tim"`
				ByKoder              []struct {
					KodeKoder string `json:"kode_koder"`
				} `json:"by_koder"`
			} `json:"d14"`
			Narrative struct {
				Headline string `json:"headline"`
				Severity string `json:"severity"`
			} `json:"narrative"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &auditResp); err != nil {
		t.Fatalf("unmarshal audit-hr dashboard: %v", err)
	}
	if auditResp.Data.D13.TotalTemuan < 3 || auditResp.Data.D13.LewatTenggatCount < 1 || auditResp.Data.D13.PeringatanDiniCount < 1 {
		t.Fatalf("unexpected D13 seeded stats: %+v", auditResp.Data.D13)
	}
	if auditResp.Data.D14.TotalKoder < 3 || auditResp.Data.D14.RataBerkasPerHariTim == nil {
		t.Fatalf("unexpected D14 seeded stats: %+v", auditResp.Data.D14)
	}
	if auditResp.Data.Narrative.Severity != "CRITICAL" {
		t.Fatalf("expected CRITICAL narrative for overdue audit finding, got %s", auditResp.Data.Narrative.Severity)
	}
}

func TestHandler_ReconciliationStateMachineAndSeparationOfDuties(t *testing.T) {
	router, repo := setupTestRouterWithIDRG(t, false)
	kpCookies := loginAs(t, router, "kepala_penjaminan", "CasemixRSAS2027!")
	keuCookies := loginAs(t, router, "keuangan", "CasemixRSAS2027!")
	verCookies := loginAs(t, router, "verifikator", "CasemixRSAS2027!")
	spiCookies := loginAs(t, router, "spi", "CasemixRSAS2027!")
	y := time.Now().UTC().Year()

	createPayload := fmt.Sprintf(`{
		"tahun": %d,
		"bulan_pelayanan": 3,
		"tgl_kirim": "%d-04-02",
		"tgl_ba": "%d-04-05",
		"penjelasan_selisih": "pendek",
		"items": [
			{"jenis_rawat":"RI","nomor_ba":"BA-03-RI","jumlah_berkas":100,"nilai_diajukan":800000000,"nilai_disetujui_ba":750000000},
			{"jenis_rawat":"RJ","nomor_ba":"BA-03-RJ","jumlah_berkas":400,"nilai_diajukan":200000000,"nilai_disetujui_ba":200000000}
		]
	}`, y, y, y)

	// 1. Separation of Duties: KEUANGAN is forbidden (403) from POST /api/v1/reconciliations
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, authedReq(http.MethodPost, "/api/v1/reconciliations", createPayload, keuCookies))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for KEUANGAN POST /reconciliations, got %d %s", rec.Code, rec.Body.String())
	}

	// SPI can read (200) but cannot create (403)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, authedReq(http.MethodGet, "/api/v1/reconciliations", "", spiCookies))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for SPI GET /reconciliations, got %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, authedReq(http.MethodPost, "/api/v1/reconciliations", createPayload, spiCookies))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for SPI POST /reconciliations, got %d", rec.Code)
	}

	// 2. KEPALA_PENJAMINAN creates DRAFT reconciliation -> atomic totals & auto tgl_jatuh_tempo (+15d = YYYY-04-20)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, authedReq(http.MethodPost, "/api/v1/reconciliations", createPayload, kpCookies))
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 for KEPALA_PENJAMINAN POST /reconciliations, got %d %s", rec.Code, rec.Body.String())
	}
	var createdResp struct {
		Data struct {
			ID               int64  `json:"id"`
			Status           string `json:"status"`
			TotalDiajukan    int64  `json:"total_diajukan"`
			TotalDisetujuiBA int64  `json:"total_disetujui_ba"`
			TotalDibayar     int64  `json:"total_dibayar"`
			TglJatuhTempo    string `json:"tgl_jatuh_tempo"`
			Items            []struct {
				ID int64 `json:"id"`
			} `json:"items"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &createdResp); err != nil {
		t.Fatalf("unmarshal create recon: %v", err)
	}
	reconID := createdResp.Data.ID
	if createdResp.Data.Status != "DRAFT" ||
		createdResp.Data.TotalDiajukan != 1_000_000_000 ||
		createdResp.Data.TotalDisetujuiBA != 950_000_000 ||
		createdResp.Data.TotalDibayar != 0 {
		t.Fatalf("unexpected atomic totals: %+v", createdResp.Data)
	}
	wantDue := fmt.Sprintf("%d-04-20", y)
	if createdResp.Data.TglJatuhTempo != wantDue {
		t.Fatalf("TglJatuhTempo = %s, want %s", createdResp.Data.TglJatuhTempo, wantDue)
	}
	item1ID := createdResp.Data.Items[0].ID
	item2ID := createdResp.Data.Items[1].ID

	// 3. Separation of Duties: KEPALA_PENJAMINAN is forbidden (403) from PATCH /keuangan-input
	keuPayPayload := fmt.Sprintf(`{
		"tgl_bayar": "%d-04-18",
		"items": [
			{"id": %d, "nilai_dibayar": 500000000},
			{"id": %d, "nilai_dibayar": 200000000}
		]
	}`, y, item1ID, item2ID)

	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, authedReq(http.MethodPatch, fmt.Sprintf("/api/v1/reconciliations/%d/keuangan-input", reconID), keuPayPayload, kpCookies))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for KEPALA_PENJAMINAN PATCH /keuangan-input, got %d", rec.Code)
	}

	// KEUANGAN is forbidden (403) from PUT /reconciliations/{id}
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, authedReq(http.MethodPut, fmt.Sprintf("/api/v1/reconciliations/%d", reconID), createPayload, keuCookies))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for KEUANGAN PUT /reconciliations/{id}, got %d", rec.Code)
	}

	// 4. KEUANGAN applies payment via PATCH /keuangan-input -> atomic total_dibayar = 700_000_000
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, authedReq(http.MethodPatch, fmt.Sprintf("/api/v1/reconciliations/%d/keuangan-input", reconID), keuPayPayload, keuCookies))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for KEUANGAN PATCH /keuangan-input, got %d %s", rec.Code, rec.Body.String())
	}
	var paidResp struct {
		Data struct {
			TotalDibayar int64 `json:"total_dibayar"`
			Piutang      int64 `json:"piutang"`
		} `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &paidResp)
	if paidResp.Data.TotalDibayar != 700_000_000 || paidResp.Data.Piutang != 250_000_000 {
		t.Fatalf("unexpected paid totals: %+v", paidResp.Data)
	}

	// 5. KEUANGAN tries POST /verify-keuangan -> 422 because selisih != 0 and penjelasan_selisih < 10 chars
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, authedReq(http.MethodPost, fmt.Sprintf("/api/v1/reconciliations/%d/verify-keuangan", reconID), "", keuCookies))
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for verify-keuangan with short penjelasan_selisih, got %d %s", rec.Code, rec.Body.String())
	}

	// 6. KEPALA_PENJAMINAN updates DRAFT with valid penjelasan_selisih (>= 10 chars), preserving existing nilai_dibayar
	updatePayload := fmt.Sprintf(`{
		"tgl_kirim": "%d-04-02",
		"tgl_ba": "%d-04-05",
		"penjelasan_selisih": "Selisih 50 juta berasal dari 4 berkas pending medis sesuai Berita Acara",
		"items": [
			{"id": %d, "jenis_rawat":"RI","nomor_ba":"BA-03-RI","jumlah_berkas":100,"nilai_diajukan":800000000,"nilai_disetujui_ba":750000000},
			{"id": %d, "jenis_rawat":"RJ","nomor_ba":"BA-03-RJ","jumlah_berkas":400,"nilai_diajukan":200000000,"nilai_disetujui_ba":200000000}
		]
	}`, y, y, item1ID, item2ID)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, authedReq(http.MethodPut, fmt.Sprintf("/api/v1/reconciliations/%d", reconID), updatePayload, kpCookies))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for KEPALA_PENJAMINAN PUT /reconciliations/{id}, got %d %s", rec.Code, rec.Body.String())
	}

	// 7. KEUANGAN succeeds POST /verify-keuangan -> DRAFT -> VERIFIED_KEU
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, authedReq(http.MethodPost, fmt.Sprintf("/api/v1/reconciliations/%d/verify-keuangan", reconID), "", keuCookies))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for KEUANGAN verify-keuangan, got %d %s", rec.Code, rec.Body.String())
	}

	// Once VERIFIED_KEU, edits are locked (409)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, authedReq(http.MethodPatch, fmt.Sprintf("/api/v1/reconciliations/%d/keuangan-input", reconID), keuPayPayload, keuCookies))
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409 for keuangan-input after VERIFIED_KEU, got %d", rec.Code)
	}

	// VERIFIKATOR cannot approve-casemix (403)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, authedReq(http.MethodPost, fmt.Sprintf("/api/v1/reconciliations/%d/approve-casemix", reconID), "", verCookies))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for VERIFIKATOR approve-casemix, got %d", rec.Code)
	}

	// 8. KEPALA_PENJAMINAN approves -> VERIFIED_KEU -> APPROVED_CMX
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, authedReq(http.MethodPost, fmt.Sprintf("/api/v1/reconciliations/%d/approve-casemix", reconID), "", kpCookies))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for KEPALA_PENJAMINAN approve-casemix, got %d %s", rec.Code, rec.Body.String())
	}

	// 9. Reopen requires reason >= 15 chars (422 if too short)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, authedReq(http.MethodPost, fmt.Sprintf("/api/v1/reconciliations/%d/reopen", reconID), `{"reason":"terlalu pendek"}`, kpCookies))
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for reopen with short reason, got %d", rec.Code)
	}

	// 10. KEPALA_PENJAMINAN reopens with valid reason -> APPROVED_CMX -> DRAFT + audit log REOPEN
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, authedReq(http.MethodPost, fmt.Sprintf("/api/v1/reconciliations/%d/reopen", reconID),
		`{"reason":"Koreksi angka pembayaran BPJS sesuai rekening koran akhir bulan"}`, kpCookies))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for valid reopen, got %d %s", rec.Code, rec.Body.String())
	}
	var reopenResp struct {
		Data struct {
			Status string `json:"status"`
		} `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &reopenResp)
	if reopenResp.Data.Status != "DRAFT" {
		t.Fatalf("expected status DRAFT after reopen, got %s", reopenResp.Data.Status)
	}

	foundReopenAudit := false
	for _, entry := range repo.AuditLogsSnapshot() {
		if entry.Action == "REOPEN" && entry.EntityType == "reconciliations" && entry.Reason != "" {
			foundReopenAudit = true
			break
		}
	}
	if !foundReopenAudit {
		t.Fatalf("expected REOPEN audit log entry to be recorded")
	}
}

func TestHandler_AuditFindingsZeroPIIAndCoderWorkload(t *testing.T) {
	router, _ := setupTestRouterWithIDRG(t, false)
	verCookies := loginAs(t, router, "verifikator", "CasemixRSAS2027!")
	keuCookies := loginAs(t, router, "keuangan", "CasemixRSAS2027!")
	y := time.Now().UTC().Year()

	// 1. Reject potential 16-digit NIK in audit finding (Zero PII guard)
	nikPayload := fmt.Sprintf(`{
		"kode_temuan": "TMN-NIK-001",
		"tanggal": "%d-03-01",
		"sumber": "INTERNAL",
		"temuan": "Pasien dengan NIK 3273011205880001 mengalami duplikasi klaim",
		"kategori": "SINYAL_FRAUD",
		"nilai_dampak": 5000000,
		"pic": "Tim Casemix",
		"tenggat": "%d-03-20"
	}`, y, y)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, authedReq(http.MethodPost, "/api/v1/audit-findings", nikPayload, verCookies))
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 ZERO_PII_VIOLATION for 16-digit NIK, got %d %s", rec.Code, rec.Body.String())
	}

	// 2. Valid audit finding create & patch
	validFinding := fmt.Sprintf(`{
		"kode_temuan": "TMN-W3-100",
		"tanggal": "%d-03-01",
		"sumber": "RED_FLAG",
		"temuan": "Anomali frekuensi prosedur endoskopi pada SEP 1801R0010127V000002",
		"kategori": "SINYAL_FRAUD",
		"nilai_dampak": 9500000,
		"pic": "Tim PK-JKN",
		"tenggat": "%d-03-25"
	}`, y, y)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, authedReq(http.MethodPost, "/api/v1/audit-findings", validFinding, verCookies))
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 create audit finding, got %d %s", rec.Code, rec.Body.String())
	}
	var fResp struct {
		Data struct {
			ID int64 `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &fResp)

	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, authedReq(http.MethodPatch, fmt.Sprintf("/api/v1/audit-findings/%d", fResp.Data.ID), `{"status":"SELESAI"}`, verCookies))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 patch audit finding, got %d %s", rec.Code, rec.Body.String())
	}

	// 3. Coder workload upsert & RBAC
	cwPayload := fmt.Sprintf(`{
		"tahun": %d,
		"bulan": 2,
		"kode_koder": "KDR-04",
		"jenjang": "SENIOR",
		"hari_kerja": 20,
		"berkas_ri": 120,
		"berkas_rj": 380,
		"pending_dijawab": 15,
		"jam_lembur": 6.5
	}`, y)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, authedReq(http.MethodPost, "/api/v1/coder-workload", cwPayload, keuCookies))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for KEUANGAN POST /coder-workload, got %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, authedReq(http.MethodPost, "/api/v1/coder-workload", cwPayload, verCookies))
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 for VERIFIKATOR POST /coder-workload, got %d %s", rec.Code, rec.Body.String())
	}
}

func TestHandler_CSVExportsZeroPIIFormulaSanitizationAndAudit(t *testing.T) {
	router, repo := setupTestRouterWithIDRG(t, false)
	kpCookies := loginAs(t, router, "kepala_penjaminan", "CasemixRSAS2027!")
	keuCookies := loginAs(t, router, "keuangan", "CasemixRSAS2027!")
	koderCookies := loginAs(t, router, "koder_01", "CasemixRSAS2027!")
	y := time.Now().UTC().Year()

	// Create a reconciliation with a formula-like penjelasan_selisih to test CSV formula injection sanitization
	formulaPayload := fmt.Sprintf(`{
		"tahun": %d,
		"bulan_pelayanan": 4,
		"penjelasan_selisih": "=CMD|' /C calc'!A0",
		"items": [
			{"jenis_rawat":"RI","nomor_ba":"BA-04","jumlah_berkas":10,"nilai_diajukan":10000000,"nilai_disetujui_ba":10000000}
		]
	}`, y)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, authedReq(http.MethodPost, "/api/v1/reconciliations", formulaPayload, kpCookies))
	if rec.Code != http.StatusCreated {
		t.Fatalf("seed formula recon failed: %d %s", rec.Code, rec.Body.String())
	}

	// RBAC checks
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, authedReq(http.MethodGet, "/api/v1/exports/reconciliations.csv", "", koderCookies))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for KODER reconciliations.csv, got %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, authedReq(http.MethodGet, "/api/v1/exports/watchlist.csv", "", keuCookies))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for KEUANGAN watchlist.csv, got %d", rec.Code)
	}

	forbiddenPII := []string{"nama_pasien", "nik", "no_rkm_medis", "no_kartu", "alamat", "tgl_lahir"}

	// 1. Export reconciliations.csv
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, authedReq(http.MethodGet, "/api/v1/exports/reconciliations.csv", "", keuCookies))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET reconciliations.csv failed: %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "text/csv") {
		t.Fatalf("unexpected Content-Type: %s", ct)
	}
	if cd := rec.Header().Get("Content-Disposition"); !strings.Contains(cd, "attachment;") {
		t.Fatalf("unexpected Content-Disposition: %s", cd)
	}
	bodyRecon := rec.Body.String()
	for _, pii := range forbiddenPII {
		if strings.Contains(strings.ToLower(bodyRecon), pii) {
			t.Fatalf("Zero-PII violation in reconciliations.csv: found %q", pii)
		}
	}
	// Verify formula injection was neutralized with leading single quote
	rows, err := csv.NewReader(strings.NewReader(bodyRecon)).ReadAll()
	if err != nil || len(rows) < 2 {
		t.Fatalf("invalid reconciliations.csv output: err=%v rows=%d", err, len(rows))
	}
	sanitizedFound := false
	for _, row := range rows[1:] {
		if strings.HasPrefix(row[len(row)-1], "'=CMD") {
			sanitizedFound = true
			break
		}
	}
	if !sanitizedFound {
		t.Fatalf("expected CSV formula cell to be sanitized with leading single quote, got rows: %v", rows)
	}

	// 2. Export claims-summary.csv
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, authedReq(http.MethodGet, "/api/v1/exports/claims-summary.csv", "", kpCookies))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET claims-summary.csv failed: %d", rec.Code)
	}
	bodyClaims := rec.Body.String()
	for _, pii := range forbiddenPII {
		if strings.Contains(strings.ToLower(bodyClaims), pii) {
			t.Fatalf("Zero-PII violation in claims-summary.csv: found %q", pii)
		}
	}

	// 3. Export watchlist.csv
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, authedReq(http.MethodGet, "/api/v1/exports/watchlist.csv", "", kpCookies))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET watchlist.csv failed: %d", rec.Code)
	}
	bodyWL := rec.Body.String()
	for _, pii := range forbiddenPII {
		if strings.Contains(strings.ToLower(bodyWL), pii) {
			t.Fatalf("Zero-PII violation in watchlist.csv: found %q", pii)
		}
	}

	// 4. Verify EXPORT_CSV audit logs were recorded for all 3 exports
	exportAuditCount := 0
	for _, entry := range repo.AuditLogsSnapshot() {
		if entry.Action == "EXPORT_CSV" {
			exportAuditCount++
		}
	}
	if exportAuditCount < 3 {
		t.Fatalf("expected >= 3 EXPORT_CSV audit logs, got %d", exportAuditCount)
	}
}
