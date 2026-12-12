package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/rsas/gocasemix/backend/internal/worker/simrs"
)

func TestRIChecklist_CRUD_Turnaround_RBAC_And_Summary(t *testing.T) {
	router, repo := setupTestRouterWithIDRG(t, true)
	koderCookies := loginAs(t, router, "koder_01", "CasemixRSAS2027!")
	direksiCookies := loginAs(t, router, "direksi", "CasemixRSAS2027!")
	ketuaPDCookies := loginAs(t, router, "ketua_pd", "CasemixRSAS2027!")

	// Seed an RJ claim to verify RI-only enforcement.
	if err := repo.UpsertClaimFromSIMRS(context.Background(), simrs.SIMRSEpisode{
		NoSEP:          "1801R0010127V000999",
		TglPulang:      time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC),
		JenisRawat:     "RJ",
		SMFCode:        "PENYAKIT_DALAM",
		KelasRawat:     "KELAS_3",
		KodeDPJP:       "DPJP-PD-01",
		BiayaRiilRS:    350000,
		LOSHari:        1,
		SIMRSUpdatedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatalf("seed RJ claim: %v", err)
	}

	// 1. RBAC: DIREKSI cannot POST /api/v1/ri-checklists (403).
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, authedReq(http.MethodPost, "/api/v1/ri-checklists", `{"no_sep":"1801R0010127V000001"}`, direksiCookies))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for DIREKSI on POST /api/v1/ri-checklists, got %d %s", rec.Code, rec.Body.String())
	}

	// 2. Reject RJ claim (must be RI only).
	rjPayload := `{
		"no_sep": "1801R0010127V000999",
		"tgl_periksa": "2026-03-10",
		"bagian_a_items": {"resume_medis_ttd": "ADA"}
	}`
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, authedReq(http.MethodPost, "/api/v1/ri-checklists", rjPayload, koderCookies))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for RJ claim on RI checklist, got %d %s", rec.Code, rec.Body.String())
	}

	// 3. Reject invalid return date ordering (chk_ri_return_after_send: tgl_kembali_lengkap < tgl_dikembalikan).
	invalidDatePayload := `{
		"no_sep": "1801R0010127V000001",
		"tgl_periksa": "2026-03-10",
		"bagian_a_items": {"resume_medis_ttd": "KURANG"},
		"tgl_dikembalikan": "2026-03-12",
		"tgl_kembali_lengkap": "2026-03-10"
	}`
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, authedReq(http.MethodPost, "/api/v1/ri-checklists", invalidDatePayload, koderCookies))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 when tgl_kembali_lengkap < tgl_dikembalikan, got %d %s", rec.Code, rec.Body.String())
	}

	// 4. KODER creates RI checklist on PENYAKIT_DALAM (SEP 001): 9 Bagian A items (2 KURANG, 1 NA) + B3 (1 KURANG) -> jumlah_kurang=3, KURANG.
	createPD := `{
		"no_sep": "1801R0010127V000001",
		"tgl_periksa": "2026-03-10",
		"bagian_a_items": {
			"resume_medis_ttd": "KURANG",
			"diagnosis_jelas": "ADA",
			"hasil_lab": "ADA",
			"hasil_radiologi": "KURANG",
			"cppt_lengkap": "ADA",
			"daftar_obat": "ADA",
			"lembar_sep": "ADA",
			"informed_consent": "NA",
			"surat_rujukan_spri": "ADA"
		},
		"kategori_khusus": ["B3_INTENSIF_LOS_PANJANG"],
		"bagian_b_items": {
			"catatan_icu_ventilator": "KURANG",
			"surat_alih_rawat": "ADA"
		},
		"unit_tujuan_kembali": "RUANG_INTERNA_A",
		"tgl_dikembalikan": "2026-03-10",
		"catatan_kekurangan": "Resume medis belum ditandatangani DPJP dan hasil radiologi belum terlampir."
	}`
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, authedReq(http.MethodPost, "/api/v1/ri-checklists", createPD, koderCookies))
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /api/v1/ri-checklists (PD) failed: %d %s", rec.Code, rec.Body.String())
	}
	var pdResp struct {
		Data struct {
			ID                int64    `json:"id"`
			NoSEP             string   `json:"no_sep"`
			SMFCode           string   `json:"smf_code"`
			Tahun             int      `json:"tahun"`
			Bulan             int      `json:"bulan"`
			KategoriKhusus    []string `json:"kategori_khusus"`
			JumlahKurang      int      `json:"jumlah_kurang"`
			StatusBerkas      string   `json:"status_berkas"`
			UnitTujuanKembali *string  `json:"unit_tujuan_kembali"`
			TglDikembalikan   *string  `json:"tgl_dikembalikan"`
			LamaKembaliHari   *int     `json:"lama_kembali_hari"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &pdResp); err != nil {
		t.Fatalf("unmarshal PD checklist: %v", err)
	}
	if pdResp.Data.SMFCode != "PENYAKIT_DALAM" {
		t.Fatalf("expected smf_code=PENYAKIT_DALAM, got %q", pdResp.Data.SMFCode)
	}
	if pdResp.Data.JumlahKurang != 3 {
		t.Fatalf("expected jumlah_kurang=3 (2 A + 1 B3), got %d", pdResp.Data.JumlahKurang)
	}
	if pdResp.Data.StatusBerkas != "KURANG" {
		t.Fatalf("expected status_berkas=KURANG, got %q", pdResp.Data.StatusBerkas)
	}
	if len(pdResp.Data.KategoriKhusus) != 1 || pdResp.Data.KategoriKhusus[0] != "ICU_LONG_LOS" {
		t.Fatalf("expected normalized kategori_khusus=[ICU_LONG_LOS], got %v", pdResp.Data.KategoriKhusus)
	}
	if pdResp.Data.LamaKembaliHari != nil {
		t.Fatalf("expected nil lama_kembali_hari before return, got %d", *pdResp.Data.LamaKembaliHari)
	}

	// 5. KODER creates RI checklist on BEDAH (SEP 002) with B1_BEDAH + B2_PERSALINAN all ADA -> LENGKAP.
	createBedah := `{
		"no_sep": "1801R0010127V000002",
		"tgl_periksa": "2026-03-11",
		"bagian_a_items": {
			"resume_medis_ttd": "ADA",
			"diagnosis_jelas": "ADA",
			"hasil_lab": "ADA",
			"hasil_radiologi": "ADA",
			"cppt_lengkap": "ADA",
			"daftar_obat": "ADA",
			"lembar_sep": "ADA",
			"informed_consent": "ADA",
			"surat_rujukan_spri": "ADA"
		},
		"kategori_khusus": ["B1_BEDAH", "B2_PERSALINAN"],
		"bagian_b_items": {
			"laporan_operasi": "ADA",
			"laporan_anestesi": "ADA",
			"hasil_pa": "NA",
			"partograf_persalinan": "ADA",
			"resume_bayi": "ADA"
		}
	}`
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, authedReq(http.MethodPost, "/api/v1/ri-checklists", createBedah, koderCookies))
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /api/v1/ri-checklists (BEDAH) failed: %d %s", rec.Code, rec.Body.String())
	}

	// 6. KODER creates RI checklist on ANAK (SEP 003) with 1 KURANG (resume_medis_ttd) already returned in 2 days.
	createAnak := `{
		"no_sep": "1801R0010127V000003",
		"tgl_periksa": "2026-03-12",
		"bagian_a_items": {
			"resume_medis_ttd": "KURANG",
			"diagnosis_jelas": "ADA",
			"hasil_lab": "ADA",
			"hasil_radiologi": "NA",
			"cppt_lengkap": "ADA",
			"daftar_obat": "ADA",
			"lembar_sep": "ADA",
			"informed_consent": "ADA",
			"surat_rujukan_spri": "ADA"
		},
		"unit_tujuan_kembali": "RUANG_ANAK",
		"tgl_dikembalikan": "2026-03-12",
		"tgl_lengkap": "2026-03-14"
	}`
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, authedReq(http.MethodPost, "/api/v1/ri-checklists", createAnak, koderCookies))
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /api/v1/ri-checklists (ANAK) failed: %d %s", rec.Code, rec.Body.String())
	}

	// 7. Verify GET /api/v1/ri-checklists/summary aggregates all 3 records accurately.
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, authedReq(http.MethodGet, "/api/v1/ri-checklists/summary?tahun=2026&bulan=3", "", koderCookies))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/v1/ri-checklists/summary failed: %d %s", rec.Code, rec.Body.String())
	}
	var sumResp struct {
		Data struct {
			TotalBerkas        int      `json:"total_berkas"`
			LengkapCount       int      `json:"lengkap_count"`
			KurangCount        int      `json:"kurang_count"`
			AktifDikembalikan  int      `json:"aktif_dikembalikan"`
			LengkapPct         float64  `json:"lengkap_pct"`
			AvgLamaKembaliHari *float64 `json:"avg_lama_kembali_hari"`
			TopMissingItems    []struct {
				Key         string `json:"key"`
				KurangCount int    `json:"kurang_count"`
			} `json:"top_missing_items"`
			BySMF []struct {
				SMFCode     string `json:"smf_code"`
				TotalBerkas int    `json:"total_berkas"`
			} `json:"by_smf"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &sumResp); err != nil {
		t.Fatalf("unmarshal summary: %v", err)
	}
	if sumResp.Data.TotalBerkas != 3 || sumResp.Data.LengkapCount != 1 || sumResp.Data.KurangCount != 2 {
		t.Fatalf("unexpected counts: total=%d lengkap=%d kurang=%d", sumResp.Data.TotalBerkas, sumResp.Data.LengkapCount, sumResp.Data.KurangCount)
	}
	if sumResp.Data.AktifDikembalikan != 1 {
		t.Fatalf("expected aktif_dikembalikan=1 (PD only; ANAK has tgl_kembali_lengkap), got %d", sumResp.Data.AktifDikembalikan)
	}
	if sumResp.Data.AvgLamaKembaliHari == nil || *sumResp.Data.AvgLamaKembaliHari != 2.0 {
		t.Fatalf("expected avg_lama_kembali_hari=2.0, got %v", sumResp.Data.AvgLamaKembaliHari)
	}
	if len(sumResp.Data.TopMissingItems) == 0 || sumResp.Data.TopMissingItems[0].Key != "resume_medis_ttd" || sumResp.Data.TopMissingItems[0].KurangCount != 2 {
		t.Fatalf("expected top missing item resume_medis_ttd with count 2, got %+v", sumResp.Data.TopMissingItems)
	}
	if len(sumResp.Data.BySMF) != 3 {
		t.Fatalf("expected 3 SMFs in by_smf, got %d", len(sumResp.Data.BySMF))
	}

	// 8. PATCH PD checklist: reject invalid tgl_kembali_lengkap < tgl_dikembalikan.
	patchPath := fmt.Sprintf("/api/v1/ri-checklists/%d", pdResp.Data.ID)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, authedReq(http.MethodPatch, patchPath, `{"tgl_kembali_lengkap":"2026-03-09"}`, koderCookies))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on PATCH with tgl_kembali_lengkap < tgl_dikembalikan, got %d %s", rec.Code, rec.Body.String())
	}

	// 9. PATCH PD checklist: mark all ADA + tgl_kembali_lengkap=2026-03-14 -> jumlah_kurang=0, LENGKAP, lama_kembali_hari=4.
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, authedReq(http.MethodPatch, patchPath, `{
		"mark_all_ada": true,
		"tgl_kembali_lengkap": "2026-03-14",
		"catatan": "Berkas lengkap kembali dari Ruang Interna A."
	}`, koderCookies))
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH %s failed: %d %s", patchPath, rec.Code, rec.Body.String())
	}
	var patchedResp struct {
		Data struct {
			JumlahKurang    int    `json:"jumlah_kurang"`
			StatusBerkas    string `json:"status_berkas"`
			LamaKembaliHari *int   `json:"lama_kembali_hari"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &patchedResp); err != nil {
		t.Fatalf("unmarshal PATCH response: %v", err)
	}
	if patchedResp.Data.JumlahKurang != 0 || patchedResp.Data.StatusBerkas != "LENGKAP" {
		t.Fatalf("expected jumlah_kurang=0 status=LENGKAP after PATCH, got %d / %s", patchedResp.Data.JumlahKurang, patchedResp.Data.StatusBerkas)
	}
	if patchedResp.Data.LamaKembaliHari == nil || *patchedResp.Data.LamaKembaliHari != 4 {
		t.Fatalf("expected lama_kembali_hari=4, got %v", patchedResp.Data.LamaKembaliHari)
	}

	// 10. SMF Isolation: KETUA_SMF (PENYAKIT_DALAM) is rejected (403) when requesting smf_code=BEDAH,
	// and when querying without smf_code sees ONLY PENYAKIT_DALAM.
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, authedReq(http.MethodGet, "/api/v1/ri-checklists?tahun=2026&bulan=3&smf_code=BEDAH", "", ketuaPDCookies))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for ketua_pd requesting smf_code=BEDAH, got %d %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, authedReq(http.MethodGet, "/api/v1/ri-checklists?tahun=2026&bulan=3", "", ketuaPDCookies))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/v1/ri-checklists (ketua_pd) failed: %d %s", rec.Code, rec.Body.String())
	}
	var smfListResp struct {
		Data struct {
			Items []struct {
				NoSEP   string `json:"no_sep"`
				SMFCode string `json:"smf_code"`
			} `json:"items"`
			Summary struct {
				TotalBerkas  int     `json:"total_berkas"`
				LengkapCount int     `json:"lengkap_count"`
				LengkapPct   float64 `json:"lengkap_pct"`
			} `json:"summary"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &smfListResp); err != nil {
		t.Fatalf("unmarshal ketua_pd list: %v", err)
	}
	if len(smfListResp.Data.Items) != 1 || smfListResp.Data.Items[0].SMFCode != "PENYAKIT_DALAM" {
		t.Fatalf("SMF isolation violation for ketua_pd: got %+v", smfListResp.Data.Items)
	}
	if smfListResp.Data.Summary.TotalBerkas != 1 || smfListResp.Data.Summary.LengkapPct != 100.0 {
		t.Fatalf("expected ketua_pd summary total=1 lengkap_pct=100, got %+v", smfListResp.Data.Summary)
	}

	// 11. D12 Dashboard integration: GET /api/v1/dashboard/documentation includes ri_pre_coding_checklist.
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, authedReq(http.MethodGet, "/api/v1/dashboard/documentation?tahun=2026&bulan=3", "", koderCookies))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/v1/dashboard/documentation failed: %d %s", rec.Code, rec.Body.String())
	}
	var docResp struct {
		Data struct {
			RIPreCodingChecklist struct {
				TotalBerkas        int      `json:"total_berkas"`
				LengkapCount       int      `json:"lengkap_count"`
				AvgLamaKembaliHari *float64 `json:"avg_lama_kembali_hari"`
			} `json:"ri_pre_coding_checklist"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &docResp); err != nil {
		t.Fatalf("unmarshal documentation dashboard: %v", err)
	}
	if docResp.Data.RIPreCodingChecklist.TotalBerkas != 3 || docResp.Data.RIPreCodingChecklist.LengkapCount != 2 {
		t.Fatalf("unexpected D12 ri_pre_coding_checklist: %+v", docResp.Data.RIPreCodingChecklist)
	}
	// Average of 4 days (PD) and 2 days (ANAK) = 3.0 days.
	if docResp.Data.RIPreCodingChecklist.AvgLamaKembaliHari == nil || *docResp.Data.RIPreCodingChecklist.AvgLamaKembaliHari != 3.0 {
		t.Fatalf("expected avg_lama_kembali_hari=3.0, got %v", docResp.Data.RIPreCodingChecklist.AvgLamaKembaliHari)
	}
}
